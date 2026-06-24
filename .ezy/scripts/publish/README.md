# Public-publication safety config (`.ezy/scripts/publish/`)

Everything here is **private** — the whole `.ezy/` tree is outside the sync
allowlist (root `scripts/` ships only `get.sh`), so these files never reach the
public repo. They drive the fail-closed gate that protects `ezy-shield-public`.

## The two-layer model (mirrors EzyShield itself)

Like the product, publishing has a **deterministic gate** (rules win) and an
**AI pass** (suggestions, bounded by policy — it can only *add* findings, never
unblock a push):

1. **Deterministic gate — [`../sync-to-public.sh`](../sync-to-public.sh)**
   - **Path allowlist** (`INCLUDE_PATHS` in the script): only listed paths are
     even eligible. Fail-closed — a new top-level file is private by default.
   - **`deny-terms.txt`**: internal-only terms (Kiro, `.ezy/`, private repo
     name…). A match anywhere in the filtered tree aborts the publish.
   - **`secret-patterns.txt`**: secret regexes (keys, tokens, PEM blocks…).
   - **gitleaks**: used automatically when installed (`--no-git` on the tree).
   Any hit ⇒ nothing is pushed.

2. **AI pass — the `repo-sanitizer` agent** (`.claude/agents/`)
   Reads the filtered tree and catches what regex can't: a paragraph in `docs/`
   describing the private pipeline, a code comment leaking strategy, internal
   URLs, author PII. It reports findings and, when it learns a new leak class,
   **appends a pattern here** so the deterministic gate catches it next time.

## The learning loop

`deny-terms.txt` and `secret-patterns.txt` are the agent's long-term memory.
Each new confirmed leak class becomes a new line (with a `# why:` comment), so
the cheap deterministic gate keeps absorbing what the expensive AI spotted once.
Review diffs to these files like any security rule change.

## Usage

```bash
# README.md is already the public/sanitized one; README-private.md is excluded
# by the allowlist. No rename step needed.

# Dry run: build the filtered tree, run all scanners, push NOTHING.
.ezy/scripts/sync-to-public.sh --dry-run

# Real publish: scan, then force-push private dev -> public dev, open PR dev->main.
.ezy/scripts/sync-to-public.sh

# Or drive the whole thing (dry-run + agent audit + push) via the skill:
#   /publish
```
