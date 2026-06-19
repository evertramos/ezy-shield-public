package enforce

import "net/netip"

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
