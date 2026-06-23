# EzyShield

> Part of the **`ezy`** tool family by EzyBA. The binary is `ezyshield`, and it's
> designed so that when the umbrella `ezy` CLI exists, this becomes `ezy shield …`
> (e.g. `ezy shield init`) with `ezyshield` kept as a standalone alias.

**AI-assisted intrusion blocking for Linux servers.** EzyShield watches your logs, detects attackers and scrapers, and bans them with escalating strikes — locally via nftables and at the edge via Cloudflare, Bunny, or AWS. It uses AI (Claude, Copilot, Kiro, or any LLM — even a local one) to judge ambiguous traffic, with a fast rule engine that works fully offline.

Think *fail2ban, a decade later*: smarter detections, edge blocking, ASN bans, modern notifications, and a plugin system — in one static binary.

## Why EzyShield?

| | fail2ban | EzyShield |
|---|---|---|
| Detection | regex filters | rules **+ AI analysis** + reputation feeds |
| Blocking | local firewall | local **+ Cloudflare / Bunny / AWS edge** |
| Scope | IP | IP, CIDR, **ASN, country** |
| Escalation | per-jail bantime | strike system: 5min → 1h → 24h → 7d → permanent |
| Notifications | email/scripts | Telegram, email, Slack, Discord, webhooks, SMS/WhatsApp |
| Extensibility | filters/actions | sandboxed modules in **any language** |
| UI | none | optional **localhost-only** dashboard |

EzyShield can also run *alongside* fail2ban, or act as a smarter brain for it.

## How it works

```
logs → normalize & minimize → rule engine ─┬→ decision (strikes, policy) → ban + notify
                                           └→ AI analysis (only ambiguous cases, token-budgeted)
```

- **Safe by default**: starts in dry-run mode; never blocks your own SSH session or allowlisted IPs; hard limit on bans per minute; full audit log.
- **AI is optional**: with no API key configured, the rule engine still catches brute force, scanners, and scrapers.
- **Token-frugal**: logs are deduplicated and summarized before any AI call ("IP x.x.x.x → 412 hits on /wp-login.php in 60s"), verdicts are cached, and you set a daily token budget.

## Quick start

> ⚠️ Pre-alpha. Not ready for production yet — follow the repo to watch it grow.

```bash
# planned UX
curl -sfL https://get.example.com | sh   # or: download from GitHub Releases
ezyshield init        # interactive setup wizard
ezyshield dry-run --since 1h   # see what it WOULD block
ezyshield watch       # run it (systemd unit included)
```

## Status / Roadmap

- [ ] Phase 0 — foundations: CLI skeleton, config, storage, CI
- [ ] Phase 1 — MVP: SSH + Nginx detection, rule engine, nftables bans, Claude analysis, Telegram alerts
- [ ] Phase 2 — edge blocking (Cloudflare/Bunny/AWS), more AI providers, reputation feeds
- [ ] Phase 3 — localhost dashboard, community module system
- [ ] Phase 4 — fleet mode, shared threat intel, host sensor (reverse-shell & egress detection)

Details: [PLAN.md](.ezy/plans/PLAN.md) · Technical design: [ARCHITECTURE.md](.ezy/ARCHITECTURE.md)

## Documentation

- [PLAN.md](.ezy/plans/PLAN.md) — vision, features, roadmap
- [ARCHITECTURE.md](.ezy/ARCHITECTURE.md) — components, interfaces, repo layout
- [AGENTS.md](.ezy/agents/AGENTS.md) — rules for contributors and AI coding agents
- [FUTURE.md](FUTURE.md) — sustainability plan
- [SECURITY.md](SECURITY.md) — how to report vulnerabilities

## Contributing

Issues labeled `good-first-issue` are a great entry point. All contributions must pass CI (lint, tests, CodeQL) and follow [AGENTS.md](.ezy/agents/AGENTS.md). A signed CLA is required so the project can remain sustainably licensed — see CONTRIBUTING.md.

Want to integrate your CDN, panel, or notification service? The module system (Phase 3) lets you write a plugin in any language — open an issue to discuss it early.

## License

[AGPL-3.0](LICENSE) for the core. The module SDK (`pkg/sdk`) will be released under Apache-2.0 so anyone — including companies — can build and ship modules, open or proprietary.
