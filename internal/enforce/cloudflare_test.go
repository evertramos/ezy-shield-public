package enforce_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/evertramos/ezy-shield/internal/enforce"
	"github.com/evertramos/ezy-shield/pkg/sdk"
)

// ── mock Cloudflare server ──────────────────────────────────────────────────

type cfMockRule struct {
	ID     string
	Mode   string
	Target string
	Value  string
	Notes  string
}

type cfMock struct {
	mu       sync.Mutex
	rules    map[string]cfMockRule // rule ID → rule
	nextID   int
	reqCount atomic.Int32
}

func newCFMock() *cfMock {
	return &cfMock{rules: make(map[string]cfMockRule)}
}

func (m *cfMock) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		m.reqCount.Add(1)
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
		// parts: ["zones", zoneID, "firewall", "access_rules", "rules"] or [..., ruleID]
		if len(parts) < 5 {
			http.NotFound(w, r)
			return
		}
		switch {
		case r.Method == http.MethodPost && len(parts) == 5:
			m.handleCreate(w, r)
		case r.Method == http.MethodGet && len(parts) == 5:
			m.handleList(w, r)
		case r.Method == http.MethodDelete && len(parts) == 6:
			m.handleDelete(w, r, parts[5])
		default:
			http.NotFound(w, r)
		}
	})
	return mux
}

type cfWireConfig struct {
	Target string `json:"target"`
	Value  string `json:"value"`
}

type cfWireRule struct {
	ID            string       `json:"id"`
	Mode          string       `json:"mode"`
	Configuration cfWireConfig `json:"configuration"`
	Notes         string       `json:"notes"`
}

type cfWireCreate struct {
	Mode          string       `json:"mode"`
	Configuration cfWireConfig `json:"configuration"`
	Notes         string       `json:"notes"`
}

type cfWireListResp struct {
	Success    bool         `json:"success"`
	Errors     []any        `json:"errors"`
	Result     []cfWireRule `json:"result"`
	ResultInfo struct {
		Page       int `json:"page"`
		PerPage    int `json:"per_page"`
		Count      int `json:"count"`
		TotalCount int `json:"total_count"`
	} `json:"result_info"`
}

type cfWireWriteResp struct {
	Success bool        `json:"success"`
	Errors  []any       `json:"errors"`
	Result  *cfWireRule `json:"result"`
}

func (m *cfMock) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req cfWireCreate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.nextID++
	id := fmt.Sprintf("rule-%d", m.nextID)
	rule := cfMockRule{
		ID:     id,
		Mode:   req.Mode,
		Target: req.Configuration.Target,
		Value:  req.Configuration.Value,
		Notes:  req.Notes,
	}
	m.rules[id] = rule
	m.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfWireWriteResp{
		Success: true,
		Result: &cfWireRule{
			ID:            id,
			Mode:          rule.Mode,
			Configuration: cfWireConfig{Target: rule.Target, Value: rule.Value},
			Notes:         rule.Notes,
		},
	})
}

func (m *cfMock) handleList(w http.ResponseWriter, r *http.Request) {
	filterTarget := r.URL.Query().Get("configuration.target")
	filterValue := r.URL.Query().Get("configuration.value")

	m.mu.Lock()
	var result []cfWireRule
	for _, rule := range m.rules {
		if filterTarget != "" && rule.Target != filterTarget {
			continue
		}
		if filterValue != "" && rule.Value != filterValue {
			continue
		}
		result = append(result, cfWireRule{
			ID:            rule.ID,
			Mode:          rule.Mode,
			Configuration: cfWireConfig{Target: rule.Target, Value: rule.Value},
			Notes:         rule.Notes,
		})
	}
	total := len(result)
	m.mu.Unlock()

	var resp cfWireListResp
	resp.Success = true
	resp.Result = result
	resp.ResultInfo.TotalCount = total
	resp.ResultInfo.Count = total
	resp.ResultInfo.Page = 1
	resp.ResultInfo.PerPage = 1000

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (m *cfMock) handleDelete(w http.ResponseWriter, r *http.Request, ruleID string) {
	_ = r
	m.mu.Lock()
	rule, ok := m.rules[ruleID]
	if ok {
		delete(m.rules, ruleID)
	}
	m.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if !ok {
		_ = json.NewEncoder(w).Encode(cfWireWriteResp{Success: false})
		return
	}
	_ = json.NewEncoder(w).Encode(cfWireWriteResp{
		Success: true,
		Result: &cfWireRule{
			ID:            rule.ID,
			Mode:          rule.Mode,
			Configuration: cfWireConfig{Target: rule.Target, Value: rule.Value},
			Notes:         rule.Notes,
		},
	})
}

func (m *cfMock) ruleCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rules)
}

