[![CI](https://github.com/evert-ramos/ezy-shield/actions/workflows/ci.yml/badge.svg)](https://github.com/evert-ramos/ezy-shield/actions)
[![Go 1.24+](https://img.shields.io/badge/go-1.24+-00ADD8.svg)](https://go.dev)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL%203.0-blue.svg)](LICENSE)

# EzyShield

EzyShield is a Linux intrusion-blocking daemon that watches your server logs, detects attacking IPs, and bans them with escalating penalties — locally via nftables and at the edge via Cloudflare and other CDN providers. Ambiguous traffic is scored by a deterministic rule engine first; AI analysis is used only when confidence is low, keeping costs bounded and operation fully offline-capable. Everything ships as a single static Go binary with no runtime dependencies.

---

## How it works

```
logs (SSH, Nginx, ...)
        │
        ▼
   [ Collector ]  ──  tail file / journald / Docker
        │
        ▼
    [ Parser ]   ──  structured event (IP, method, status, ...)
        │
        ▼
   [ Enricher ]  ──  GeoIP / ASN / reputation
        │
        ▼
  [ Rule Engine ] ──  offline scoring (always runs)
        │
        ├──(ambiguous)──▶  [ AI Analyzer ]  ──  Anthropic / OpenAI / Ollama
        │
        ▼
 [ Decision Engine ] ──  strikes + TTL escalation + policy
        │
        ├──▶  [ Enforcer ]  ──  nftables  /  Cloudflare  /  ...
        └──▶  [ Notifier ]  ──  Telegram  /  Slack  /  webhook  /  ...
```

Strike escalation (all thresholds configurable):

| Strike | Ban duration |
|--------|-------------|
| 1 | 5 minutes |
| 2 | 1 hour |
| 3 | 24 hours |
| 4 | 7 days |
| 5 | permanent |

---

## Features

- **Escalating bans** — short first ban, permanent after repeated offences
- **Edge enforcement** — push bans to Cloudflare (ASN, country, or IP rules)
- **Local enforcement** — nftables / iptables / ufw / firewalld
- **SSH + Nginx parsers** out of the box; plugin system for custom log formats
- **AI-assisted decisions** — Claude, OpenAI, or local Ollama; AI is optional, rule engine always available
- **Anti-lockout** — your SSH session and admin CIDRs are auto-allowlisted before any rule is written
- **Dry-run by default** — no firewall changes until you opt in
- **Hard rate limit** on bans per minute (default 30) to prevent runaway enforcement
- **Structured audit log** in SQLite; export to JSON/CSV
- **Single static binary** — no Python, no Java, no external daemons

---

## Installation

```sh
curl -sSfL https://get.ezyshield.com | sh
sudo ezyshield init
```

`init` runs an interactive setup wizard: detects your log sources, writes `/etc/ezyshield/config.yaml`, creates the `ezyshield` system user, and installs the systemd unit.

To verify the install before touching anything:

```sh
sudo ezyshield doctor
```

---

## Basic usage

```sh
# Start the daemon (or: systemctl enable --now ezyshield)
sudo ezyshield watch

# Query the running daemon
ezyshield status

# Manual ban / unban
sudo ezyshield ban 203.0.113.42
sudo ezyshield unban 203.0.113.42

# Permanently allow an IP or CIDR
sudo ezyshield allow 198.51.100.0/24

# Show active bans, allowlist, and recent events
ezyshield list
ezyshield list --bans
ezyshield list --allow

# Preview what would be blocked without enforcing
sudo ezyshield watch --dry-run
```

---

## Configuration

| File | Purpose |
|------|---------|
| `/etc/ezyshield/config.yaml` | Log sources, enforcement backends, AI providers, notifications |
| `/etc/ezyshield/policy.yaml` | Score thresholds, strike table, allowlists, rate limits |

Secrets (API tokens, webhook URLs) are never stored in YAML. Reference them as `env:VARNAME` or via systemd `LoadCredential=`.

Minimal `config.yaml`:

```yaml
data_dir: /var/lib/ezyshield

log:
  level: info

collectors:
  - type: file
    path: /var/log/auth.log
    parser: ssh
  - type: file
    path: /var/log/nginx/access.log
    parser: nginx

enforce:
  nftables:
    enabled: true
    table: ezyshield
    set: blocklist

notify:
  telegram:
    token: env:TELEGRAM_BOT_TOKEN
    chat_id: env:TELEGRAM_CHAT_ID
```

For edge enforcement, add under `enforce:`:

```yaml
  cloudflare:
    enabled: true
    api_token: env:CF_API_TOKEN
    zone_id: env:CF_ZONE_ID
    list_name: ezyshield-blocklist
```

---

## Troubleshooting

**Daemon won't start — "permission denied on socket"**
`sudo chown ezyshield:ezyshield /run/ezyshield && sudo chmod 0750 /run/ezyshield`

**My own IP got banned**
`sudo ezyshield unban <your-ip> && sudo ezyshield allow <your-ip>` — then add the CIDR to `policy.yaml` under `allowlist.cidrs`.

**"nft: command not found"**
Install nftables: `apt install nftables` or `dnf install nftables`, then `systemctl enable --now nftables`.

**AI verdicts not appearing in logs**
Check `ezyshield status --ai`; ensure the provider token env var is exported in the systemd unit (`Environment=` or `EnvironmentFile=`).

**Cloudflare bans not propagating**
Run `ezyshield doctor --enforce` to test the API token scope — it needs `Zone.Firewall Services: Edit` and `Zone.Zone: Read`.

---

## License

EzyShield core is released under **AGPL-3.0**. The module SDK (`pkg/sdk`) is released under **Apache-2.0** so you can build and ship modules — open or proprietary — without AGPL obligations.

See [LICENSE](LICENSE) and [LICENSE-SDK](LICENSE-SDK) for the full texts.

See [CHANGELOG.md](CHANGELOG.md) for release history.
