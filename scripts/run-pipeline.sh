#!/usr/bin/env bash
# run-pipeline.sh — Executa o pipeline de desenvolvimento issue por issue.
# Uso: ./scripts/run-pipeline.sh [issue_number]
#   Sem argumento: detecta a próxima issue a criar/implementar.
#   Com argumento: executa a issue específica (ex: ./scripts/run-pipeline.sh 1)
#
# Requisitos: gh (autenticado), claude (Claude Code), go, make
# O script NÃO faz merge — apenas cria issue, implementa e abre PR.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ISSUES_FILE="$REPO_ROOT/.ezy/plans/ISSUES.md"
AGENTS_FILE="$REPO_ROOT/.ezy/agents/AGENTS.md"
ARCH_FILE="$REPO_ROOT/.ezy/ARCHITECTURE.md"
SECURITY_REVIEW="$REPO_ROOT/docs/SECURITY-REVIEW.md"

# Cores
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; NC='\033[0m'
info() { echo -e "${BLUE}[pipeline]${NC} $*"; }
warn() { echo -e "${YELLOW}[pipeline]${NC} $*"; }
success() { echo -e "${GREEN}[pipeline]${NC} $*"; }
error() { echo -e "${RED}[pipeline]${NC} $*" >&2; }

# ─── Extrai uma issue do ISSUES.md pelo número ─────────────────────────────
extract_issue() {
  local num="$1"
  local in_issue=false
  local body=""
  local title=""
  local labels=""

  while IFS= read -r line; do
    # Detecta início da issue desejada
    if [[ "$line" =~ ^##\ \#${num}\ —\ (.+)$ ]]; then
      title="${BASH_REMATCH[1]}"
      in_issue=true
      continue
    fi
    # Detecta início da próxima issue (fim da atual)
    if $in_issue && [[ "$line" =~ ^##\ \# ]]; then
      break
    fi
    # Detecta início de seção não-issue (ex: "### Suggested labels")
    if $in_issue && [[ "$line" =~ ^###\ Suggested ]]; then
      break
    fi
    if $in_issue; then
      if [[ "$line" == "**Labels:"* ]]; then
        labels="${line#\*\*Labels:\*\* }"
        labels="${labels//, /,}"
        continue
      fi
      [[ "$line" == "---" ]] && continue
      body+="$line"$'\n'
    fi
  done < "$ISSUES_FILE"

  if [[ -z "$title" ]]; then
    error "Issue #$num não encontrada em $ISSUES_FILE"
    return 1
  fi

  echo "$title"
  echo "---LABELS---"
  echo "$labels"
  echo "---BODY---"
  echo "$body"
}

# ─── Encontra o número da próxima issue a criar ────────────────────────────
next_issue_number() {
  # Lista issues abertas no GitHub e encontra a próxima não criada
  local existing
  existing=$(gh issue list --state all --limit 100 --json number -q '.[].number' 2>/dev/null | sort -n)

  for num in $(seq 1 14); do
    if ! echo "$existing" | grep -qx "$num"; then
      echo "$num"
      return
    fi
  done
  echo "0"  # todas já criadas
}

# ─── Cria a issue no GitHub ─────────────────────────────────────────────────
create_issue() {
  local num="$1"
  local data
  data=$(extract_issue "$num")

  local title labels body
  title=$(echo "$data" | head -1)
  labels=$(echo "$data" | sed -n '/^---LABELS---$/,/^---BODY---$/p' | grep -v '^---')
  body=$(echo "$data" | sed -n '/^---BODY---$/,$p' | tail -n +2)

  info "Criando issue #$num: $title"
  info "Labels: $labels"

  gh issue create \
    --title "$title" \
    --label "$labels" \
    --body "$body"

  success "Issue #$num criada!"
}

# ─── Chama o Claude Code para implementar ───────────────────────────────────
execute_issue() {
  local num="$1"
  local data
  data=$(extract_issue "$num")
  local title
  title=$(echo "$data" | head -1)

  info "Executando Claude Code para issue #$num: $title"
  warn "Isso pode levar vários minutos..."

  local prompt="Lê os seguintes arquivos do projeto:
- .ezy/agents/AGENTS.md (regras e convenções)
- .ezy/ARCHITECTURE.md §3-4 (domain types e interfaces)
- .ezy/plans/ISSUES.md (a issue #${num} especificamente)

Implementa a issue #${num} — \"${title}\" — seguindo todos os acceptance criteria.

Regras obrigatórias:
- Go >= 1.22, sem CGO, netip.Addr para IPs, fmt.Errorf com %w
- Rode 'make lint test' (ou equivalente) e itere até verde
- Ao terminar, abra uma PR com:
  - Título: feat(scope): ${title} (closes #${num})
  - Body preenchido usando .github/pull_request_template.md
  - Seção de security review preenchida (FINDING/OK/N/A por seção)"

  # Issues de segurança (🔴) precisam de contexto extra
  if [[ "$num" -ge 5 ]]; then
    prompt+="

ATENÇÃO: esta issue toca áreas sensíveis. Lê também docs/SECURITY-REVIEW.md e aplica as verificações das seções relevantes."
  fi

  cd "$REPO_ROOT"
  claude --dangerously-skip-permissions -p "$prompt"
}

# ─── Status ─────────────────────────────────────────────────────────────────
show_status() {
  info "=== Status do Pipeline ==="
  echo ""
  info "Issues no GitHub:"
  gh issue list --state all --limit 20 --json number,title,state \
    -q '.[] | "#\(.number) [\(.state)] \(.title)"'
  echo ""
  info "PRs abertas:"
  gh pr list --json number,title,state \
    -q '.[] | "#\(.number) [\(.state)] \(.title)"'
  echo ""
  local next
  next=$(next_issue_number)
  if [[ "$next" == "0" ]]; then
    success "Todas as 14 issues já foram criadas!"
  else
    info "Próxima issue a criar: #$next"
  fi
}

# ─── Main ───────────────────────────────────────────────────────────────────
main() {
  cd "$REPO_ROOT"

  # Verifica pré-requisitos
  command -v gh >/dev/null || { error "gh CLI não encontrado"; exit 1; }
  command -v claude >/dev/null || { error "claude CLI não encontrado"; exit 1; }
  command -v go >/dev/null || { error "go não encontrado"; exit 1; }

  local action="${1:-}"
  local num="${2:-}"

  case "$action" in
    status)
      show_status
      ;;
    create)
      if [[ -z "$num" ]]; then
        num=$(next_issue_number)
        [[ "$num" == "0" ]] && { success "Todas as issues já foram criadas."; exit 0; }
      fi
      create_issue "$num"
      ;;
    execute)
      if [[ -z "$num" ]]; then
        # Encontra a issue aberta mais recente
        num=$(gh issue list --state open --limit 1 --json number -q '.[0].number')
        [[ -z "$num" ]] && { warn "Nenhuma issue aberta. Use: $0 create"; exit 0; }
      fi
      execute_issue "$num"
      ;;
    run)
      # Ciclo completo: cria se necessário + executa
      if [[ -z "$num" ]]; then
        num=$(next_issue_number)
        [[ "$num" == "0" ]] && { success "Todas as issues criadas. Verificando PRs pendentes..."; show_status; exit 0; }
      fi
      # Verifica se já existe a issue no GitHub
      if ! gh issue view "$num" >/dev/null 2>&1; then
        create_issue "$num"
        sleep 2
      fi
      execute_issue "$num"
      ;;
    *)
      echo "Uso: $0 <comando> [numero_issue]"
      echo ""
      echo "Comandos:"
      echo "  status           — Mostra estado atual (issues, PRs)"
      echo "  create [N]       — Cria a issue #N (ou a próxima na fila)"
      echo "  execute [N]      — Executa Claude Code na issue #N (ou a aberta)"
      echo "  run [N]          — Cria + executa em sequência"
      echo ""
      echo "Exemplo de fluxo:"
      echo "  $0 status        # vê onde está"
      echo "  $0 run            # cria próxima issue e implementa"
      echo "  # ... revisa a PR, faz merge ..."
      echo "  $0 run            # próxima issue automaticamente"
      ;;
  esac
}

main "$@"
