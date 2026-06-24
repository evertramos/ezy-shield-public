# Community Threat Intelligence — Draft

> **Status:** Draft  
> **Autor:** EzyBA  
> **Data:** 2026-06-18  
> **Épica:** Phase 3–5 (será decomposta em issues)

---

## Visão Geral

Transformar cada instância do EzyShield em um sensor de ameaças que, opcionalmente, contribui para uma inteligência coletiva — criando um ciclo onde quanto mais instâncias participam, mais rápido e preciso o sistema se torna para todos.

**Princípios fundamentais:**
- 🔒 Privacidade first — nenhum dado do usuário/sites sai sem autorização explícita
- ⚡ Funciona 100% offline sem community features ativadas
- 🔄 O hub nunca conecta nas instâncias — fluxo sempre client-initiated
- 📦 Regras são YAML declarativo — qualquer pessoa pode criar sem programar

---

## Arquitetura: Threat Intelligence Colaborativa

```
Instância A (oci1)        Instância B (cliente)      Instância C (cliente)
     │                         │                          │
     ├─ AI verdict ──┐        ├─ AI verdict ──┐         ├─ AI verdict ──┐
     ├─ rules ban ───┤        ├─ rules ban ───┤         ├─ rules ban ───┤
     └─ manual ban ──┘        └─ manual ban ──┘         └─ manual ban ──┘
                      │                        │                        │
                      ▼                        ▼                        ▼
          ┌──── PUSH (opt-in) ──────── PUSH (opt-in) ──────── PUSH (opt-in) ────┐
          │                                                                      │
          ▼                                                                      ▼
┌───────────────────────────────────────────────────────────────────────────────────┐
│                         EzyShield Threat Hub (API)                                 │
│                                                                                   │
│  Recebe:                                                                          │
│  • Verdicts anônimos (IP atacante + score + ASN + país + category)                │
│  • Stats de regras ("regra X: 45 bans, 0 FP em 7 dias")                          │
│  • Sugestões de regras novas (YAML + descrição + eficácia)                        │
│                                                                                   │
│  Processa:                                                                        │
│  • Agrega por IP, ASN, país, padrão de comportamento                             │
│  • Calcula reputation score por consenso (múltiplas instâncias = alta confiança)  │
│  • Detecta padrões recorrentes → gera regras candidatas                           │
│  • Lifecycle de regras: draft → testing → stable → deprecated                     │
│                                                                                   │
│  Publica:                                                                         │
│  • Blocklist (IPs com reputation > threshold)                                     │
│  • Reputation feed (scores por IP/ASN/CIDR)                                      │
│  • Community rules (regras validadas pela comunidade)                             │
│  • Rankings públicos (top IPs, ASNs, tendências)                                  │
└─────────────────┬───────────────────────────────────┬─────────────────────────────┘
                  │                                   │
                  ▼                                   ▼
         PULL (opt-in)                        Site público
              │                            hub.ezyshield.io
              ▼                                   │
┌─────────────────────────┐              ┌────────┴────────┐
│  Instâncias consomem:   │              │  • Rankings     │
│  • Blocklist atualizada │              │  • Blocklist    │
│  • Regras community     │              │  • API docs     │
│  • Reputation feed      │              │  • Regras       │
└─────────────────────────┘              └─────────────────┘
```

---

## Camadas do Sistema

### Camada 1: Arquivo Local de Aprendizado

Cada instância mantém um histórico completo de decisões no SQLite local. Isso já existe parcialmente — basta consolidar numa view exportável.

**Tabela `verdicts_log`:**

