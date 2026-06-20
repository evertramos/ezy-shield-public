package enforce

import (
	"context"
	"net/netip"
	"time"
)

// NewCFEnforcerForTest constructs a CloudflareEnforcer with a pre-resolved
// token and a custom base URL, for use in tests only.
func NewCFEnforcerForTest(token, baseURL string, zoneIDs []string) *CloudflareEnforcer {
	return newCFEnforcerForTest(token, baseURL, zoneIDs)
}

// NewCFEnforcerWithAllowlist constructs a CloudflareEnforcer for tests with
// an explicit allowlist.
func NewCFEnforcerWithAllowlist(token, baseURL string, zoneIDs []string, allowlist []netip.Prefix) *CloudflareEnforcer {
	e := newCFEnforcerForTest(token, baseURL, zoneIDs)
	e.allowlist = allowlist
	return e
}

// NewCFEnforcerWithExprMax constructs a CloudflareEnforcer for tests with a
// custom expression size limit, used to trigger expression splitting with few IPs.
func NewCFEnforcerWithExprMax(token, baseURL string, zoneIDs []string, exprMax int) *CloudflareEnforcer {
	e := newCFEnforcerForTest(token, baseURL, zoneIDs)
	e.exprMax = exprMax
	return e
}

// NewCFEnforcerWithDebounce constructs a CloudflareEnforcer with a custom
// debounce interval for testing batched-push behaviour.
func NewCFEnforcerWithDebounce(token, baseURL string, zoneIDs []string, debounce time.Duration) *CloudflareEnforcer {
	e := newCFEnforcerForTest(token, baseURL, zoneIDs)
	e.debounceInterval = debounce
	return e
}

// NewCFEnforcerWithDebounceAndCtx constructs a CloudflareEnforcer with a custom
// debounce interval and a service context, for testing context-cancellation behaviour.
func NewCFEnforcerWithDebounceAndCtx(ctx context.Context, token, baseURL string, zoneIDs []string, debounce time.Duration) *CloudflareEnforcer {
	e := newCFEnforcerForTestWithCtx(ctx, token, baseURL, zoneIDs)
	e.debounceInterval = debounce
	return e
}
