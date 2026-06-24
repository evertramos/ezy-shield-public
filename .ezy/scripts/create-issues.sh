#!/usr/bin/env bash
# Creates labels and the initial issues on GitHub from ISSUES.md.
# Usage: ./.ezy/scripts/create-issues.sh [owner/repo]
# Requirements: gh CLI installed and authenticated (gh auth login). Run from repo root.
set -euo pipefail

GH="${GH:-gh}"
REPO="${1:-}"
if [[ -z "$REPO" ]]; then
  REPO=$($GH repo view --json nameWithOwner -q .nameWithOwner)
fi
echo "Target repo: $REPO"
[[ -f ISSUES.md ]] || { echo "ISSUES.md not found (run from repo root)"; exit 1; }

# --- labels ---
while read -r name color; do
  $GH label create "$name" --repo "$REPO" --color "$color" --force >/dev/null && echo "label: $name"
done << 'EOF'
phase-0 0e8a16
phase-1 1d76db
core d93f0b
cli c2e0c6
config bfdadc
storage 5319e7
detection fbca04
enforcement b60205
notify 0052cc
ai 7057ff
infra cfd3d7
security ee0701
good-first-issue 7f8c8d
EOF

# --- issues ---
title=""; labels=""; body=""
flush() {
  [[ -z "$title" ]] && return 0
  echo "creating issue: $title"
  $GH issue create --repo "$REPO" --title "$title" --label "$labels" --body "$body" >/dev/null
  sleep 1
  title=""; labels=""; body=""
}

while IFS= read -r line; do
  if [[ "$line" == "## #"* ]]; then
    flush
    title="${line#\#\# \#}"          # "1 — Repo scaffolding + CI pipeline"
    title="${title#* — }"            # strip number
    continue
  fi
  [[ "$line" == "### Suggested labels"* ]] && break
  [[ -z "$title" ]] && continue      # preamble before first issue
  if [[ "$line" == "**Labels:**"* ]]; then
    labels="${line#\*\*Labels:\*\* }"
    labels="${labels//, /,}"
    continue
  fi
  [[ "$line" == "---" ]] && continue
  body+="$line"$'\n'
done < ISSUES.md
flush

echo "Done. View them: $GH issue list --repo $REPO"
