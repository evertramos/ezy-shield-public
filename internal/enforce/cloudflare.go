package enforce

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/evertramos/ezy-shield/internal/config"
	"github.com/evertramos/ezy-shield/pkg/sdk"
)

const (
	cfBaseURL    = "https://api.cloudflare.com/client/v4"
	cfNotePrefix = "ezyshield"
	cfMaxRPS     = 4.0 // 1200 req/5 min = 4 req/s
)

// cfRateLimiter enforces a minimum interval between outbound API calls.
// It is stdlib-only: no external rate-limit package needed for 4 req/s.
type cfRateLimiter struct {
	mu       sync.Mutex
	last     time.Time
	interval time.Duration
}

func newCFRateLimiter(rps float64) *cfRateLimiter {
	return &cfRateLimiter{interval: time.Duration(float64(time.Second) / rps)}
}

func (r *cfRateLimiter) wait(ctx context.Context) error {
	r.mu.Lock()
	now := time.Now()
	var wait time.Duration
	if next := r.last.Add(r.interval); next.After(now) {
		wait = next.Sub(now)
		r.last = next
	} else {
		r.last = now
	}
	r.mu.Unlock()
	if wait == 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(wait):
		return nil
	}
}

// CloudflareEnforcer bans/unbans IPs via Cloudflare IP Access Rules API.
// It operates on every configured zone ID. The API token is resolved from
// the SecretRef at construction time and is never logged.
type CloudflareEnforcer struct {
	client    *http.Client
	token     string // resolved once at New; never appear in logs or errors
	zoneIDs   []string
	action    string // "block" (default), "challenge", "js_challenge"
	baseURL   string // overridden in tests via newCFEnforcerForTest
	limiter   *cfRateLimiter
	allowlist []netip.Prefix
}

// NewCloudflareEnforcer constructs a CloudflareEnforcer from cfg.
// Returns an error if the token env var is absent or cfg is missing zone_ids.
func NewCloudflareEnforcer(cfg *config.CloudflareCfg, allowlist []netip.Prefix) (*CloudflareEnforcer, error) {
	token, err := cfg.APIToken.Resolve()
	if err != nil {
		return nil, fmt.Errorf("enforce/cloudflare: resolve api_token: %w", err)
	}
	action := cfg.Action
	if action == "" {
		action = "block"
	}
	return &CloudflareEnforcer{
		client:    &http.Client{Timeout: 10 * time.Second},
		token:     token,
		zoneIDs:   cfg.ZoneIDs,
		action:    action,
		baseURL:   cfBaseURL,
		limiter:   newCFRateLimiter(cfMaxRPS),
		allowlist: allowlist,
	}, nil
}

// newCFEnforcerForTest constructs an enforcer pointed at a test base URL.
// The token is passed directly (already resolved) to avoid env-var wiring in tests.
func newCFEnforcerForTest(token, baseURL string, zoneIDs []string) *CloudflareEnforcer {
	return &CloudflareEnforcer{
		client:  &http.Client{Timeout: 5 * time.Second},
		token:   token,
		zoneIDs: zoneIDs,
		action:  "block",
		baseURL: baseURL,
		limiter: newCFRateLimiter(1000), // no throttle in tests
	}
}

// Name implements sdk.Enforcer.
func (e *CloudflareEnforcer) Name() string { return "cloudflare" }

// Ban adds a block rule for the target IP/CIDR to every configured zone.
// Returns an error without contacting the API if the target is allowlisted.
// ASN/Country targets are not supported and return an error.
func (e *CloudflareEnforcer) Ban(ctx context.Context, t sdk.Target) error {
	if e.isAllowlisted(t) {
		k, _ := targetKey(t)
		return fmt.Errorf("enforce/cloudflare: refusing to ban allowlisted target %s", k)
	}
	ip, err := targetKey(t)
	if err != nil {
		return fmt.Errorf("enforce/cloudflare Ban: %w", err)
	}
	for _, zone := range e.zoneIDs {
		if err := e.banZone(ctx, zone, ip); err != nil {
			return fmt.Errorf("enforce/cloudflare Ban zone %s: %w", zone, err)
		}
	}
	return nil
}

