#!/usr/bin/env bash
# desktop-shots.sh regenerates the flywheel desktop screenshots under docs/assets/
# (desktop-<view>.png) from the window's own preview: desktop/frontend opened in
# headless Chrome with no Wails runtime, so mock.js serves its sample factory.
# ?shot hides the "Preview data" banner; the hash deep-links a view; a *-dark view
# renders with the dark colour scheme. The preview's clock is the real one, so the
# times in the pictures change on every run.
#
#   bash scripts/desktop-shots.sh            # every view below
#   bash scripts/desktop-shots.sh home line  # only these
#
# Needs Chrome, Edge or Chromium; FLYWHEEL_BROWSER names the binary.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

browser="${FLYWHEEL_BROWSER:-}"
if [ -z "$browser" ]; then
  for b in google-chrome chromium chromium-browser microsoft-edge \
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
    "/c/Program Files/Google/Chrome/Application/chrome.exe" \
    "/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"; do
    if command -v "$b" >/dev/null 2>&1 || [ -x "$b" ]; then browser="$b"; break; fi
  done
fi
[ -n "$browser" ] || { echo "desktop-shots.sh: no Chrome, Edge or Chromium; set FLYWHEEL_BROWSER" >&2; exit 2; }

# view name -> the query and hash that open it
target() {
  case "$1" in
    home) echo "?shot" ;;
    unit) echo "?shot#unit/claim-effort" ;;
    line) echo "?shot#line" ;;
    history) echo "?shot#history/30d" ;;
    diff) echo "?shot#diff/claim-effort" ;;
    open) echo "?shot&noproject" ;;
    stage) echo "?shot#stage/QC" ;;
    live) echo "?shot#unit/long-guide" ;;
    fix) echo "?shot#unit/opencode-v2-argv" ;;
    failed) echo "?shot#unit/desktop-service" ;;
    home-dark) echo "?shot" ;;
    unit-dark) echo "?shot#unit/claim-effort" ;;
    *) echo "desktop-shots.sh: unknown view $1" >&2; return 2 ;;
  esac
}

page="$root/desktop/frontend/index.html"
if command -v cygpath >/dev/null 2>&1; then page="/$(cygpath -m "$page")"; fi

views=("$@")
[ ${#views[@]} -gt 0 ] || views=(home unit line history diff open stage live fix failed home-dark unit-dark)
for v in "${views[@]}"; do
  q="$(target "$v")"
  out="$root/docs/assets/desktop-$v.png"
  shot="$out"
  if command -v cygpath >/dev/null 2>&1; then shot="$(cygpath -w "$out")"; fi
  dark=""
  case "$v" in *-dark) dark="--force-dark-mode" ;; esac
  "$browser" --headless=new $dark --disable-gpu --hide-scrollbars --no-first-run \
    --window-size=1440,900 --force-device-scale-factor=1 --virtual-time-budget=6000 \
    --allow-file-access-from-files --screenshot="$shot" "file://$page$q" 2>/dev/null
  echo "wrote docs/assets/desktop-$v.png"
done