```sql
CREATE TABLE verdicts_log (
    id          INTEGER PRIMARY KEY,
    ts          TEXT NOT NULL,           -- ISO8601
    ip          TEXT NOT NULL,           -- IP do atacante
    score       INTEGER NOT NULL,        -- 0-100
    category    TEXT NOT NULL,           -- bruteforce|scanner|scraper|dos|legitimate
    source      TEXT NOT NULL,           -- rules|ai|manual
    rule_name   TEXT,                    -- qual regra disparou (se rules)
    ai_conf     REAL,                    -- confidence da AI (se ai)
    asn         INTEGER,
    country     TEXT,
    pattern_hash TEXT,                   -- hash do comportamento (para dedup)
    ttl_applied INTEGER,                -- TTL em segundos que foi aplicado
    false_positive INTEGER DEFAULT 0    -- marcado manualmente pelo admin
);
```

**Uso local:**
- `ezyshield stats` — mostra resumo do aprendizado local
- `ezyshield export --since 7d` — exporta para JSON/CSV
- Base para treinamento de regras locais
- Histórico de eficácia das regras (quantos bans, quantos FP)

---

### Camada 2: Compartilhamento Opt-in

O usuário decide exatamente o que compartilhar. **Sem configurar community, nada sai.**

**Config:**

```yaml
# /etc/ezyshield/config.yaml
community:
  enabled: true
  instance_id: auto            # UUID gerado no 'ezyshield init' (anônimo)
  hub_url: https://hub.ezyshield.io/api/v1

  # O que ENVIAR (push) — cada um independente
  share:
    verdicts: true             # IP atacante + score + ASN + país + category
    rule_stats: true           # "regra X gerou N bans, M FPs em 7d"
    suggest_rules: true        # permite 'ezyshield rule submit'

  # O que RECEBER (pull) — cada um independente
  consume:
    blocklist: true            # baixa IPs com alta reputation
    community_rules: true      # baixa regras estáveis
    reputation_feed: false     # feed real-time (requer pro tier)

  # Privacidade
  privacy:
    exclude_cidrs: []          # CIDRs que NUNCA são reportados (ex: rede interna)
    exclude_asns: []           # ASNs a não reportar (ex: seu próprio)
```

**Níveis de participação:**

| Nível | Configuração | O que faz |
|-------|-------------|-----------|
| 0 — Offline | `community.enabled: false` | Nada. Funciona como hoje. |
| 1 — Consumidor | `consume.blocklist: true` | Só recebe blocklist/regras |
| 2 — Contribuidor | `share.verdicts: true` | Envia dados anônimos + recebe |
| 3 — Autor | `share.suggest_rules: true` | Sugere regras para comunidade |

---

### Camada 3: Hub Central — Agregação e Consenso

Serviço separado (não roda nos servidores dos clientes).

**Stack sugerida:** Go API + PostgreSQL + Redis (cache) + S3 (exports)

**API endpoints:**

```
POST /v1/verdicts              — recebe batch de verdicts anônimos
POST /v1/rules/suggest         — recebe sugestão de regra
POST /v1/rule-stats            — recebe estatísticas de eficácia

GET  /v1/blocklist             — retorna IPs com reputation > threshold
GET  /v1/blocklist/asn         — retorna ASNs problemáticos
GET  /v1/reputation/:ip        — score de um IP específico
GET  /v1/rules/community       — regras estáveis para download
GET  /v1/rules/testing         — regras em teste (dry-run)
GET  /v1/stats                 — estatísticas públicas do hub
```

**Algoritmo de reputation:**

```
score(IP) = weighted_average(
    verdicts de múltiplas instâncias,
    peso por:
      - instância com AI > sem AI (confiança maior)
      - mais recente > mais antigo (decay temporal)
      - consenso alto > instância isolada
) * confidence(num_reporters)

Confiança:
  1 instância reportou  → confidence 0.3 (pode ser FP)
  3 instâncias          → confidence 0.7
  5+ instâncias         → confidence 0.95
  10+ instâncias        → confidence 0.99
```

**Decay temporal:**
- Última atividade < 24h → peso 1.0
- 1–7 dias → peso 0.7
- 7–30 dias → peso 0.3
- > 30 dias sem reports → removido da blocklist ativa