// Unban removes ezyshield-managed block rules for the target from all zones.
func (e *CloudflareEnforcer) Unban(ctx context.Context, t sdk.Target) error {
	ip, err := targetKey(t)
	if err != nil {
		return fmt.Errorf("enforce/cloudflare Unban: %w", err)
	}
	for _, zone := range e.zoneIDs {
		if err := e.unbanZone(ctx, zone, ip); err != nil {
			return fmt.Errorf("enforce/cloudflare Unban zone %s: %w", zone, err)
		}
	}
	return nil
}

// Sync reconciles each zone's ezyshield-managed rules with the desired set.
// Allowlisted targets in want are silently skipped.
func (e *CloudflareEnforcer) Sync(ctx context.Context, want []sdk.Target) error {
	wantSet := make(map[string]struct{}, len(want))
	for _, t := range want {
		if e.isAllowlisted(t) {
			continue
		}
		k, err := targetKey(t)
		if err != nil {
			slog.WarnContext(ctx, "enforce/cloudflare Sync: skip unsupported target", "err", err)
			continue
		}
		wantSet[k] = struct{}{}
	}
	for _, zone := range e.zoneIDs {
		if err := e.syncZone(ctx, zone, wantSet); err != nil {
			return fmt.Errorf("enforce/cloudflare Sync zone %s: %w", zone, err)
		}
	}
	return nil
}

// ── zone-level helpers ──────────────────────────────────────────────────────

func (e *CloudflareEnforcer) banZone(ctx context.Context, zone, ip string) error {
	body, err := json.Marshal(cfCreateRuleReq{
		Mode: e.action,
		Configuration: cfConfiguration{
			Target: cfTarget(ip),
			Value:  ip,
		},
		Notes: cfNotePrefix + ": " + ip,
	})
	if err != nil {
		return fmt.Errorf("marshal ban request: %w", err)
	}
	if err := e.limiter.wait(ctx); err != nil {
		return err
	}
	url := fmt.Sprintf("%s/zones/%s/firewall/access_rules/rules", e.baseURL, zone)
	resp, err := e.doRequest(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck
	var out cfWriteResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return fmt.Errorf("decode ban response: %w", err)
	}
	if !out.Success {
		return fmt.Errorf("cloudflare API error: %s", cfErrMsg(out.Errors))
	}
	slog.InfoContext(ctx, "enforce/cloudflare: banned", "zone", zone, "ip", ip)
	return nil
}

func (e *CloudflareEnforcer) unbanZone(ctx context.Context, zone, ip string) error {
	rules, err := e.listRulesForIP(ctx, zone, ip)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if !strings.HasPrefix(r.Notes, cfNotePrefix) {
			continue
		}
		if err := e.deleteRule(ctx, zone, r.ID); err != nil {
			return err
		}
	}
	return nil
}

func (e *CloudflareEnforcer) syncZone(ctx context.Context, zone string, want map[string]struct{}) error {
	current, err := e.listAllRules(ctx, zone)
	if err != nil {
		return err
	}

	// Index ezyshield-managed rules by IP value.
	managed := make(map[string]string) // ip → rule ID
	for _, r := range current {
		if strings.HasPrefix(r.Notes, cfNotePrefix) {
			managed[r.Configuration.Value] = r.ID
		}
	}

	for ip := range want {
		if _, exists := managed[ip]; !exists {
			slog.InfoContext(ctx, "enforce/cloudflare Sync: adding", "zone", zone, "ip", ip)
			if err := e.banZone(ctx, zone, ip); err != nil {
				return fmt.Errorf("add %s: %w", ip, err)
			}
		}
	}

	for ip, ruleID := range managed {
		if _, ok := want[ip]; !ok {
			slog.InfoContext(ctx, "enforce/cloudflare Sync: removing stale", "zone", zone, "ip", ip)
			if err := e.deleteRule(ctx, zone, ruleID); err != nil {
				return fmt.Errorf("del %s: %w", ip, err)
			}
		}
	}
	return nil
}

// ── API helpers ─────────────────────────────────────────────────────────────

// listRulesForIP fetches rules filtered by configuration value (IP).
func (e *CloudflareEnforcer) listRulesForIP(ctx context.Context, zone, ip string) ([]cfRule, error) {
	url := fmt.Sprintf("%s/zones/%s/firewall/access_rules/rules?configuration.target=%s&configuration.value=%s",
		e.baseURL, zone, cfTarget(ip), ip)
	return e.fetchPage(ctx, url)
}

