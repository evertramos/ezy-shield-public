# ARCHITECTURE.md

> Companion to `PLAN.md`. This is the technical contract: components, interfaces, data flow, and repo layout. AI coding agents and human contributors must follow this document. Changes to interfaces require an ADR (see `docs/adr/`).

## 1. Runtime Overview

One static Go binary (`ezyshield`), designed as part of the `ezy` CLI family (EzyBA). Commands are structured as `ezy shield <verb>` when the umbrella `ezy` binary exists; `ezyshield` is a standalone alias that maps directly. Three run modes:

1. `ezyshield watch` — long-running daemon (systemd), tails logs, decides, enforces, notifies.
2. `ezyshield analyze` — one-shot batch analysis (cron-friendly).
3. `ezyshield <command>` — management CLI talking to the daemon via a **unix socket** (`/run/ezyshield/ezyshield.sock`, perms 0660). No TCP control port ever.

Privilege separation: the main daemon runs as user `ezyshield`. A tiny helper process (`ezyshield-enforcer`) holds `CAP_NET_ADMIN` and accepts only a fixed verb set (`add`, `del`, `flush`, `list`) over a local socket. The brain can never execute arbitrary firewall commands.

## 2. Data Flow

```
log sources → Collector → Parser → Event
Event → Enricher (GeoIP/ASN/reputation) → EnrichedEvent
EnrichedEvent → Aggregator (per-IP windows) → Aggregate
Aggregate → RuleEngine → RuleVerdict (always)
Aggregate (ambiguous only) → AIAnalyzer → AIVerdict (optional)
RuleVerdict + AIVerdict + history → DecisionEngine → Action
Action → Enforcer(s) + Notifier(s) + Store (audit)
```

Everything between Parser and DecisionEngine is pure (no side effects) → easy to unit test with fixture logs.

## 3. Core Domain Types (contracts)

```go
type Event struct {
    Time      time.Time
    SourceIP  netip.Addr
    Kind      string            // "ssh_fail", "http_request", "port_probe", ...
    Fields    map[string]string // method, path, status, ua, port...
    Origin    string            // collector id
}

type Aggregate struct {
    IP        netip.Addr
    Window    time.Duration
    Count     int
    Kinds     map[string]int
    Sample    []Event           // capped, redacted
    Enrich    Enrichment        // asn, country, reputation flags
}

type Verdict struct {
    IP         netip.Addr
    Score      int               // 0-100
    Category   string            // "bruteforce", "scraper", "scanner", "benign"...
    Confidence float64
    Reason     string
    Source     string            // "rules", "ai:anthropic", "ai:ollama"...
    SuggestTTL time.Duration     // suggestion only; policy decides
}

type Action struct {
    IP       netip.Addr
    Op       string              // "ban", "unban", "ratelimit", "notify_only"
    TTL      time.Duration
    Strike   int                 // 1..5
    Reason   string
    Verdicts []Verdict
}
```

## 4. Plugin Interfaces

All pluggable layers implement small Go interfaces; community modules implement the same contracts over JSON/stdio (tier-1 plugins).

```go
type Collector interface {            // tails or reads a source
    Run(ctx context.Context, out chan<- RawLine) error
}

type Parser interface {               // raw line -> zero or more Events
    Parse(line RawLine) ([]Event, error)
    Matches(source string) bool
}

type AIProvider interface {
    Name() string
    Analyze(ctx context.Context, batch []Aggregate, budget TokenBudget) ([]Verdict, Usage, error)
}

type Enforcer interface {             // local fw or edge API
    Name() string
    Ban(ctx context.Context, t Target) error    // Target = IP | CIDR | ASN | Country
    Unban(ctx context.Context, t Target) error
    Sync(ctx context.Context, want []Target) error // reconcile
}

type Notifier interface {
    Name() string
    Send(ctx context.Context, msg Notification) error
}
```

Tier-1 (community) plugin protocol: executable declared in `module.yaml`; receives one JSON object on stdin, returns one JSON object on stdout, exit code ≠0 = failure. Schemas live in `docs/schemas/`. The daemon runs plugins in a separate process group with timeouts; network access only if declared in the manifest.

## 5. Decision Engine & Strike Policy

Default escalation (all configurable in `policy.yaml`):