---

### Camada 4: Blocklist Consumível

**Formatos de distribuição:**

```bash
# CLI
ezyshield blocklist update                    # baixa e aplica
ezyshield blocklist show --top 20             # mostra top IPs

# Formatos de download (site/API)
GET /v1/blocklist?format=json                 # JSON
GET /v1/blocklist?format=csv                  # CSV
GET /v1/blocklist?format=nftables             # script nft pronto
GET /v1/blocklist?format=iptables             # iptables-restore
GET /v1/blocklist?format=cloudflare           # Cloudflare API bulk
GET /v1/blocklist?min_score=90&min_reporters=3  # filtros
```

**Aplicação local:**

```yaml
# Quando consume.blocklist: true
blocklist:
  auto_apply: true              # aplica automaticamente
  min_reputation: 80            # só IPs com score >= 80
  min_reporters: 3              # validados por 3+ instâncias
  ttl: 24h                      # TTL dos bans de blocklist (renova no próximo pull)
  update_interval: 6h           # frequência de atualização
  max_entries: 5000             # limite de IPs na blocklist local
```

Para um **novo usuário**, no primeiro `ezyshield init`:

```
? Ativar blocklist comunitária? (recomendado para proteção imediata) [Y/n]
  → Baixando 2.847 IPs maliciosos validados pela comunidade...
  → Aplicados em modo dry-run por 24h (verificar com 'ezyshield list')
  → Após 24h sem falso positivo, serão aplicados automaticamente
```

---

### Camada 5: Regras Comunitárias

#### O usuário cria regras locais (fácil, sem código)

```bash
# Criar regra em /etc/ezyshield/rules.d/
cat > /etc/ezyshield/rules.d/xmlrpc-abuse.yaml << 'EOF'
rules:
  - name: xmlrpc_abuse
    description: "Excessive POST to xmlrpc.php (common brute-force vector)"
    kind: http_request
    conditions:
      - field: path
        match: equals
        values: ["/xmlrpc.php"]
      - field: method
        match: equals
        values: ["POST"]
    window: 2m
    threshold: 10
    score: 75
    tags: [wordpress, bruteforce]
EOF

# Testar localmente
ezyshield rule test xmlrpc_abuse --since 24h
# → "Teria disparado 12 vezes, 4 IPs únicos, 0 conflitos com allowlist"

# Após validar, submeter para comunidade
ezyshield rule submit xmlrpc_abuse \
  --description "Bloqueia brute force via xmlrpc.php" \
  --tested-days 7 \
  --bans 45 \
  --false-positives 0
```

#### Lifecycle de regras no hub

```
┌──────────┐     ┌──────────┐     ┌──────────┐     ┌──────────────┐
│ SUGERIDA │ ──▶ │  REVIEW  │ ──▶ │ TESTING  │ ──▶ │    STABLE    │
│          │     │          │     │(dry-run) │     │(ativa)       │
└──────────┘     └──────────┘     └──────────┘     └──────────────┘
                       │                │                   │
                       ▼                ▼                   ▼
                  Rejeitada        FPs > 1%           Deprecated
                                  → volta draft      (nova versão
                                                      substitui)
```

**Promoção de testing → stable:**
- Ativa em dry-run por pelo menos 7 dias
- 10+ instâncias testaram
- Taxa de falso positivo < 1%
- Nenhum conflito com allowlists comuns (CDNs, crawlers legítimos)

#### Dois caminhos para regras entrarem no sistema

**Caminho A: Curadoria manual (Phase 3-4)**

```
Usuário submete regra via CLI
         │
         ▼
Hub valida syntax + não-conflito
         │
         ▼
Bot abre PR no repo ezyshield (pasta community-rules/)
    com: YAML + stats + autor + badge "community-suggested"
         │
         ▼
Maintainer faz review + merge
         │
         ▼
Próximo release inclui a regra como "stable"
Instâncias com community_rules: true baixam automaticamente
```

