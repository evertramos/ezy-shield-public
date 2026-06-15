# FUTURE.md — Sustainability & Monetization (12–18 month horizon)

Goal: keep the core 100% open source (fail2ban-like trust) while building income streams that don't betray the community. Order below ≈ chronological.

## Phase A (months 0–4): Build trust, not revenue
Revenue now would be premature — distribution and reputation first.
- Ship MVP, publish honest benchmarks vs fail2ban (speed, detections, false positives)
- GitHub Sponsors + Open Collective from day one (low effort, signals seriousness)
- Write content: "anatomy of an SSH brute force", "what scrapers look like in your logs" — each post doubles as marketing and test fixtures
- Target: 1k GitHub stars, 100 real installs, 5 community modules

## Phase B (months 4–9): First income (services, not products)
- **Paid support tiers** for companies: SLA-based help, config review, priority fixes (classic open-source services; zero product work)
- **Sponsored modules**: a CDN/hosting company pays for an official, maintained integration with their API (e.g., an edge blocker for their platform)
- **Donations w/ perks**: sponsor logos in README, monthly community call

## Phase C (months 9–18): Open-core / hosted offerings
Pick 1–2, not all:
1. **EzyShield Hub (SaaS)** — the strongest candidate. Core stays local and free; paid cloud adds:
   - Fleet view: many servers, one dashboard (the local dashboard stays localhost-only — the cloud is opt-in push)
   - Shared/managed blocklists across an org
   - Curated threat-intel feed built from opt-in anonymous community telemetry (free tier gives back a basic feed to contributors — flywheel)
   - Hosted notifications (WhatsApp/SMS without users buying Twilio accounts) and AI analysis with pooled tokens (no API keys needed) — pay per use
   - Pricing sketch: free (1 server) / $9–15 per server/mo (teams) / enterprise (SSO, audit export, SLA)
2. **Enterprise edition (open-core)** — paid add-ons that individuals don't need: SSO/LDAP, compliance reports (PDF/ISO-style), long-term Postgres retention, multi-tenant RBAC
3. **Marketplace cut** — if the module ecosystem grows: optional paid modules, project takes 10–20% (long-shot; needs big ecosystem)

## What NOT to do (community trust killers)
- Never move existing free features behind a paywall
- Never sell user data; telemetry stays opt-in, anonymous, documented
- Never cripple the local tool to push the cloud (localhost dashboard remains fully functional forever)
- The line: **single admin + their servers = forever free; organizations + convenience = paid.**

## License strategy that enables this
- AGPL-3.0 for the core + **CLA (or DCO + CLA) from day one** ⇒ we keep the right to dual-license or build proprietary cloud components later; competitors cannot take EzyShield closed-source SaaS without contributing back
- `pkg/sdk` (module SDK) under Apache-2.0/MIT so community and **commercial** modules can exist freely — vendors can ship proprietary modules, which grows the ecosystem
- Trademark the name early; the brand is what actually protects a hosted offering

## Metrics to watch
- Installs (opt-in ping or download counts), weekly active daemons
- Modules published by third parties (ecosystem health = future marketplace)
- Support inquiries from companies (signal that Phase B is ready)
- Cost per AI verdict (drives pooled-token pricing later)

## Honest risks
- Cloudflare/CDNs could ship a similar built-in feature → our moat is being vendor-neutral + local-first
- AI API pricing changes → rule engine fallback keeps the product useful regardless
- Solo-maintainer burnout → Phase B services revenue should fund the first part-time contributor
