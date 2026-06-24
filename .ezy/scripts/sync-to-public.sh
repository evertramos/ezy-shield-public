#!/bin/bash
# .ezy/scripts/sync-to-public.sh
#
# Sync the PRIVATE repo to the PUBLIC repo with a fail-closed safety gate.
#
# Two layers, mirroring EzyShield's own design (rules win, AI only suggests):
#   1. Path allowlist  : only INCLUDE_PATHS are eligible (private by default).
#   2. Content scanners: deny-terms.txt + secret-patterns.txt + gitleaks (if
#      installed) run over the filtered tree. ANY hit aborts the publish.
# The repo-sanitizer agent / `/publish` skill add a semantic pass on top.
#
# Flow: private <source> --(force)--> public <PUBLIC_BRANCH> ; then PR -> PR_BASE.
#
# Usage:
#   .ezy/scripts/sync-to-public.sh [--dry-run] [--no-pr] [source-branch]
#     --dry-run   build filtered tree + run scanners, push NOTHING
#     --no-pr     push, but don't open/update the public PR
#     source      private branch to publish from (default: current branch)
#
# Env overrides: PUBLIC_REMOTE (default "public"), PUBLIC_BRANCH (default "dev"),
#                PR_BASE (default "main").
set -euo pipefail

# --- args / config ---------------------------------------------------------
DRY_RUN=false
OPEN_PR=true
SOURCE_BRANCH=""
for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY_RUN=true ;;
    --no-pr)   OPEN_PR=false ;;
    -*)        echo "Unknown flag: $arg" >&2; exit 2 ;;
    *)         SOURCE_BRANCH="$arg" ;;
  esac
done

PUBLIC_REMOTE="${PUBLIC_REMOTE:-public}"
PUBLIC_BRANCH="${PUBLIC_BRANCH:-dev}"
PR_BASE="${PR_BASE:-main}"
TEMP_BRANCH="sync-public-$$"

cd "$(git rev-parse --show-toplevel)"
ROOT="$(pwd)"
SOURCE_BRANCH="${SOURCE_BRANCH:-$(git rev-parse --abbrev-ref HEAD)}"
CONFIG_DIR=".ezy/scripts/publish"

# Only these paths go to the public repo — everything else stays private.
INCLUDE_PATHS=(
  .github
  .gitignore
  .golangci.yml
  AGENTS.md
  CLA.md
  CONTRIBUTING.md
  LICENSE
  Makefile
  README.md
  SECURITY.md
  cmd
  configs
  docs
  fixtures
  go.mod
  go.sum
  internal
  pkg
  scripts/get.sh
  web
)

echo "=== Sync '$SOURCE_BRANCH' (private) -> '$PUBLIC_REMOTE/$PUBLIC_BRANCH' (public) ==="
[[ "$DRY_RUN" == true ]] && echo "    MODE: dry-run (no push)"
echo ""

# --- preflight safety ------------------------------------------------------
if ! git diff --quiet || ! git diff --cached --quiet || [ -n "$(git ls-files --others --exclude-standard)" ]; then
  echo "Error: working tree is dirty. Commit or stash changes before syncing." >&2
  exit 1
fi
if ! git remote get-url "$PUBLIC_REMOTE" &>/dev/null; then
  echo "Error: remote '$PUBLIC_REMOTE' not configured." >&2
  echo "Run: git remote add public git@github.com:<owner>/ezy-shield-public.git" >&2
  exit 1
fi

ORIGINAL_BRANCH="$(git rev-parse --abbrev-ref HEAD)"
cleanup() {
  git checkout "$ORIGINAL_BRANCH" --quiet 2>/dev/null || true
  git branch -D "$TEMP_BRANCH" --quiet 2>/dev/null || true
}
trap cleanup EXIT

# --- load learned scanners (BEFORE filtering deletes them from the tree) ---
load_patterns() { # strips trailing '# ...' comments and blank lines
  local f="$1"
  [[ -f "$f" ]] || { echo ""; return; }
  sed -e 's/[[:space:]]*#.*$//' -e '/^[[:space:]]*$/d' "$f"
}
mapfile -t DENY_TERMS    < <(load_patterns "$CONFIG_DIR/deny-terms.txt")
mapfile -t SECRET_PATS   < <(load_patterns "$CONFIG_DIR/secret-patterns.txt")
mapfile -t EXCLUDE_PATHS < <(load_patterns "$CONFIG_DIR/exclude-paths.txt")
mapfile -t ALLOW_EXCEPT  < <(load_patterns "$CONFIG_DIR/allow-exceptions.txt")