func (m *cfMock) hasRule(ip string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rules {
		if r.Value == ip {
			return true
		}
	}
	return false
}

// newMockCFServer starts an httptest server backed by cfMock.
func newMockCFServer(t *testing.T) (*cfMock, *httptest.Server) {
	t.Helper()
	mock := newCFMock()
	ts := httptest.NewServer(mock.handler())
	t.Cleanup(ts.Close)
	return mock, ts
}

// ── Ban tests ──────────────────────────────────────────────────────────────

func TestCFBan_CreatesRule(t *testing.T) {
	mock, ts := newMockCFServer(t)
	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})

	ip := netip.MustParseAddr("1.2.3.4")
	if err := e.Ban(context.Background(), sdk.Target{IP: ip, TTL: time.Hour}); err != nil {
		t.Fatalf("Ban: %v", err)
	}
	if !mock.hasRule("1.2.3.4") {
		t.Error("expected rule for 1.2.3.4 to be created")
	}
}

func TestCFBan_CIDRTarget(t *testing.T) {
	mock, ts := newMockCFServer(t)
	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})

	pfx := netip.MustParsePrefix("10.0.0.0/8")
	if err := e.Ban(context.Background(), sdk.Target{Prefix: pfx}); err != nil {
		t.Fatalf("Ban CIDR: %v", err)
	}
	if !mock.hasRule("10.0.0.0/8") {
		t.Error("expected rule for 10.0.0.0/8")
	}
}

func TestCFBan_MultiZone_BansEach(t *testing.T) {
	mock, ts := newMockCFServer(t)
	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1", "zone2"})

	ip := netip.MustParseAddr("5.5.5.5")
	if err := e.Ban(context.Background(), sdk.Target{IP: ip}); err != nil {
		t.Fatalf("Ban: %v", err)
	}
	// Two zones → two POST calls → two rules with the same IP value.
	if mock.ruleCount() != 2 {
		t.Errorf("expected 2 rules (one per zone), got %d", mock.ruleCount())
	}
}

func TestCFBan_AllowlistedIP_Refused(t *testing.T) {
	mock, ts := newMockCFServer(t)
	allowIP := netip.MustParseAddr("10.0.0.1")
	e := enforce.NewCFEnforcerWithAllowlist("tok", ts.URL, []string{"zone1"},
		[]netip.Prefix{netip.PrefixFrom(allowIP, 32)})

	err := e.Ban(context.Background(), sdk.Target{IP: allowIP, TTL: time.Minute})
	if err == nil {
		t.Fatal("expected error banning allowlisted IP, got nil")
	}
	if mock.ruleCount() != 0 {
		t.Error("expected no API calls for allowlisted IP")
	}
}

func TestCFBan_ASNTarget_Rejected(t *testing.T) {
	_, ts := newMockCFServer(t)
	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})

	err := e.Ban(context.Background(), sdk.Target{ASN: 1234})
	if err == nil {
		t.Fatal("expected error for ASN target (not supported)")
	}
}

func TestCFBan_NotePrefix(t *testing.T) {
	mock, ts := newMockCFServer(t)
	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})

	ip := netip.MustParseAddr("9.9.9.9")
	if err := e.Ban(context.Background(), sdk.Target{IP: ip}); err != nil {
		t.Fatalf("Ban: %v", err)
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	for _, r := range mock.rules {
		if r.Value == "9.9.9.9" {
			if !strings.HasPrefix(r.Notes, "ezyshield") {
				t.Errorf("notes should start with 'ezyshield', got %q", r.Notes)
			}
			return
		}
	}
	t.Error("rule for 9.9.9.9 not found")
}

// ── Unban tests ────────────────────────────────────────────────────────────

