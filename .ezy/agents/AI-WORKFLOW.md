# AI WORKFLOW GUIDE — Kiro CLI, Claude.ai e Copilot Pro

> `docs/AI-WORKFLOW.md` — leia antes de qualquer sessão de desenvolvimento.

---

## O que mudou: Kiro CLI vs Kiro IDE

Você tem o **Kiro CLI** (terminal), não o Kiro IDE (editor visual). Isso muda bastante coisa — para melhor:

| | Kiro IDE | Kiro CLI (você tem) |
|---|---|---|
| Onde roda | Editor gráfico | Terminal / CI headless |
| Integração GitHub | Manual | **Nativa via MCP** (cria issues, PRs, reviews) |
| Automação | Limitada | **GitHub Actions com `--no-interactive`** |
| Specs | `.kiro/specs/` visual | `.kiro/specs/` + `.kiro/agents/` JSON |
| Steering | GUI | `.kiro/steering/*.md` (lidos automaticamente) |

**Conclusão prática:** Kiro CLI pode rodar como agente autônomo no CI. Isso significa que você pode ter um pipeline de agentes que funciona **sem você precisar abrir nada** — só aprovar o merge final.

---

## O pipeline de 5 agentes

```
GitHub Issue criada (manager)
        ↓
  Executor implementa
  (branch → código → testes → PR)
        ↓
  Reviewer avalia o PR
  (SECURITY-REVIEW.md seção a seção)
        ↓
    findings? ──Yes──→ Fixer corrige
        ↓                    ↓
       No              push → volta ao Reviewer
        ↓
  Validator valida tudo
  (CI verde + critérios + findings resolvidos)
        ↓
  ready-to-merge label
        ↓
  Você (humano) faz o merge  ← único toque humano obrigatório
        ↓
  Manager cria próxima issue
```

### Os 5 agentes e seus papéis

| Agente | Arquivo | Ferramenta | O que faz | O que NUNCA faz |
|---|---|---|---|---|
| **Manager** | `.kiro/agents/manager.json` | Kiro CLI | Lê ISSUES.md, cria próxima issue no GitHub na ordem certa, bloqueia se PR anterior não foi merged | Escreve código |
| **Executor** | `.kiro/agents/executor.json` | Kiro CLI | Pega a issue aberta, implementa, `make test -race`, abre PR com security review preenchido | Aprova sua próprio PR |
| **Reviewer** | `.kiro/agents/reviewer.json` | Kiro CLI | Lê o diff, aplica SECURITY-REVIEW.md seção a seção, posta FINDING/OK/N/A, REQUEST CHANGES ou APPROVE | Escreve código |
| **Fixer** | `.kiro/agents/fixer.json` | Kiro CLI | Lê os FINDINGs do reviewer, corrige, `make test -race`, push no mesmo branch | Remove testes ou enfraquecer invariantes |
| **Validator** | `.kiro/agents/validator.json` | Kiro CLI | Checa CI verde + todos critérios + FINDINGs resolvidos → APPROVE + `ready-to-merge` | Fazer merge (esse é você) |

---

## Como rodar os agentes

### Setup único (faça uma vez)
```bash
# 1. Instalar Kiro CLI
npm install -g @kirodotdev/kiro-cli   # ou o método na docs.kiro.dev
kiro login   # autentica com sua conta

# 2. Gerar API key para CI headless
# Kiro.dev → Account Settings → API Keys → New Key
# Adicione como secret no GitHub: Settings → Secrets → KIRO_API_KEY

# 3. GitHub MCP server (permite Kiro acessar issues/PRs)
# Já configurado no .kiro/agents/*.json via tools githubCreate*
# Adicione GITHUB_TOKEN também como secret

# 4. Symlink para Claude Code
ln -s AGENTS.md CLAUDE.md
git add CLAUDE.md && git commit -m "chore: CLAUDE.md symlink for Claude Code"
```

### Modo automático (CI — o que roda sozinho)
O arquivo `.github/workflows/agents.yaml` dispara:
- **Executor** → quando uma issue é atribuída ao usuário `ezyshield-executor`
- **Reviewer** → quando uma PR é aberta
- **Fixer** → quando o reviewer posta REQUEST_CHANGES
- **Validator** → quando o fixer faz push (e CI passa)