# --- build the filtered public tree on a throwaway branch ------------------
echo "Building filtered copy of '$SOURCE_BRANCH'..."
git checkout "$SOURCE_BRANCH" --quiet
git checkout -b "$TEMP_BRANCH" --quiet

# Note: README.md is already the public/sanitized README. Any README-private.md /
# README-public.md are not in the allowlist, so the filter below drops them.

# AGENTS transform: the private AGENTS.md (.ezy/agents/, names the build pipeline
# and links private docs) must NOT ship. The public contributor rules live in
# AGENTS-public.md; publish them as AGENTS.md. The filter then drops the source.
if git ls-files --error-unmatch AGENTS-public.md &>/dev/null; then
  echo "  AGENTS: publishing AGENTS-public.md as AGENTS.md"
  cp AGENTS-public.md AGENTS.md
fi

# Allowlist filter: a file ships only if it is under an INCLUDE_PATHS entry AND
# not matched by exclude-paths.txt (private files living inside allowlisted dirs,
# e.g. .github/workflows/agents.yaml — the private Kiro pipeline).
mapfile -t all_files < <(git ls-files)
for f in "${all_files[@]}"; do
  included=false
  for inc in "${INCLUDE_PATHS[@]}"; do
    if [[ "$f" == "$inc" || "$f" == "$inc"/* ]]; then included=true; break; fi
  done
  if [[ "$included" == true ]]; then
    for ex in "${EXCLUDE_PATHS[@]}"; do
      [[ -z "$ex" ]] && continue
      if [[ "$f" =~ $ex ]]; then included=false; echo "  excluded (private): $f"; break; fi
    done
  fi
  [[ "$included" == false ]] && git rm -rf --quiet "$f" 2>/dev/null || true
done

# Reject symlinks: they can point outside the tree / leak private targets.
mapfile -t symlinks < <(git ls-files -s | awk '$1=="120000"{print $4}')
if [[ ${#symlinks[@]} -gt 0 ]]; then
  echo "  Removing symlinks (not publishable):"
  for s in "${symlinks[@]}"; do echo "    - $s"; git rm -rf --quiet "$s" 2>/dev/null || true; done
fi

# Link rewrite: private docs point cross-refs at .ezy/agents/AGENTS.md (correct
# privately). In the published copy, repoint them to the public root AGENTS.md so
# links resolve and the .ezy/ deny-term stays clean. Private sources are untouched.
while IFS= read -r f; do
  if grep -qF '.ezy/agents/AGENTS.md' "$f" 2>/dev/null; then
    sed -i 's#\.ezy/agents/AGENTS\.md#AGENTS.md#g' "$f"
    echo "  repointed AGENTS.md link in: $f"
  fi
done < <(git ls-files)

git add -A

# --- fail-closed content scanners ------------------------------------------
echo ""
echo "Scanning filtered tree for secrets and internal-only terms..."
FINDINGS=0
report_hits() { # $1=label  $2=hits-text
  if [[ -n "$2" ]]; then
    FINDINGS=$((FINDINGS + 1))
    echo ""
    echo "  🔴 $1:"
    printf '%s\n' "$2" | sed 's/^/      /'
  fi
}

# Scan only what will actually be published.
mapfile -t public_files < <(git ls-files)

# Drop hits explicitly acknowledged as safe in allow-exceptions.txt (e.g. fake
# secrets in *_test.go). Exceptions must be SPECIFIC — they're anchored to the
# "file:line:content" form, never a blanket path skip.
filter_exceptions() {
  local hits="$1"
  [[ -z "$hits" || ${#ALLOW_EXCEPT[@]} -eq 0 ]] && { printf '%s' "$hits"; return; }
  local pat_args=()
  for e in "${ALLOW_EXCEPT[@]}"; do [[ -n "$e" ]] && pat_args+=(-e "$e"); done
  [[ ${#pat_args[@]} -eq 0 ]] && { printf '%s' "$hits"; return; }
  printf '%s\n' "$hits" | grep -vE "${pat_args[@]}" || true
}

scan() { # $1=grep-flags  $2=pattern ; echo matching "file:line: text" minus exceptions
  local raw
  raw="$(printf '%s\0' "${public_files[@]}" | xargs -0 -r grep -n "$1" -e "$2" -- 2>/dev/null || true)"
  filter_exceptions "$raw"
}

for pat in "${SECRET_PATS[@]}"; do
  [[ -z "$pat" ]] && continue
  report_hits "secret pattern /$pat/" "$(scan -IE "$pat")"
done
for term in "${DENY_TERMS[@]}"; do
  [[ -z "$term" ]] && continue
  report_hits "forbidden term /$term/" "$(scan -inIE "$term")"
done

# gitleaks: optional defence-in-depth, used only when installed.
if command -v gitleaks &>/dev/null; then
  echo "  gitleaks: scanning working tree..."
  if ! gitleaks detect --no-git --source . --redact --no-banner --exit-code 1 >/tmp/gitleaks-$$.log 2>&1; then
    report_hits "gitleaks findings" "$(cat /tmp/gitleaks-$$.log)"
  fi
  rm -f /tmp/gitleaks-$$.log
else
  echo "  gitleaks: not installed (skipping — regex layer still active)"
fi

if [[ $FINDINGS -gt 0 ]]; then
  echo ""
  echo "❌ BLOCKED: $FINDINGS scanner category(ies) tripped. Nothing was published."
  echo "   Fix the source, or (if a false positive) tune $CONFIG_DIR/*.txt with a clear reason."
  exit 1
fi
echo "  ✅ Scanners clean."

# --- commit the filtered tree ----------------------------------------------
if git diff --cached --quiet; then
  echo "Nothing to filter — tree already matches the allowlist."
else
  git commit -m "sync: publish allowlisted paths from $SOURCE_BRANCH" --quiet
fi

# --- dry-run stops here ----------------------------------------------------
if [[ "$DRY_RUN" == true ]]; then
  echo ""
  echo "✅ Dry-run OK. Filtered tree built and scanners passed. No push performed."
  echo "   Next: run the repo-sanitizer agent / \`/publish\` for the semantic pass,"
  echo "   then re-run without --dry-run to push."
  exit 0
fi

# --- publish: force-push the mirror, then open/update the PR ---------------
echo ""
echo "Pushing filtered tree -> $PUBLIC_REMOTE/$PUBLIC_BRANCH (force)..."
git push "$PUBLIC_REMOTE" "${TEMP_BRANCH}:${PUBLIC_BRANCH}" --force

if [[ "$OPEN_PR" == true ]] && command -v gh &>/dev/null; then
  slug="$(git remote get-url "$PUBLIC_REMOTE" | sed -E 's#.*[:/]([^/]+/[^/]+?)(\.git)?$#\1#')"
  echo "Ensuring PR $PUBLIC_BRANCH -> $PR_BASE on $slug ..."
  if [[ -z "$(gh pr list --repo "$slug" --head "$PUBLIC_BRANCH" --base "$PR_BASE" --state open --json number -q '.[].number' 2>/dev/null)" ]]; then
    gh pr create --repo "$slug" --base "$PR_BASE" --head "$PUBLIC_BRANCH" \
      --title "Sync from private $SOURCE_BRANCH" \
      --body "Automated sync of allowlisted paths. Scanners (allowlist + deny-terms + secret-patterns + gitleaks-if-present) passed. Review before merge." \
      2>/dev/null && echo "  PR opened." || echo "  Could not open PR automatically — open $PUBLIC_BRANCH -> $PR_BASE manually."
  else
    echo "  PR already open (updated by the force-push)."
  fi
elif [[ "$OPEN_PR" == true ]]; then
  echo "gh not installed — open the PR manually: $PUBLIC_BRANCH -> $PR_BASE on the public repo."
fi

echo ""
echo "✅ Done. Public repo updated on branch '$PUBLIC_BRANCH'."
echo "Included paths:"
printf "  %s\n" "${INCLUDE_PATHS[@]}"