| Strike | Ban TTL |
|--------|---------|
| 1 | 5 minutes |
| 2 | 1 hour |
| 3 | 24 hours |
| 4 | 7 days |
| 5 | permanent |

- A "strike" is recorded when final score ≥ `ban_threshold` (default 70). Score 40–69 → notify/observe only.
- Strike history is kept **forever** in SQLite (table `offenders`), including IPs with a single strike and IPs only observed (score < threshold) — full visibility, as requested.
- Allowlist beats everything. AI can never exceed policy: max TTL it can suggest is capped, it cannot touch allowlist, cannot trigger ASN/country bans without rule-engine corroboration or human approval.
- Anti-lockout: current SSH peer IPs + configured admin CIDRs are auto-allowlisted at startup and on every rule write.

## 6. Storage

SQLite (modernc.org/sqlite, pure Go). Tables: `events_agg`, `offenders`, `strikes`, `bans_active`, `verdicts`, `ai_usage`, `audit_log`, `schema_migrations`. Append-only `audit_log`. `ezyshield export` → JSON/CSV.

## 7. Configuration

- `/etc/ezyshield/config.yaml` — main config (no secrets)
- `/etc/ezyshield/policy.yaml` — thresholds, strike table, allowlists
- Secrets: env vars or systemd `LoadCredential=`; never in YAML; `ezyshield doctor` enforces file perms
- Every config struct has a JSON-schema in `docs/schemas/config/`; CI validates examples

## 8. Repository Layout

```
ezyshield/
├── cmd/
│   ├── ezyshield/            # main CLI + daemon entrypoint
│   └── ezyshield-enforcer/   # privileged helper (CAP_NET_ADMIN)
├── internal/                # not importable by others
│   ├── collector/           # journald, file tail, nginx, authlog
│   ├── parser/
│   ├── enrich/              # geoip, asn, reputation feeds
│   ├── aggregate/
│   ├── rules/               # fallback engine + signatures
│   ├── ai/                  # provider interface + anthropic/, claudecli/, copilotcli/, kirocli/, openaicompat/, ollama/
│   ├── decision/            # scoring, strikes, policy
│   ├── enforce/             # nftables/, ipset/, cloudflare/, bunny/, awswaf/
│   ├── notify/              # telegram/, email/, webhook/...
│   ├── store/               # sqlite, migrations
│   ├── plugin/              # tier-1 stdio plugin host, sandbox
│   ├── daemon/              # wiring, unix socket API
│   └── dashboard/           # localhost HTTP server (embedded static)
├── pkg/sdk/                 # public SDK for native modules (stable API)
├── web/                     # dashboard frontend source (built → embedded)
├── configs/                 # example config.yaml, policy.yaml, systemd units
├── fixtures/                # anonymized real attack logs for tests
├── docs/
│   ├── adr/                 # architecture decision records (ADR-0001-...)
│   ├── schemas/             # JSON schemas (plugins, config, AI verdicts)
│   └── modules/             # "write your first module" guide
├── scripts/                 # install.sh, release tooling
├── .github/workflows/       # ci.yaml (lint+test), codeql.yaml, release.yaml
├── PLAN.md
├── ARCHITECTURE.md
├── AGENTS.md                # conventions for AI coding agents
├── FUTURE.md
├── SECURITY.md              # vuln reporting policy
├── CONTRIBUTING.md
└── LICENSE
```

## 9. Testing Strategy

- Unit tests for every parser/rule with `fixtures/` (golden files)
- Integration: docker-compose spins nginx + attack simulator → assert bans in a netns (no real firewall harm)
- `ezyshield doctor --self-test` runs the pipeline against built-in fixtures on the user's machine
- AI providers tested against recorded (cassette) responses; never call paid APIs in CI

## 10. Egress nftables chain (Phase 4)
Separate `inet ezyshield_egress` table added by the Host Sensor (§2.11 in PLAN). Only activated when `armed_host: true`. Enforcer helper gets two new verbs: `egress_add`, `egress_del`. Contains and isolation actions (kill PID, cgroup freeze) added to enforcer with same privilege-separation model.

## 11. Non-Goals (v1)

- No inbound network control API (unix socket only)
- No Windows support
- No packet capture / DPI — logs and netstat snapshots only
- Dashboard never binds non-localhost without `--insecure-bind`
