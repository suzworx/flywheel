#!/usr/bin/env bash
# screenshots.sh regenerates the terminal screenshots under docs/assets/ from
# real CLI output: each scripts/demo.sh part is rendered by scripts/termshot.mjs
# into docs/assets/demo-<part>.svg. demo.sh pins every clock and masks every
# path, so a rerun changes a file only when the CLI's output changed.
#
#   bash scripts/screenshots.sh              # every screenshot below
#   bash scripts/screenshots.sh shell tools  # only these parts
#
# demo-deny-policy.svg is not here: it is a capture of a real OpenCode worker
# refused by skills/flywheel/references/worker-permissions.json. The tools part
# needs Chrome, Edge or Chromium (FLYWHEEL_BROWSER picks one).
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

title() {
  case "$1" in
    init) echo "flywheel init" ;;
    log-state) echo "flywheel log + state" ;;
    gauges) echo "flywheel validate + inspect + verify" ;;
    factory) echo "flywheel factory" ;;
    shell) echo "flywheel shell" ;;
    tools) echo "flywheel browser + desktop" ;;
    *) echo "screenshots.sh: unknown part $1" >&2; return 2 ;;
  esac
}

parts=("$@")
[ ${#parts[@]} -gt 0 ] || parts=(init log-state gauges factory shell tools)
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
for p in "${parts[@]}"; do
  t="$(title "$p")"
  bash scripts/demo.sh --part "$p" >"$tmp/$p.txt"
  node scripts/termshot.mjs "$tmp/$p.txt" "docs/assets/demo-$p.svg" --title "$t"
  echo "screenshots.sh: wrote docs/assets/demo-$p.svg" >&2
done
