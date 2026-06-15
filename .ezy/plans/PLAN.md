# Project Plan — AI-Assisted Intrusion Blocking CLI
*(working name: "EzyShield" — rename as you like)*

A CLI-first tool for Linux server admins that detects malicious IPs (attacks, scraping, brute force), uses AI (Claude / Kiro / Copilot CLIs or cloud APIs) to analyze minimized logs, blocks at the firewall and/or edge (Cloudflare, Bunny, AWS), and notifies the admin. Extensible by the community through a module system.

---

## 1. Vision & Principles

- **Part of the `ezy` family (EzyBA).** The binary is `ezyshield`; it is designed so `ezy shield <verb>` works as the umbrella CLI grows. All verbs and flags are identical between `ezyshield init` and `ezy shield init`.
- **CLI-first.** Everything works headless via CLI. Dashboard is optional and localhost-only.
- **AI-assisted, never AI-dependent.** A deterministic rule engine always works offline; AI improves decisions when available.
- **Token-frugal.** Logs are normalized, deduplicated, and compressed before any AI call.
- **Fail-safe.** The tool must never lock the admin out of their own server.
- **Pluggable everything.** Detectors, AI providers, blockers, and notifiers are all plugins behind stable interfaces.
- **Secure by default.** Least privilege, signed releases, no open ports, secrets never in plaintext config.

---

## 2. High-Level Architecture

```
[Log Sources] → [Collector] → [Normalizer/Minimizer] → [Detection Engine]
                                                            ├─ Rule/Heuristic engine (always on, fallback)
                                                            └─ AI Analyzer (pluggable providers)
                                                                   ↓
                                                     [Decision Engine: score, TTL, policy]
                                                            ↓                     ↓
                                                   [Enforcement Layer]     [Notification Layer]
                                                   (local FW + edge APIs)  (Telegram, email, ...)
                                                            ↓
                                                   [State Store + Audit Log] ←→ [Local Dashboard]
```

### 2.1 Log Collectors (inputs)
- journald / syslog / rsyslog
- `auth.log` (SSH brute force), `fail2ban` logs (coexistence mode)
- Web servers: Nginx, Apache, Caddy, Traefik access/error logs
- Reverse proxies & app logs (JSON log support)
- Firewall logs: nftables/iptables, ufw, firewalld
- Docker / Podman container logs; Kubernetes (later phase)
- Open-port watch: integrate with `ss`/`netstat` snapshots, optional honeypot ports (tarpit) that instantly flag scanners
- Tail mode (real time) + batch mode (cron / on-demand analysis)