**Caminho B: Auto-promoção por consenso (Phase 5+)**

```
Hub detecta padrão recorrente nos verdicts:
  "73% das instâncias que veem POST /xmlrpc.php >10x/2min banem com score 75+"
         │
         ▼
Gera regra candidata automaticamente (YAML)
         │
         ▼
Publica como "testing" — instâncias opt-in baixam em dry-run
         │
         ▼
7 dias, 10+ instâncias, <1% FP
         │
         ▼
Auto-promove a "stable" (publicada para todos)
Notifica maintainers (pode vetar)
```

**Importante:** mesmo no Caminho B, o hub **nunca** acessa instâncias. As instâncias:
- **PUSH** stats de dry-run ("regra X: 12 detecções, 0 FP em 3 dias")
- **PULL** regras novas quando querem

---

## Dados que Trafegam — Privacidade

### O que SAI da instância (com opt-in):

| Dado | Exemplo | Risco |
|------|---------|-------|
| IP do atacante | `78.142.18.172` | Nenhum (IP público de terceiro) |
| Score + category | `80, scanner` | Nenhum |
| ASN + país | `AS12345, DE` | Nenhum |
| Pattern hash | `sha256(kinds+window+count_range)` | Nenhum (não reversível) |
| Nome da regra | `http_wp_probe` | Nenhum |
| Stats agregadas | `"regra X: 45 bans, 0 FP, 7d"` | Nenhum |
| Instance UUID | `a1b2c3...` | Anônimo, sem vínculo a IP/domínio |

### O que NUNCA sai:

| Dado | Motivo |
|------|--------|
| IP do servidor do cliente | Privacidade |
| Hostnames/domínios dos sites | Privacidade |
| Conteúdo de logs (raw) | Segurança + privacidade |
| URLs acessadas | Privacidade |
| User-agents | Pode conter info sensível |
| API keys / tokens | Segurança |
| IPs da rede interna | Segurança |
| Dados dos admin_cidrs | Segurança |

---

## Modelo de Negócio

### Free Tier (open source, sem cadastro)

- ✅ Blocklist pública (atualizada 1x/dia, top 5000 IPs)
- ✅ Community rules "stable" (todas)
- ✅ Contribuir verdicts e rule stats
- ✅ Sugerir regras
- ✅ Site público com rankings

### Pro Tier (assinatura mensal, sustentabilidade)

- ✅ Tudo do free +
- ⭐ Blocklist real-time (atualizada a cada 5 min)
- ⭐ Reputation feed completo (API com rate limit alto)
- ⭐ Regras "testing" antecipadas (proteção early)
- ⭐ Filtros avançados (por indústria, região, tipo de ataque)
- ⭐ Blocklist por ASN/CIDR (não só IPs individuais)
- ⭐ Dashboard de analytics do seu servidor vs comunidade
- ⭐ Alertas de tendência ("novo botnet ativo na sua região")
- ⭐ Suporte prioritário

**Precificação sugerida:**
- Solo (1 servidor): $5–10/mês
- Team (até 10 servidores): $25–50/mês
- Fleet (ilimitado): $100–200/mês

---

## Componentes Técnicos

### No ezyshield (Go, binário existente)

| Componente | Descrição | Phase |
|---|---|---|
| `internal/community/client.go` | HTTP client para hub API | 3 |
| `internal/community/push.go` | Serializa e envia verdicts/stats | 3 |
| `internal/community/pull.go` | Baixa blocklist e regras | 3 |
| `internal/community/privacy.go` | Filtra dados antes de enviar | 3 |
| `internal/rules/loader.go` | Carrega `rules.d/*.yaml` + community rules | 3 |
| `cmd/ezyshield/rule.go` | CLI `ezyshield rule {test,submit,list}` | 3 |
| `cmd/ezyshield/blocklist.go` | CLI `ezyshield blocklist {update,show}` | 3 |