func TestCFUnban_DeletesOwnRule(t *testing.T) {
	mock, ts := newMockCFServer(t)
	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})

	ip := netip.MustParseAddr("7.7.7.7")
	if err := e.Ban(context.Background(), sdk.Target{IP: ip}); err != nil {
		t.Fatalf("Ban: %v", err)
	}
	if mock.ruleCount() != 1 {
		t.Fatal("expected 1 rule after ban")
	}
	if err := e.Unban(context.Background(), sdk.Target{IP: ip}); err != nil {
		t.Fatalf("Unban: %v", err)
	}
	if mock.ruleCount() != 0 {
		t.Errorf("expected 0 rules after unban, got %d", mock.ruleCount())
	}
}

func TestCFUnban_SkipsNonEzyshieldRules(t *testing.T) {
	mock, ts := newMockCFServer(t)
	// Manually inject a rule NOT owned by ezyshield.
	mock.mu.Lock()
	mock.nextID++
	id := fmt.Sprintf("rule-%d", mock.nextID)
	mock.rules[id] = cfMockRule{
		ID: id, Mode: "block", Target: "ip", Value: "8.8.8.8",
		Notes: "manual rule",
	}
	mock.mu.Unlock()

	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})
	ip := netip.MustParseAddr("8.8.8.8")
	if err := e.Unban(context.Background(), sdk.Target{IP: ip}); err != nil {
		t.Fatalf("Unban: %v", err)
	}
	// The non-ezyshield rule must remain.
	if mock.ruleCount() != 1 {
		t.Errorf("expected non-ezyshield rule to survive unban, got %d rules", mock.ruleCount())
	}
}

func TestCFUnban_NoRule_NoError(t *testing.T) {
	_, ts := newMockCFServer(t)
	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})

	// Unban an IP that was never banned — must be a no-op, not an error.
	if err := e.Unban(context.Background(), sdk.Target{IP: netip.MustParseAddr("3.3.3.3")}); err != nil {
		t.Fatalf("Unban on absent IP returned error: %v", err)
	}
}

// ── Sync tests ─────────────────────────────────────────────────────────────

func TestCFSync_AddsMissingRemovesStale(t *testing.T) {
	mock, ts := newMockCFServer(t)
	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})

	// Pre-ban 1.1.1.1 (should stay) and 2.2.2.2 (stale → remove).
	for _, ip := range []string{"1.1.1.1", "2.2.2.2"} {
		a := netip.MustParseAddr(ip)
		if err := e.Ban(context.Background(), sdk.Target{IP: a}); err != nil {
			t.Fatalf("pre-ban %s: %v", ip, err)
		}
	}

	want := []sdk.Target{
		{IP: netip.MustParseAddr("1.1.1.1")}, // keep
		{IP: netip.MustParseAddr("3.3.3.3")}, // add
	}
	if err := e.Sync(context.Background(), want); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	if mock.hasRule("2.2.2.2") {
		t.Error("stale 2.2.2.2 should have been removed")
	}
	if !mock.hasRule("1.1.1.1") {
		t.Error("1.1.1.1 should still be present")
	}
	if !mock.hasRule("3.3.3.3") {
		t.Error("3.3.3.3 should have been added")
	}
}

func TestCFSync_EmptyWant_RemovesAll(t *testing.T) {
	mock, ts := newMockCFServer(t)
	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})

	for _, ip := range []string{"1.1.1.1", "2.2.2.2"} {
		a := netip.MustParseAddr(ip)
		if err := e.Ban(context.Background(), sdk.Target{IP: a}); err != nil {
			t.Fatalf("pre-ban: %v", err)
		}
	}
	if err := e.Sync(context.Background(), nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if mock.ruleCount() != 0 {
		t.Errorf("expected 0 rules after sync with empty want, got %d", mock.ruleCount())
	}
}

func TestCFSync_SkipsAllowlisted(t *testing.T) {
	mock, ts := newMockCFServer(t)
	allow := netip.MustParsePrefix("10.0.0.0/8")
	e := enforce.NewCFEnforcerWithAllowlist("tok", ts.URL, []string{"zone1"},
		[]netip.Prefix{allow})

	want := []sdk.Target{
		{IP: netip.MustParseAddr("10.1.2.3")}, // allowlisted — skip
		{IP: netip.MustParseAddr("5.5.5.5")},  // not allowlisted — ban
	}
	if err := e.Sync(context.Background(), want); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if mock.ruleCount() != 1 {
		t.Errorf("expected 1 rule (non-allowlisted only), got %d", mock.ruleCount())
	}
	if !mock.hasRule("5.5.5.5") {
		t.Error("expected rule for 5.5.5.5")
	}
}