### 2.2 Normalizer / Minimizer (token optimization)
This is a core differentiator. Pipeline before any AI call:
1. **Parse** raw lines into structured events (IP, timestamp, method, path, UA, status, port, country/ASN).
2. **Redact** secrets/PII (emails, tokens, session IDs) — both for privacy and tokens.
3. **Deduplicate & aggregate**: "IP 1.2.3.4 → 412 requests to /wp-login.php in 60s" instead of 412 lines.
4. **Pre-filter** with the rule engine: only ambiguous/suspicious aggregates go to AI; obvious cases (known signatures, allowlisted IPs) are decided locally.
5. **Budgeting**: configurable max tokens per run/day per provider; summarize harder when near budget; cache AI verdicts per IP/pattern (don't re-ask about the same behavior).

### 2.3 AI Analyzer (pluggable providers)
Common interface: `analyze(events_summary) → verdict {ip, score 0–100, category, confidence, reason, suggested_action, ttl}`.
Providers:
- **Anthropic API** (direct HTTP) and **Claude Code CLI** (subprocess driver)
- **GitHub Copilot CLI** driver
- **Kiro CLI** driver
- **OpenAI / Gemini / any OpenAI-compatible endpoint** (covers many clouds)
- **Local LLM** via Ollama (privacy mode / air-gapped servers)
- Provider chain with priority + automatic failover and per-provider rate/cost limits.
- Structured output (JSON schema) enforced; reject/retry malformed responses.

### 2.4 Fallback / Rule Engine (always available)
- Threshold rules: req/s per IP, failed logins per minute, 404 storms, status-code ratios
- Signature rules: common scanner paths (`/wp-login.php`, `/.env`, `/phpmyadmin`), bad user agents, SQLi/XSS patterns in URLs
- Behavioral: port-scan detection, crawl patterns that ignore robots.txt, no-JS headless scrapers
- Reputation feeds: AbuseIPDB, Spamhaus DROP, blocklist.de, Tor exit list, datacenter-ASN lists (configurable)
- GeoIP / ASN enrichment (MaxMind GeoLite2 or IPinfo)
- **IP context classification** (surfaced on every alert and before every ban):
  - **Known CDN / proxy**: maintain a bundled, periodically-updated list of CDN/edge ranges — Cloudflare (published at cloudflare.com/ips), Bunny, Fastly, Akamai, AWS CloudFront, Google. If a flagged IP falls in one of these, warn the admin: *"this looks like a Cloudflare edge IP — banning it blocks ALL traffic through that edge, not the attacker. Did you forget `real_ip`/`trusted_proxies`?"* and refuse to hard-ban it without `--force`. This is the #1 self-inflicted outage in tools like this, so it's a guardrail, not just a label.
  - **Private / internal** (RFC1918, CGNAT 100.64/10, link-local, ULA): flag as internal. EzyShield still allows blocking these — **insider threats and compromised internal hosts are real** — but it tells the admin clearly that the source is inside the network/LAN, since that changes the response (isolate a box vs ban an internet attacker).
  - **Loopback / Docker bridge**: almost always a misconfiguration (logs showing `127.0.0.1` or `172.x` means the real client IP isn't reaching the logs); warn and link to the proxy `real_ip` fix rather than banning.
- This engine alone should make the tool useful with zero AI configured.

### 2.5 Decision Engine
- Combines rule score + AI score + reputation into a final score with configurable thresholds: *log only → notify → rate-limit → temp ban → long ban → ASN ban*
- TTL bans with automatic expiry + repeat-offender escalation: **5min → 1h → 24h → 7d → permanent** (all configurable). Strike history kept forever — including 1-strike IPs
- Allowlist always wins: own IPs, SSH session source, monitoring providers, search-engine bots (verified by reverse DNS), private/CGNAT ranges option
- **Dry-run / observe mode** (default for first 24–48h): logs what it *would* block
- Policy-as-code: YAML policies, versionable in git

### 2.6 Enforcement Layer (blockers, pluggable)
Local:
- nftables (preferred), iptables, ufw, firewalld
- ipset/nft sets for performance with thousands of IPs
- Optional fail2ban action integration (be a "brain" for fail2ban)
- tc-based rate limiting (throttle instead of block)
Edge / cloud:
- **Cloudflare**: IP/ASN/country rules, WAF custom rules, Lists API
- **BunnyCDN**: edge rule / IP block API
- **AWS**: WAF IPSets, Security Groups, Network ACLs
- Later: Fastly, Akamai, GCP Cloud Armor, Azure WAF, Hetzner/OVH/DigitalOcean firewalls
- Block by **IP, CIDR, ASN, or country**; sync state between local and edge; reconcile on restart.

### 2.7 Notification Layer (pluggable)
- Telegram bot (also accepts commands: `/unban`, `/status`, `/approve` — with auth)
- Email (SMTP), ntfy.sh, Gotify, Pushover
- Slack, Discord, Microsoft Teams webhooks
- WhatsApp (via Twilio/Meta Cloud API) and SMS (Twilio/Vonage)
- Generic webhook (JSON) for anything else
- Digest mode (hourly/daily summary) vs instant alerts by severity; quiet hours; dedup of repeated alerts
- **Interactive approvals**: "AI suggests banning ASN 12345 (confidence 71%) — approve?" via Telegram buttons

### 2.8 State, Storage, Audit
- SQLite (default, zero-dependency) with optional Postgres for fleets
- Tables: events, verdicts, bans (active/expired), AI calls + token cost, audit log of every action (who/what/why/when)
- Export: JSON/CSV; import/export blocklists; backup command

### 2.9 Dashboard (localhost-only, Kubernetes-style)
- Binds **only to 127.0.0.1** by default; refuses 0.0.0.0 without an explicit `--insecure-bind` flag + warning
- Access remotely via SSH tunnel (`ssh -L`) — documented as the official way, like `kubectl proxy`
- Short-lived token auth even on localhost (printed by `ezyshield dashboard token`)
- Read-only by default; mutations (unban etc.) require a second flag/permission
- Views: live event stream, active bans map, top attackers, AI verdicts + reasoning, token spend, ASN/country charts, audit trail
- Built as static files served by the binary — no Node runtime on the server

### 2.10 Service & Port Discovery — "what's actually running here?" (Phase 1 light, Phase 2 full)
On install (and on demand via `ezyshield scan`), EzyShield inventories the host so the admin — and the tool — know what's exposed *before* deciding what to protect. This is also a standalone value-add: most admins don't have a clean map of their own server.

**What it does**
1. **Enumerate listeners**: every process listening on a port (via `ss -tulpnH` / netlink), with PID, binary path, user, and bind address (is it `0.0.0.0` = public, or `127.0.0.1` = local-only?).
2. **Resolve ownership**: for each listener, identify the owning unit/container:
   - bare process → systemd unit (via cgroup) + binary hash
   - **Docker/Podman** → container name, image, and the published port mapping (read container metadata; the host port that maps to the container)
3. **Find the logs**: for each known service type, locate where its logs go:
   - systemd services → journald unit
   - containers → the container's logging driver and path. For the common `json-file` driver, the host path is `/var/lib/docker/containers/<id>/<id>-json.log`; for bind-mounted logs, the mounted host path; for `journald` driver, the journal. (See guide §1 — works great with setups like evertramos/nginx-proxy-automation that rotate the docker json logs.)
4. **Report gaps**: if a public listener has **no discoverable log source**, EzyShield tells the admin explicitly: *"Port 8080 (container `api`, image foo:latest) is public but I can't find its logs — point me at them in config or I can't protect it."* The admin fixes config; the tool never silently ignores an exposed service.
5. **Annotate each IP/binding** (feeds points below): flag bind addresses and remote peers as **public / private (RFC1918, CGNAT) / loopback / known-CDN** so the admin sees context.

**Rescan + drift alerting (security feature, not just convenience)**
- `ezyshield scan` re-runs anytime. EzyShield keeps a baseline of known listeners.
- A **new** listening service that wasn't there before is announced to the admin as a potential event: *"NEW listener: port 4444 opened by /tmp/.x (user www-data) 3 minutes ago — investigate."* A backdoor/bind-shell frequently shows up exactly this way, so an unexpected new open port is treated as suspicious by default.
- Optionally schedule periodic rescans (the daemon does this on an interval); diffs against baseline generate notifications.
- Ties into the Host Sensor (§2.11): a new listener owned by a service user, from a binary in `/tmp` or with no package owner, is high-signal.

### 2.11 Host Sensor — reverse shell & egress anomaly detection (Phase 4+)
**The problem**: a reverse shell is just an outbound TCP connection — often no tty, no auth event, nothing in app logs. Log-based detection (everything above) is blind to it. This requires a host sensor with escalating tiers of capability:

1. **Process inspection (tier 1, zero dependencies)** — periodic `/proc` sweep looking for the classic fingerprints:
   - any process whose stdin/stdout/stderr file descriptors point to a **socket** (the signature of `bash -i >& /dev/tcp/...` and most nc/socat/python shells)
   - shell/interpreter binaries (`bash`, `sh`, `python`, `perl`, `php`, `nc`, `socat`) holding established outbound connections
   - shells with no controlling tty but live network fds; suspicious parentage (e.g., `www-data`'s nginx/php-fpm spawning a shell)
2. **Egress baseline (tier 1.5)** — snapshot established outbound connections (`ss`/conntrack) and learn per-server norms: which binaries/users talk out, to which ports. Alert on novelty (php opening a connection to port 4444 — or any port — when it never has) and on **beaconing** (connections at regular intervals, a C2 pattern).
3. **auditd as a log source (tier 2)** — fits our existing collector model perfectly: ship recommended auditd rules (`execve`, `connect` syscalls), parse the records like any other log, feed them through the same pipeline. Catches shell-spawn + outbound-connect correlation without kernel modules.
4. **eBPF sensor (tier 3, advanced)** — in-kernel correlation of `execve` + `connect` (Falco-style, CO-RE, kernel ≥ 5.8): lowest latency, sees short-lived shells that polling misses. Separate optional binary so the core stays dependency-free.

**Response actions** (alert-first; destructive actions require `armed_host: true`):
- Notify with full process tree, user, binary hash, remote IP/ASN, and connection duration
- `--contain` options: kill PID, freeze its cgroup, block the destination IP in an **egress** nftables chain (until now we only planned ingress blocking — the egress chain is new)
- Optional hardening mode: default-deny outbound for service users (www-data etc.) with a learned allowlist — turns detection into prevention

**Honest caveats**: tier-1 polling can miss shells shorter than the sweep interval; C2 over 443/encrypted channels evades port heuristics — which is why the *behavioral* signals (socket-stdio, parentage, beaconing) matter more than port numbers. Full coverage is tier-3 territory.

### 2.12 CLI (the MVP product)
```
ezyshield init                # interactive setup wizard
ezyshield watch               # daemon/foreground tail mode
ezyshield analyze --since 1h  # batch analysis
ezyshield ban 1.2.3.4 --ttl 24h --reason "..."
ezyshield unban 1.2.3.4
ezyshield list --active
ezyshield allow 5.6.7.8       # allowlist
ezyshield status              # health, providers, token budget
ezyshield test-notify telegram
ezyshield dry-run --since 1h  # show what would happen
ezyshield module list|install|enable
ezyshield dashboard           # start localhost UI
ezyshield doctor              # diagnose config/permissions
```
- `--json` output on every command (scriptable), shell completions, man pages
- systemd unit shipped (`ezyshield.service`), plus a hardened sandboxed unit (ProtectSystem, CapabilityBoundingSet=CAP_NET_ADMIN only, etc.)

---

## 3. Module / Plugin System (community extensibility)

- **Plugin types**: collector, parser, detector, ai-provider, blocker, notifier, enricher
- **Two tiers**:
  1. *Simple*: external executable speaking JSON over stdin/stdout (any language — easiest for community)
  2. *Native*: compiled plugins / SDK in the main language (faster, for official modules)
- Module manifest (`module.yaml`): name, version, type, permissions requested, config schema
- **Security**: modules are sandboxed (separate process, optional seccomp/no-network unless declared), permission prompts on install, checksum/signature verification, `ezyshield module audit` shows what each module can do
- Community registry: start with a GitHub repo index (`awesome-ezyshield-modules`), later an optional registry service
- Template repos + SDK docs so "create your first module" takes <30 minutes

---

## 4. Security of the Tool Itself (non-negotiables)

- **Anti-lockout**: never block the IP of the active SSH session, configured admin IPs, or default gateways; **panic command `ezyshield disable --all`** that flushes *all* EzyShield blocks — local nftables **and** every configured edge (Cloudflare/Bunny/AWS) — so a bad rule can't keep blocking traffic at the CDN after you've stopped the daemon. `--local-only` flag flushes just the host firewall when edge APIs are slow/unreachable; the command reports per-target success/failure. Watchdog auto-flushes the local set if the daemon crashes mid-rule-write (like `iptables-apply`). Edge cleanup must be idempotent and reconcile on next start.
- Secrets via env vars / systemd credentials / file with 0600 perms — never in the main YAML; `ezyshield doctor` warns on bad perms
- Run as dedicated user; only the small enforcement helper has CAP_NET_ADMIN (privilege separation)
- All edge-API calls over TLS with cert validation; scoped API tokens documented (e.g., Cloudflare token limited to firewall rules)
- Prompt-injection defense for AI: logs are *data*, never instructions — strict JSON-schema outputs, verdict sanity checks (AI can only suggest within policy limits, e.g., can't permanently ban or touch allowlist)
- Signed releases (cosign/minisign), reproducible builds if feasible, SBOM, Dependabot/Renovate, CodeQL in CI
- Rate-limit on actions: max N new bans/minute (a bug or poisoned feed can't ban the internet)
- Audit log is append-only; optional remote syslog shipping

---

## 5. Suggested Tech Stack

- **Language: Go** (recommended) — single static binary, easy cross-compile, great for daemons/CLI, strong libs for nftables, systemd, SQLite. (Rust is the alternative; Python is fastest to prototype but worse for distribution.)
- CLI: cobra + viper; logs: zerolog/slog; DB: sqlite (modernc.org/sqlite, no CGO)
- Dashboard: embedded static frontend (Vite + React or plain HTMX) served from the Go binary
- Config: YAML with JSON-schema validation; migrations for config versions
- Distribution: GitHub Releases, install script, .deb/.rpm, Docker image, later apt/COPR repos

---

## 6. Roadmap

### Phase 0 — Foundations (week 1–2)
- Repo, license (AGPL/Apache decision), CI (lint, test, CodeQL), issue templates, ADRs (architecture decision records)
- Config format + schema; SQLite store; CLI skeleton with `init`, `status`, `doctor`

### Phase 1 — MVP (CLI only)
- Collectors: auth.log/journald + Nginx access log
- Normalizer/minimizer + rule engine (thresholds + top scanner signatures)
- Blocker: nftables/ipset with TTL bans + allowlist + anti-lockout + dry-run default
- AI: Anthropic API provider + Claude Code CLI driver, token budgeting, verdict cache
- Notifier: Telegram + email
- Commands: watch, analyze, ban/unban/list/allow, dry-run
- **MVP success criteria**: stops an SSH brute force and a WordPress scan on a real VPS without ever blocking the admin, under a configurable AI budget, with full audit trail.

### Phase 2 — Edge & providers
- Cloudflare + BunnyCDN + AWS WAF blockers; ASN/country blocking; state reconciliation
- Copilot CLI + Kiro CLI + OpenAI-compatible + Ollama providers with failover chain
- Reputation feeds + GeoIP/ASN enrichment; repeat-offender escalation
- More notifiers (Slack/Discord/webhook/ntfy) + digest mode + Telegram interactive commands

### Phase 3 — Dashboard & modules
- Localhost dashboard (read-only → controlled mutations)
- Plugin system tier 1 (stdin/stdout JSON), module manifest, sandboxing, SDK docs + template repo
- WhatsApp/SMS notifiers; honeypot ports; fail2ban integration mode

### Phase 4 — Community & scale
- **Host sensor v1**: /proc reverse-shell fingerprinting + egress baseline + auditd collector (§2.10 tiers 1–2); eBPF sensor as a later stretch goal
- Module registry/index; opt-in anonymous threat-intel sharing between installs (privacy-reviewed)
- Multi-server: agents reporting to one coordinator; fleet blocklist sync
- Kubernetes/ingress log support; Prometheus metrics endpoint (localhost); Grafana dashboard template
- Web UI i18n (PT-BR + EN at minimum)

### Ideas backlog (later)
- Auto-generated WAF rules from observed attack patterns
- "Explain this attack" report command (AI writes an incident summary)
- CAPTCHA/JS-challenge handoff instead of hard block (via Cloudflare)
- Anomaly detection with lightweight local ML (no cloud)
- Scraper-specific defenses: robots.txt trap URLs, fingerprint heuristics
- Compliance/report exports (PDF monthly security report)

---

## 7. Working with Claude / Kiro / Copilot (development workflow)

- **One source of truth in the repo**: keep `PLAN.md` (this file), `ARCHITECTURE.md`, and ADRs — point every AI tool at them. Add a `CLAUDE.md` / `AGENTS.md` with project conventions so each CLI agent follows the same rules.
- Split work into small GitHub issues with acceptance criteria; one branch + PR per issue; let agents work issue-by-issue, never "build everything".
- Define the plugin and provider **interfaces first** (Go interfaces + JSON schemas) — they are the contracts that keep AI-generated code consistent.
- CI gates everything: `go vet`, golangci-lint, unit tests, integration tests against fixture logs (collect real attack logs as test data!), CodeQL. AI-written code merges only when green.
- Suggested division: use Claude Code for architecture-heavy work (engine, plugin system), Copilot for in-editor completions, Kiro for spec-driven scaffolding — but any can do any task; the contracts and CI keep quality consistent.
- Keep a `fixtures/` directory of anonymized real logs (SSH brute force, WP scans, scrapers) for deterministic tests of parser → rule engine → decision.

---

## 8. Open Decisions — status after initial planning

| # | Decision | Status | Resolution |
|---|---|---|---|
| 1 | Language | ✅ Resolved | **Go** (single static binary, CGO off, modernc.org/sqlite) |
| 2 | License | ✅ Resolved | **AGPL-3.0** core + Apache-2.0 for `pkg/sdk`; CLA from day one via cla-assistant |
| 3 | Name / domain | ✅ Resolved | **EzyShield** (brand) / `ezyshield` (binary) — under EzyBA company umbrella; verify trademark + domain before launch |
| 4 | Default posture | ✅ Resolved | **Fail-open** (daemon dies → rules flushed, alert sent); `armed: false` dry-run by default |
| 5 | fail2ban relationship | ✅ Resolved | **Coexist** — can be a smarter brain feeding fail2ban actions, or replace it entirely; user's choice |
| 6 | Supported distros | ✅ Resolved | Ubuntu 22.04+, Debian 12+, RHEL/Rocky 9+ |