### No hub (serviço separado — novo repositório)

| Componente | Descrição | Phase |
|---|---|---|
| API REST | Recebe/serve dados | 4 |
| Aggregation worker | Calcula reputation scores | 4 |
| Rule analyzer | Detecta padrões → gera candidatas | 5 |
| GitHub bot | Abre PRs de regras sugeridas | 4 |
| Site/dashboard | Rankings, blocklist browser | 4 |
| Export pipeline | Gera blocklists em múltiplos formatos | 4 |

---

## Roadmap de Implementação

### Phase 3 — Fundação local (ezyshield apenas)

- [ ] `rules.d/*.yaml` loader — regras custom do usuário
- [ ] `verdicts_log` table + `ezyshield stats`
- [ ] `ezyshield rule test` — dry-run de regra contra histórico
- [ ] `ezyshield export` — exporta verdicts para JSON/CSV
- [ ] Config `community:` section (parsed mas não funcional ainda)

### Phase 4 — Hub MVP + integração

- [ ] Hub API: POST/GET verdicts, blocklist, rules
- [ ] `community/client.go` — push/pull no ezyshield
- [ ] `ezyshield blocklist update` + auto-apply
- [ ] `ezyshield rule submit`
- [ ] GitHub bot para PRs de regras sugeridas
- [ ] Site público básico (rankings, blocklist download)
- [ ] Reputation scoring v1 (weighted average + decay)

### Phase 5 — Inteligência coletiva

- [ ] Auto-geração de regras a partir de padrões nos verdicts
- [ ] Lifecycle completo (testing → stable → deprecated)
- [ ] Detecção de novos botnets/campanhas por correlação temporal
- [ ] ASN/CIDR blocking sugerido ("80% dos ataques de AS12345")
- [ ] Pro tier com feed real-time
- [ ] "Herd immunity" — tempo médio para bloquear novo attacker

---

## Segurança do Hub

- Rate limit por instance_id (previne spam)
- Validação: IP reportado deve ser público (não RFC1918)
- Sybil resistance: instâncias que reportam IPs legítimos (CDNs, crawlers) perdem reputation
- Não aceitar verdicts para IPs em allowlists conhecidas (Google, Cloudflare, etc.)
- Regras sugeridas passam por sanitização (não podem conter code injection)
- API key por instância (gerada no init, rotacionável)
- HTTPS obrigatório, certificate pinning no client

---

## Métricas de Sucesso

| Métrica | Meta Phase 4 | Meta Phase 5 |
|---------|-------------|-------------|
| Instâncias ativas | 50+ | 500+ |
| Verdicts/dia recebidos | 10k | 500k |
| IPs na blocklist | 5k | 50k |
| Community rules stable | 20 | 200 |
| Tempo médio: novo attacker → bloqueado em todas instâncias | 6h | 30min |
| Taxa de falso positivo da blocklist | < 0.5% | < 0.1% |
| Pro tier subscribers | 10 | 100 |

---

## Integração MISP (Malware Information Sharing Platform)

O Hub EzyShield e o MISP servem propósitos diferentes e são complementares:

- **Hub** = blocklist operacional (IP → ban em segundos), EzyShield-to-EzyShield
- **MISP** = threat intel estruturada (IOCs, correlações, TTPs), ecossistema amplo

O EzyShield pode atuar como **consumidor e/ou publicador** de um MISP externo.

### Config

```yaml
community:
  hub_url: https://hub.ezyshield.io/api/v1

  misp:
    enabled: true
    url: https://misp.empresa.local
    api_key: env:MISP_API_KEY

    consume:
      enabled: true
      tags: ["ezyshield", "blocklist", "network-attack"]
      min_threat_level: 2           # 1=high, 2=medium, 3=low
      types: ["ip-src", "ip-dst"]   # só IPs
      update_interval: 1h

    publish:
      enabled: false                # opt-in explícito
      event_category: "Network activity"
      threat_level: 2
      tags: ["ezyshield", "automated"]
      min_score: 80                 # só publica verdicts com score alto
      min_reporters: 3              # só IPs validados por múltiplas instâncias
```

