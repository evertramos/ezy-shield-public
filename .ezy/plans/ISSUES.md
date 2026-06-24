# Initial GitHub Issues (Phase 0 + Phase 1)

Each issue below maps 1:1 to `.ezy/scripts/create-issues.sh`, which creates them via the `gh` CLI. Work them roughly in order — each one is sized for a single AI-agent session and a reviewable PR.

---

## #1 — Repo scaffolding + CI pipeline
**Labels:** phase-0, infra
Set up Go module, Makefile, and GitHub Actions.

**Acceptance criteria**
- [ ] `go mod init` done; Go ≥ 1.22 in `go.mod`
- [ ] `Makefile` targets: `build`, `lint`, `test`, `clean`
- [ ] `.github/workflows/ci.yaml`: gofmt check, golangci-lint, `go test -race ./...` on push/PR
- [ ] `.github/workflows/codeql.yaml` enabled for Go
- [ ] `.golangci.yml` with a sane linter set (govet, errcheck, staticcheck, gosec)
- [ ] PR template with checklist (tests added, docs updated, AGENTS.md followed)
- [ ] CI is green on main

## #2 — CLI skeleton with cobra
**Labels:** phase-0, cli
Create `cmd/ezyshield` with cobra: `version`, `init`, `status`, `doctor` (stubs OK where noted).

**Acceptance criteria**
- [ ] `ezyshield version` prints version, commit, build date (injected via ldflags)
- [ ] `ezyshield init` creates `/etc/ezyshield/{config,policy}.yaml` from embedded examples (respects `--config-dir` for tests)
- [ ] `ezyshield status` prints "daemon not running" gracefully when socket absent
- [ ] `ezyshield doctor` checks: config exists/parses, file permissions (0600 on secrets), nft binary present, journald readable — each check PASS/FAIL with hint
- [ ] Every command supports `--json`
- [ ] Shell completion generation (`ezyshield completion bash|zsh`)
- [ ] Unit tests for doctor checks using a temp dir

## #3 — Config loading + validation
**Labels:** phase-0, config
YAML config + policy loading with strict validation.

**Acceptance criteria**
- [ ] Structs for `config.yaml` and `policy.yaml` per ARCHITECTURE.md §7
- [ ] Unknown YAML keys = error (strict mode), with line numbers in messages
- [ ] Default strike table: 5m, 1h, 24h, 168h, permanent — used when policy omits it
- [ ] Secrets fields refuse inline values (must be `env:VARNAME` reference); validated at load
- [ ] JSON schema files generated/stored in `docs/schemas/config/`; example configs in `configs/` validate against them in CI
- [ ] ≥ 90% test coverage on the config package

## #4 — SQLite store + migrations
**Labels:** phase-0, storage
Persistence layer with modernc.org/sqlite (no CGO).

**Acceptance criteria**
- [ ] Embedded migrations (append-only) with `schema_migrations` table
- [ ] Tables: `offenders`, `strikes`, `bans_active`, `verdicts`, `ai_usage`, `audit_log`
- [ ] Store API: RecordStrike, GetStrikeCount(ip), ActiveBans, ExpireBans(now), Audit(action)
- [ ] `audit_log` has no UPDATE/DELETE code paths (append-only by construction)
- [ ] Every offender row keeps first_seen, last_seen, total strikes — including 1-strike IPs (never pruned)
- [ ] WAL mode enabled; concurrent read test passes with `-race`

## #5 — auth.log / journald collector + SSH parser
**Labels:** phase-1, detection
Tail SSH auth events and parse them into Events.

**Acceptance criteria**
- [ ] File tailer (inotify + rotation-safe) for `/var/log/auth.log`; journald reader (`sshd` unit) behind the same Collector interface
- [ ] Parser emits `ssh_fail`, `ssh_invalid_user`, `ssh_accept` events with IP (v4+v6) and username field
- [ ] `fixtures/ssh/` with ≥ 5 real-world (anonymized) samples incl. IPv6 and "Invalid user" variants; golden-file tests
- [ ] Malformed lines are skipped with a debug log, never crash
- [ ] Benchmark: ≥ 50k lines/sec parsed on CI hardware

## #6 — Nginx access log parser
**Labels:** phase-1, detection
Parse combined + JSON nginx access logs into Events.