// listAllRules fetches all access rules for the zone with pagination.
func (e *CloudflareEnforcer) listAllRules(ctx context.Context, zone string) ([]cfRule, error) {
	var all []cfRule
	page := 1
	for {
		url := fmt.Sprintf("%s/zones/%s/firewall/access_rules/rules?per_page=1000&page=%d",
			e.baseURL, zone, page)
		rules, info, err := e.fetchPageWithInfo(ctx, url)
		if err != nil {
			return nil, err
		}
		all = append(all, rules...)
		if len(rules) == 0 || len(all) >= info.TotalCount {
			break
		}
		page++
	}
	return all, nil
}

func (e *CloudflareEnforcer) fetchPage(ctx context.Context, url string) ([]cfRule, error) {
	rules, _, err := e.fetchPageWithInfo(ctx, url)
	return rules, err
}

func (e *CloudflareEnforcer) fetchPageWithInfo(ctx context.Context, url string) ([]cfRule, cfResultInfo, error) {
	if err := e.limiter.wait(ctx); err != nil {
		return nil, cfResultInfo{}, err
	}
	resp, err := e.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, cfResultInfo{}, err
	}
	defer resp.Body.Close() //nolint:errcheck
	var out cfListResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, cfResultInfo{}, fmt.Errorf("decode list response: %w", err)
	}
	if !out.Success {
		return nil, cfResultInfo{}, fmt.Errorf("cloudflare API error: %s", cfErrMsg(out.Errors))
	}
	return out.Result, out.ResultInfo, nil
}

func (e *CloudflareEnforcer) deleteRule(ctx context.Context, zone, ruleID string) error {
	if err := e.limiter.wait(ctx); err != nil {
		return err
	}
	url := fmt.Sprintf("%s/zones/%s/firewall/access_rules/rules/%s", e.baseURL, zone, ruleID)
	resp, err := e.doRequest(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck
	var out cfWriteResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return fmt.Errorf("decode delete response: %w", err)
	}
	if !out.Success {
		return fmt.Errorf("cloudflare delete error: %s", cfErrMsg(out.Errors))
	}
	slog.InfoContext(ctx, "enforce/cloudflare: deleted rule", "zone", zone, "rule_id", ruleID)
	return nil
}

// doRequest sets auth headers and performs the HTTP call.
// The token never appears in error messages (only method and URL are included).
func (e *CloudflareEnforcer) doRequest(ctx context.Context, method, url string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("create request %s %s: %w", method, url, err)
	}
	req.Header.Set("Authorization", "Bearer "+e.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http %s %s: %w", method, url, err)
	}
	return resp, nil
}

func (e *CloudflareEnforcer) isAllowlisted(t sdk.Target) bool {
	addr, ok := targetAddr(t)
	if !ok {
		return false
	}
	for _, p := range e.allowlist {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// cfTarget returns "ip" for a bare address or "ip_range" for a CIDR prefix.
func cfTarget(ip string) string {
	if strings.Contains(ip, "/") {
		return "ip_range"
	}
	return "ip"
}

func cfErrMsg(errs []cfAPIError) string {
	if len(errs) == 0 {
		return "unknown error"
	}
	parts := make([]string, len(errs))
	for i, ce := range errs {
		parts[i] = fmt.Sprintf("%d: %s", ce.Code, ce.Message)
	}
	return strings.Join(parts, "; ")
}

// ── Cloudflare API wire types ───────────────────────────────────────────────

type cfConfiguration struct {
	Target string `json:"target"`
	Value  string `json:"value"`
}

type cfRule struct {
	ID            string          `json:"id"`
	Mode          string          `json:"mode"`
	Configuration cfConfiguration `json:"configuration"`
	Notes         string          `json:"notes"`
}

type cfAPIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cfResultInfo struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Count      int `json:"count"`
	TotalCount int `json:"total_count"`
}

type cfListResp struct {
	Success    bool         `json:"success"`
	Errors     []cfAPIError `json:"errors"`
	Result     []cfRule     `json:"result"`
	ResultInfo cfResultInfo `json:"result_info"`
}

type cfWriteResp struct {
	Success bool         `json:"success"`
	Errors  []cfAPIError `json:"errors"`
	Result  *cfRule      `json:"result"`
}

type cfCreateRuleReq struct {
	Mode          string          `json:"mode"`
	Configuration cfConfiguration `json:"configuration"`
	Notes         string          `json:"notes"`
}