func TestCFSync_PreservesNonEzyshieldRules(t *testing.T) {
	mock, ts := newMockCFServer(t)
	// Inject a rule not created by ezyshield.
	mock.mu.Lock()
	mock.nextID++
	externalID := fmt.Sprintf("rule-%d", mock.nextID)
	mock.rules[externalID] = cfMockRule{
		ID: externalID, Mode: "block", Target: "ip", Value: "99.99.99.99",
		Notes: "manually created",
	}
	mock.mu.Unlock()

	e := enforce.NewCFEnforcerForTest("tok", ts.URL, []string{"zone1"})
	// Sync with empty want — must not touch the non-ezyshield rule.
	if err := e.Sync(context.Background(), nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if !mock.hasRule("99.99.99.99") {
		t.Error("non-ezyshield rule should not be removed by Sync")
	}
}

// ── Name test ──────────────────────────────────────────────────────────────

func TestCFName(t *testing.T) {
	e := enforce.NewCFEnforcerForTest("tok", "http://localhost", []string{"z1"})
	if got := e.Name(); got != "cloudflare" {
		t.Errorf("Name() = %q, want 'cloudflare'", got)
	}
}

// ── Secret-leak gate (SECURITY-REVIEW §4) ─────────────────────────────────

// TestCFBan_TokenNotInError verifies the API token never appears in error
// messages from a failed API call (Hard Rule §3).
func TestCFBan_TokenNotInError(t *testing.T) {
	const secret = "SUPER-SECRET-CF-TOKEN-xyz999"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"errors":  []map[string]any{{"code": 403, "message": "Forbidden"}},
		})
	}))
	defer ts.Close()

	e := enforce.NewCFEnforcerForTest(secret, ts.URL, []string{"zone1"})
	err := e.Ban(context.Background(), sdk.Target{IP: netip.MustParseAddr("1.2.3.4")})
	if err == nil {
		t.Fatal("expected error from API failure")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("API token leaked into error message: %q", err.Error())
	}
}

// ── MultiEnforcer tests ────────────────────────────────────────────────────

func TestMultiEnforcer_Name(t *testing.T) {
	m := enforce.NewMulti(
		enforce.NewCFEnforcerForTest("t", "http://localhost", []string{"z"}),
		enforce.NewCFEnforcerForTest("t", "http://localhost", []string{"z"}),
	)
	if got := m.Name(); got != "cloudflare+cloudflare" {
		t.Errorf("Name() = %q", got)
	}
}

func TestMultiEnforcer_BanBothEnforcers(t *testing.T) {
	mock1, ts1 := newMockCFServer(t)
	mock2, ts2 := newMockCFServer(t)
	e1 := enforce.NewCFEnforcerForTest("t", ts1.URL, []string{"z"})
	e2 := enforce.NewCFEnforcerForTest("t", ts2.URL, []string{"z"})
	m := enforce.NewMulti(e1, e2)

	ip := netip.MustParseAddr("1.2.3.4")
	if err := m.Ban(context.Background(), sdk.Target{IP: ip}); err != nil {
		t.Fatalf("Ban: %v", err)
	}
	if !mock1.hasRule("1.2.3.4") {
		t.Error("enforcer 1 should have banned 1.2.3.4")
	}
	if !mock2.hasRule("1.2.3.4") {
		t.Error("enforcer 2 should have banned 1.2.3.4")
	}
}

func TestMultiEnforcer_ContinuesOnPartialFailure(t *testing.T) {
	// e1 will fail (closed port); e2 should still be called.
	mock2, ts2 := newMockCFServer(t)
	e1 := enforce.NewCFEnforcerForTest("t", "http://127.0.0.1:1", []string{"z"})
	e2 := enforce.NewCFEnforcerForTest("t", ts2.URL, []string{"z"})
	m := enforce.NewMulti(e1, e2)

	ip := netip.MustParseAddr("2.2.2.2")
	err := m.Ban(context.Background(), sdk.Target{IP: ip})
	// Error must be non-nil (e1 failed) but e2 must still have the rule.
	if err == nil {
		t.Error("expected combined error from partial failure")
	}
	if !mock2.hasRule("2.2.2.2") {
		t.Error("e2 should have banned 2.2.2.2 even though e1 failed")
	}
}