**Acceptance criteria**
- [ ] Supports default "combined" format and JSON logs (auto-detect per line)
- [ ] Extracts: IP, method, path, status, UA, bytes; respects `X-Forwarded-For` only when `trusted_proxies` configured (anti-spoofing test required)
- [ ] `fixtures/nginx/` with scanner traffic (wp-login, .env probes), scraper bursts, and normal traffic; golden tests
- [ ] Documented: how to add a custom log format (regex in config)

## #7 — Aggregator + rule engine (offline detection)
**Labels:** phase-1, detection, core
Per-IP sliding windows + the always-available fallback engine.

**Acceptance criteria**
- [ ] Aggregator: per-IP windows (configurable, default 60s/10m) producing Aggregates with kind counts and capped samples
- [ ] Rules implemented: SSH fails ≥ N/window; HTTP 404-storm ratio; scanner-path signatures (embedded list, ≥ 30 paths, overridable); bad-UA list; req/s threshold
- [ ] Output is a `Verdict` (score 0–100, category, reason) per ARCHITECTURE.md §3
- [ ] Fixture-driven tests: each fixture file has an expected-verdicts golden file
- [ ] Verified-bot protection: Googlebot/Bingbot IPs pass reverse-DNS check → score forced to 0 (test with mocked resolver)
- [ ] Pure functions only — no I/O in this package

## #8 — Decision engine: strikes, allowlist, anti-lockout
**Labels:** phase-1, core, security
The safety-critical heart. Read AGENTS.md Hard Rules first.

**Acceptance criteria**
- [ ] Strike escalation from policy (default 5m→1h→24h→7d→permanent); repeat strike when an *active or expired* offender re-offends
- [ ] Score ≥ ban_threshold (default 70) ⇒ strike; 40–69 ⇒ notify-only action; < 40 ⇒ record only
- [ ] Allowlist (IPs/CIDRs) checked FIRST; allowlisted IPs can never receive an Action other than record
- [ ] Anti-lockout: at startup and before every ban, current SSH peer IPs (from `ss`/proc) + admin CIDRs are merged into a runtime allowlist; unit test simulates banning own session and must fail safe
- [ ] Global rate limit: max N ban actions/minute (default 30); breach ⇒ pause + critical notification
- [ ] Dry-run mode: full pipeline runs, actions logged with `would_ban`, nothing enforced; **dry-run is the default until config sets `armed: true`**
- [ ] Property-based tests on escalation logic

## #9 — nftables enforcer + privileged helper
**Labels:** phase-1, enforcement, security
Actual blocking, with privilege separation.

**Acceptance criteria**
- [ ] `cmd/ezyshield-enforcer`: separate binary, accepts only `add/del/flush/list` over a root-owned unix socket; rejects anything else; no shell-out (use nft netlink lib or `nft -f` with generated atomic file)
- [ ] Dedicated table/set (`inet ezyshield blocked`) with timeout-based entries (TTL handled by nftables itself where possible)
- [ ] `Sync()` reconciles set contents with `bans_active` at startup
- [ ] Crash-safety: rules applied atomically; `ezyshield disable --all` flushes the set and exits
- [ ] Integration test in a network namespace (CI-safe, no host firewall changes)
- [ ] systemd units: `ezyshield.service` (hardened, non-root) + `ezyshield-enforcer.service` (CAP_NET_ADMIN only)

## #10 — Telegram + email notifiers
**Labels:** phase-1, notify
First two notification channels.

**Acceptance criteria**
- [ ] Notifier interface per ARCHITECTURE.md; registry pattern for adding channels
- [ ] Telegram: bot token via env; sends ban/unban/dry-run-summary messages with IP, country/ASN, strike #, reason; Markdown-safe escaping (injection test with hostile log content)
- [ ] Email: SMTP with STARTTLS/implicit TLS; plain-text body
- [ ] Severity routing (config: which events go to which channel) + dedup window (same IP+reason ≤ 1 msg / 10 min)
- [ ] `ezyshield test-notify <channel>` command
- [ ] Mock-server tests for both; no live calls in CI

## #11 — `watch` daemon: wiring + unix socket API
**Labels:** phase-1, core
Glue everything into the long-running mode.

