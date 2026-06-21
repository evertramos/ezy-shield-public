#!/bin/bash
# scripts/sync-to-public.sh
# Syncs the private repo to the public repo, including ONLY specified paths.
# Usage: ./scripts/sync-to-public.sh [branch]
set -euo pipefail

BRANCH="${1:-main}"
PUBLIC_REMOTE="public"
TEMP_BRANCH="sync-public-$$"

# Only these paths go to the public repo — everything else stays private
INCLUDE_PATHS=(
  .github
  .gitignore
  .golangci.yml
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
  scripts/sync-to-public.sh
  web
)

echo "=== Syncing '$BRANCH' to public repo (include-only) ==="
echo ""

cd "$(git rev-parse --show-toplevel)"

# Safety: abort if there are uncommitted changes
if ! git diff --quiet || ! git diff --cached --quiet || [ -n "$(git ls-files --others --exclude-standard)" ]; then
  echo "Error: working tree is dirty. Commit or stash changes before syncing."
  exit 1
fi

if ! git remote get-url "$PUBLIC_REMOTE" &>/dev/null; then
  echo "Error: remote '$PUBLIC_REMOTE' not configured."
  echo "Run: git remote add public git@github.com:evertramos/ezy-shield-public.git"
  exit 1
fi

echo "Creating filtered copy of '$BRANCH'..."
git checkout "$BRANCH" --quiet
git checkout -b "$TEMP_BRANCH" --quiet

# Get all tracked files, remove those NOT in INCLUDE_PATHS
mapfile -t all_files < <(git ls-files)

for f in "${all_files[@]}"; do
  included=false
  for inc in "${INCLUDE_PATHS[@]}"; do
    if [[ "$f" == "$inc" || "$f" == "$inc"/* ]]; then
      included=true
      break
    fi
  done
  if [[ "$included" == false ]]; then
    git rm -rf --quiet "$f" 2>/dev/null || true
  fi
done

git add -A
if git diff --cached --quiet; then
  echo "Nothing to filter — all files are in include list."
else
  git commit -m "sync: include only public paths" --quiet
fi

echo "Pushing to ${PUBLIC_REMOTE}/${BRANCH}..."
git push "$PUBLIC_REMOTE" "${TEMP_BRANCH}:${BRANCH}" --force

git checkout "$BRANCH" --quiet
git branch -D "$TEMP_BRANCH" --quiet

echo ""
echo "✅ Done! Public repo updated: https://github.com/evertramos/ezy-shield-public"
echo ""
echo "Included paths:"
printf "  %s\n" "${INCLUDE_PATHS[@]}"
