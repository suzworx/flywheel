#!/usr/bin/env bash
# desktop-preview.sh copies the desktop window's frontend (desktop/frontend) to
# docs/desktop-preview/, the clickable preview on the docs site: with no Wails
# runtime the page falls back to mock.js and its sample factory.
#
#   bash scripts/desktop-preview.sh          # sync the copy
#   bash scripts/desktop-preview.sh --check  # exit 1 if the copy is stale (CI)
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
src="$root/desktop/frontend"
dst="$root/docs/desktop-preview"

files() { (cd "$1" && find . -type f ! -path './repro/*' | LC_ALL=C sort); }

if [ "${1:-}" = "--check" ]; then
  [ -d "$dst" ] || { echo "desktop-preview.sh: $dst is missing; run bash scripts/desktop-preview.sh" >&2; exit 1; }
  if [ "$(files "$src")" != "$(files "$dst")" ]; then
    echo "desktop-preview.sh: docs/desktop-preview lists different files; run bash scripts/desktop-preview.sh" >&2; exit 1
  fi
  while IFS= read -r f; do
    if ! cmp -s <(tr -d '\r' < "$src/$f") <(tr -d '\r' < "$dst/$f"); then
      echo "desktop-preview.sh: docs/desktop-preview/${f#./} is stale; run bash scripts/desktop-preview.sh" >&2; exit 1
    fi
  done < <(files "$src")
  echo "docs/desktop-preview matches desktop/frontend"
  exit 0
fi

rm -rf "$dst"
mkdir -p "$dst"
while IFS= read -r f; do
  mkdir -p "$dst/$(dirname "$f")"
  cp "$src/$f" "$dst/$f"
done < <(files "$src")
echo "synced desktop/frontend -> docs/desktop-preview"