Para iniciar o ciclo:
```bash
# Dispara o manager manualmente (cria a próxima issue)
gh workflow run agents.yaml -f agent=manager

# Atribui a issue ao executor para ele começar
gh issue edit <N> --add-assignee ezyshield-executor
```

### Modo manual (terminal — para quando quiser controle)
```bash
# Rodar qualquer agente diretamente
kiro --agent .kiro/agents/executor.json \
  "Implemente a issue #5 seguindo AGENTS.md e ARCHITECTURE.md §3-4"

kiro --agent .kiro/agents/reviewer.json \
  "Revise a PR #12 aplicando docs/SECURITY-REVIEW.md completo"

# Headless (sem browser, para scripts)
KIRO_API_KEY=xxx kiro --no-interactive \
  --agent .kiro/agents/validator.json \
  "Valide a PR #12"
```

---

## Claude.ai (este chat) — papel no pipeline

Claude.ai não tem acesso ao seu filesystem ou GitHub. Seu papel é **antes e depois** do pipeline de agentes:

| Quando usar | Para quê |
|---|---|
| Antes de uma issue complexa | "Como essa feature encaixa na arquitetura? Tem trade-off de segurança?" |
| Quando um agente travar | Colar o erro/diff aqui e perguntar "o que está errado?" |
| Revisão de PRs críticas (🔴) | Colar o diff aqui para uma segunda opinião além do reviewer agent |
| Atualizar PLAN/ARCHITECTURE | Novas features, ADRs, decisões de design |
| Resolver conflitos entre agentes | "O reviewer pediu X mas o fixer fez Y, quem está certo?" |

---

## Copilot Pro — papel no pipeline

Com o pipeline de agentes rodando, o Copilot tem um papel mais estreito:

| Quando usar | Para quê |
|---|---|
| Você está editando manualmente | Completions inline no VS Code/JetBrains |
| Revisão rápida de um arquivo | "Tem algo estranho nesse trecho?" no Copilot Chat |
| Quando Kiro CLI não está disponível | Fallback para implementar um stub rapidamente |

**Não use Copilot para:** decisões de design, issues de segurança, ou qualquer coisa nos caminhos 🔴 (enforcer, parser, decision engine, AI boundary). Nesses casos, use Claude.ai.

---

## A ordem das issues (não pule)

```
#1 → #2 → #3 → #4   (foundations — bloqueiam tudo)
              ↓
         #5 e #6 (parsers — podem ser paralelos)
              ↓
         #7 (rule engine — precisa de #5 e #6)
              ↓
         #8 (decision — precisa de #7)    #13 (scan — pode iniciar aqui)
              ↓
         #9 (enforcer — precisa de #8)   #14 (security harness — paralelo)
              ↓
        #10 e #11 (notifiers + daemon — podem ser paralelos)
              ↓
         #12 (AI provider — depois de #11)
```

O manager agent conhece essa ordem e nunca cria issue N+1 com N aberta.

---

## O único toque humano obrigatório

**Você faz o merge.** Tudo mais os agentes fazem. A razão é intencional: para um daemon de segurança que roda como root, o humano é a última barreira. O validator aprova e adiciona `ready-to-merge` — você vê, confirma que faz sentido, e clica em merge.

Com o tempo, à medida que você ganha confiança no pipeline, pode habilitar auto-merge para issues de fase 0 (infra/CI) e manter revisão manual para issues 🔴.

---

## Quando algo der errado

| Sintoma | Provável causa | Ação |
|---|---|---|
| Executor abre PR com security review vazio | Não leu SECURITY-REVIEW.md | Dispatcher manual: `kiro --agent executor.json "releia docs/SECURITY-REVIEW.md e preencha a seção na PR #N"` |
| Reviewer aprova PR com FINDING óbvio | Contexto insuficiente | Cole o diff aqui no Claude.ai para segunda opinião |
| Fixer "corrigiu" removendo o teste | Violou Hard Rule | Rejeite, abra issue de follow-up, traga para Claude.ai |
| Validator nunca aprova porque CI sempre falha | Bug no código ou config de CI | Claude Code: `claude "o job test está falhando, veja o log e corrija"` |
| Manager cria issue fora de ordem | Bug no agent | Corrija `.kiro/agents/manager.json` e traga para Claude.ai para revisão |
