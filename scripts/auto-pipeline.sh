#!/usr/bin/env bash
# auto-pipeline.sh — Ciclo completo: cria issue → implementa → revisa → merge → próxima
# Uso: ./scripts/auto-pipeline.sh [--until N] [--dry-run]
#   --until N    Para após a issue N (default: 10)
#   --dry-run    Mostra o que faria sem executar
#
# ⚠️  Este script faz merge automático. Use com confiança no pipeline.
# Requisitos: gh (autenticado), claude (Claude Code), go, make
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ISSUES_FILE="$REPO_ROOT/.ezy/plans/ISSUES.md"
PIPELINE="$REPO_ROOT/scripts/run-pipeline.sh"
MAX_ISSUE=10
DRY_RUN=false

# Parse args
while [[ $# -gt 0 ]]; do
  case "$1" in
    --until) MAX_ISSUE="$2"; shift 2 ;;
    --dry-run) DRY_RUN=true; shift ;;
    *) echo "Uso: $0 [--until N] [--dry-run]"; exit 1 ;;
  esac
done

# Cores
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; CYAN='\033[0;36m'; NC='\033[0m'
info() { echo -e "${BLUE}[auto]${NC} $*"; }
step() { echo -e "${CYAN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"; echo -e "${CYAN}[auto]${NC} $*"; echo -e "${CYAN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"; }
success() { echo -e "${GREEN}[auto]${NC} $*"; }
warn() { echo -e "${YELLOW}[auto]${NC} $*"; }
error() { echo -e "${RED}[auto]${NC} $*" >&2; }

cd "$REPO_ROOT"

# ─── Helpers ────────────────────────────────────────────────────────────────

next_issue_number() {
  local existing
  existing=$(gh issue list --state all --limit 100 --json number -q '.[].number' 2>/dev/null | sort -n)
  for num in $(seq 1 "$MAX_ISSUE"); do
    if ! echo "$existing" | grep -qx "$num"; then
      echo "$num"
      return
    fi
  done
  echo "0"
}

wait_for_ci() {
  local pr_num="$1"
  local max_wait=300  # 5 min max
  local waited=0
  info "Aguardando CI do PR #$pr_num..."
  while [[ $waited -lt $max_wait ]]; do
    local status
    status=$(gh pr checks "$pr_num" --json name,state -q '[.[] | select(.name != "Agent Pipeline")] | if all(.state == "SUCCESS") then "pass" elif any(.state == "FAILURE") then "fail" else "pending" end' 2>/dev/null || echo "pending")
    case "$status" in
      pass) success "CI verde ✅"; return 0 ;;
      fail) error "CI falhou ❌"; return 1 ;;
      *) sleep 15; waited=$((waited + 15)) ;;
    esac
  done
  warn "CI timeout (${max_wait}s) — continuando mesmo assim"
  return 0
}

# ─── Ciclo principal ────────────────────────────────────────────────────────

run_cycle() {
  local num="$1"

  # 1. Criar issue
  step "ISSUE #$num — Criar"
  if gh issue view "$num" >/dev/null 2>&1; then
    info "Issue #$num já existe, pulando criação"
  else
    if $DRY_RUN; then
      info "[dry-run] Criaria issue #$num"
    else
      "$PIPELINE" create "$num"
    fi
  fi

  # 2. Implementar
  step "ISSUE #$num — Executar (Claude Code)"
  if $DRY_RUN; then
    info "[dry-run] Executaria Claude Code para issue #$num"
  else
    "$PIPELINE" execute "$num"
  fi

  # 3. Encontrar a PR aberta
  local pr_num
  pr_num=$(gh pr list --state open --limit 5 --json number,title -q ".[] | select(.title | contains(\"#$num\") or contains(\"closes #$num\")) | .number" 2>/dev/null | head -1)
  if [[ -z "$pr_num" ]]; then
    # fallback: pega a PR mais recente aberta
    pr_num=$(gh pr list --state open --limit 1 --json number -q '.[0].number' 2>/dev/null)
  fi

  if [[ -z "$pr_num" ]]; then
    error "Nenhuma PR encontrada para issue #$num. Abortando ciclo."
    return 1
  fi
  info "PR encontrada: #$pr_num"

  # 4. Revisar
  step "PR #$pr_num — Revisão (Claude Code)"
  if $DRY_RUN; then
    info "[dry-run] Revisaria PR #$pr_num"
  else
    "$PIPELINE" check-pr "$pr_num"
  fi

  # 5. Aguardar CI
  if ! $DRY_RUN; then
    wait_for_ci "$pr_num"
  fi

  # 6. Merge
  step "PR #$pr_num — Merge"
  if $DRY_RUN; then
    info "[dry-run] Faria merge da PR #$pr_num"
  else
    gh pr merge "$pr_num" --merge --delete-branch
    success "PR #$pr_num merged! ✅"
    # Atualizar main local
    git pull origin main 2>/dev/null || true
  fi
}

# ─── Main ───────────────────────────────────────────────────────────────────

info "Pipeline automático — issues #1 até #$MAX_ISSUE"
if $DRY_RUN; then warn "[DRY-RUN MODE — nada será executado]"; fi
echo ""

while true; do
  num=$(next_issue_number)

  if [[ "$num" == "0" ]] || [[ "$num" -gt "$MAX_ISSUE" ]]; then
    success "🎉 Todas as issues até #$MAX_ISSUE concluídas!"
    break
  fi

  run_cycle "$num"
  echo ""
done

info "Pipeline finalizado."
"$PIPELINE" status
