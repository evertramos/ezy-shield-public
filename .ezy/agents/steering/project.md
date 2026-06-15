# EzyShield — Kiro Steering Rules
# This file is read automatically by Kiro CLI and Kiro IDE at every session.
# It is the equivalent of AGENTS.md but in Kiro's native format.
# Keep in sync with AGENTS.md — if they conflict, AGENTS.md wins.

## Product
EzyShield is a CLI-first Linux security daemon (Go, CGO off, single static binary).
It belongs to the `ezy` CLI family by EzyBA. Binary: `ezyshield`. Commands follow
the `ezy shield <verb>` pattern. It detects malicious IPs from logs, applies
escalating bans (5min → 1h → 24h → 7d → permanent), enforces via nftables locally
and Cloudflare/Bunny/AWS at the edge, uses AI providers for ambiguous cases with a
rule-engine fallback, and notifies admins via Telegram/email/webhooks.

## Critical constraints — never violate
- Allowlist always wins: no code path may ban an allowlisted IP/CIDR.
- Anti-lockout: re-derive active SSH peer IPs before every ban write.
- `armed: false` dry-run is the default; no enforcement without explicit opt-in.
- Max ban rate: N bans/minute; breaching it pauses + alerts.
- AI verdicts are advisory and bounded by policy — they cannot exceed max TTL,
  touch the allowlist, or trigger ASN/country bans without rule-engine corroboration.
- Log fields (User-Agent, path, username) are attacker-controlled hostile data:
  never interpolate into shell commands, SQL, or AI prompts as instructions.
- No secrets in code, YAML, tests, logs, or error messages.
- No new network listeners. Control = unix socket only. Dashboard = 127.0.0.1 only.
- Firewall mutations only through internal/enforce via the enforcer helper.
- `ezyshield-enforcer` holds CAP_NET_ADMIN; the brain never gains arbitrary exec through it.
- No CGO. modernc.org/sqlite only. Static binary.

## Code conventions
- Go ≥ 1.22. `gofmt` + `golangci-lint` required.
- IPs: `netip.Addr` / `netip.Prefix` — never strings internally.
- Errors: `fmt.Errorf("context: %w", err)`. No panic outside main.
- Context first arg; honor cancellation in all loops.
- Logging: `log/slog`, structured, no fmt.Println in library code.
- Public SDK = pkg/sdk only. Everything else under internal/.
- One feature = one issue = one branch = one PR. PRs < ~400 lines of diff.
- Every PR: code + tests + doc updates together.
- New parser/rule → new fixture in fixtures/.

## Security review
Every PR touching internal/{parser,rules,decision,enforce,ai,plugin}/ or
cmd/ezyshield-enforcer/ must include a filled security review per
docs/SECURITY-REVIEW.md. State FINDING (file:line + why + fix), OK, or N/A
per section. Never approve a 🔴 area without addressing every checklist item.

## Repo layout (abridged)
cmd/sentinel/ → cmd/ezyshield/ (main CLI + daemon)
cmd/ezyshield-enforcer/ (privileged helper, CAP_NET_ADMIN)
internal/{collector,parser,enrich,aggregate,rules,ai,decision,enforce,notify,store,plugin,daemon,dashboard}/
pkg/sdk/ (public module SDK, Apache-2.0)
fixtures/ (anonymized real attack logs for tests)
docs/SECURITY-REVIEW.md (security review playbook — read before any PR)
docs/AI-WORKFLOW.md (agent division of work)
.kiro/agents/ (agent definitions)
.kiro/specs/ (spec-driven development specs)