**Acceptance criteria**
- [ ] `ezyshield watch` runs collectors → pipeline → actions with graceful shutdown (SIGTERM drains in-flight work)
- [ ] Unix socket `/run/ezyshield/ezyshield.sock` (0660) serving: status, list, ban, unban, allow — used by the CLI commands
- [ ] `ezyshield ban/unban/list/allow` work end-to-end against a running daemon
- [ ] Watchdog: on panic, recovers, flushes any partially-written ruleset, notifies
- [ ] Resource bounds: memory cap on aggregator (LRU per-IP state), documented
- [ ] End-to-end test: feed fixture log through a fake collector ⇒ expect strike recorded + (dry-run) action logged + notification mock called

## #12 — Anthropic AI provider + token budget + verdict cache
**Labels:** phase-1, ai
First AI provider, built token-frugal from day one.

**Acceptance criteria**
- [ ] AIProvider interface implemented for the Anthropic Messages API (key via env only)
- [ ] Prompt wraps aggregates as **data** (JSON), demands JSON-schema response; non-conforming reply ⇒ one retry ⇒ fallback to rules verdict
- [ ] Only aggregates with rule score in the "ambiguous band" (config, default 30–75) are sent; obvious cases never call AI
- [ ] Daily token budget enforced; near-budget ⇒ harsher summarization; exceeded ⇒ rules-only with one notification
- [ ] Verdict cache keyed by (IP behavior signature) with TTL — identical patterns never re-queried
- [ ] `ai_usage` rows record tokens + cost estimate per call; `ezyshield status` shows today's spend
- [ ] Sanity bounds: AI verdict can't exceed policy max TTL, can't name allowlisted IPs (tests for both)
- [ ] Recorded-response tests; zero live API calls in CI

## #13 — `ezyshield scan`: service & port discovery + drift alerts
**Labels:** phase-1, detection, security
Inventory listeners, map them to owners/containers/logs, and alert on new ones.

**Acceptance criteria**
- [ ] `ezyshield scan` lists every listening socket (netlink/`ss`) with PID, binary path, user, bind address, and public/local classification
- [ ] Maps each listener to its owner: systemd unit (via cgroup) or Docker/Podman container (name, image, port mapping)
- [ ] For each service, resolves log source: journald unit, container logging driver + path (`json-file` → `/var/lib/docker/containers/<id>/<id>-json.log`, bind-mount, or journald)
- [ ] Public listeners with no resolvable log source are reported as `⚠ no logs` (never silently skipped)
- [ ] `--json` output; results stored as a baseline in SQLite
- [ ] Re-running detects diffs; a NEW listener vs baseline emits a suspicious-event notification (esp. binaries in /tmp or with no package owner, or owned by service users)
- [ ] Optional scheduled rescans via `scan.interval` config; daemon runs them
- [ ] Tests use fixture `ss`/container-metadata snapshots (no live docker required in CI)
- [ ] `ezyshield init` runs a first scan and offers to add discovered log sources to config

## #14 — Security test harness: fuzzing, govulncheck, gosec, lock-out test
**Labels:** phase-1, security, infra
Make the threat model enforceable in CI, not just documented.

**Acceptance criteria**
- [ ] `go test -fuzz` targets for every parser (authlog, nginx) with a seed corpus of malformed/oversized/binary/ANSI-injection inputs; short fuzz run wired into CI
- [ ] `govulncheck ./...` runs in CI and fails on known vulns
- [ ] `gosec` (or golangci-lint gosec linters) enabled and clean
- [ ] A dedicated **anti-lockout test**: simulate the daemon trying to ban the active SSH peer and an allowlisted IP/CDN range — must be impossible (asserts §2 of SECURITY-REVIEW.md)
- [ ] A **prompt-injection test**: feed log content containing instruction-like text + an off-schema "verdict"; assert it's rejected and policy clamps apply (§5)
- [ ] A **secret-leak test**: assert tokens never appear in logs/error strings/process args
- [ ] CONTRIBUTING/AGENTS reference these as required gates

---

### Suggested labels to create
`phase-0`, `phase-1`, `core`, `cli`, `config`, `storage`, `detection`, `enforcement`, `notify`, `ai`, `infra`, `security`, `good-first-issue`