### Fluxo

```
MISP ──(consume)──▶ EzyShield (IPs com tag "blocklist" viram bans locais)
EzyShield ──(publish)──▶ MISP (verdicts de alta confiança como eventos)
```

### Casos de uso

1. **Empresa com MISP interno** — EzyShield consome blocklist do SOC e publica ataques detectados de volta
2. **Comunidade/CERT** — instâncias EzyShield alimentam um MISP compartilhado
3. **Híbrido** — Hub para velocidade (real-time), MISP para contexto e correlação

### Phase

- MISP consume: Phase 4 (junto com Hub MVP)
- MISP publish: Phase 5 (requer validação de qualidade dos dados)

---

## MISP Comunitário Hospedado (misp.ezyshield.io)

Além de integrar com MISPs externos, o EzyShield mantém **sua própria instância MISP pública** — um MISP comunitário hospedado para os usuários que não têm SOC nem infraestrutura de threat intel.

### Por quê

- Sysadmin com 2-3 VPS nunca vai instalar um MISP (complexo, pesado, precisa manter)
- Mas pode se beneficiar da mesma inteligência que SOCs de empresas grandes usam
- MISP é AGPL (mesma licença do EzyShield) — pode hospedar sem restrição
- Interop nativa com outros MISPs: CERTs, universidades, comunidades de segurança

### Relação Hub vs MISP hosted

```
Hub (rápido, operacional)          MISP hosted (rico, interoperável)
─────────────────────────          ──────────────────────────────────
IP → ban em segundos               IOCs completos (IP, hash, domain, URL)
Protocolo leve, custom             STIX/TAXII, formato padrão
Apenas IPs + score + ASN           Correlações, TTPs, campanhas, atribuição
EzyShield-only                     Interop com todo ecossistema MISP
Todos os tiers                     Pro+ tier
```

### Fluxo entre componentes

```
Instâncias EzyShield
       │
       ├──(push verdicts)──▶ Hub ──(alta confiança)──▶ MISP hosted
       │                                                    │
       │◀──(pull blocklist)── Hub ◀──(IOCs ip-src)─────────┘
       │
       └──(pull eventos)─────────────────────────────── MISP hosted
```

- Hub alimenta MISP: verdicts com score ≥90 e ≥5 reporters → evento MISP automático
- MISP alimenta Hub: IOCs tipo ip-src com threat_level ≤2 → entram na blocklist
- MISPs externos (CERTs) sincronizam com o MISP EzyShield via protocolo padrão

### Acesso por tier

| Tier | Hub | MISP hosted |
|------|-----|-------------|
| Free | blocklist 1x/dia | leitura (eventos públicos, IPs) |
| Pro | blocklist real-time | leitura + escrita + feeds de CERTs parceiros |
| Enterprise | feeds customizados | instância MISP dedicada syncada com o comunitário |

### Valor para a comunidade

1. **Novos usuários** ganham proteção imediata ao ativar (blocklist + IOCs de quem já usa)
2. **Contribuidores** enriquecem o ecossistema (cada ban validado melhora para todos)
3. **CERTs/pesquisadores** podem consumir dados do MISP EzyShield via protocolo padrão
4. **Empresas** usam como source no seu MISP interno (sync bidirecional)

### Implementação

- **Phase 4**: MISP instance hospedada (read-only para free, alimentada pelo Hub)
- **Phase 5**: Escrita pelo Pro tier, sync com CERTs externos, auto-geração de eventos
- **Stack**: MISP Docker + PostgreSQL, hospedado separado do Hub (compliance)

---

*Draft criado em 2026-06-18. Será decomposto em épica + issues quando Phase 2 estiver concluída.*
