#!/usr/bin/env bash
# package-macos.sh VERSION OUTDIR — builds flywheel.app (universal: arm64 + x86_64,
# with the flywheel CLI beside the window binary) and flywheel-desktop-VERSION.dmg.
# Runs on macOS only (cgo, lipo, iconutil, hdiutil). The app is ad-hoc signed, not
# notarised: the first launch needs right-click > Open (see docs/desktop.md).
set -euo pipefail
version="${1:?version}"; out="${2:?outdir}"
root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
export CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=11.0
export CGO_CFLAGS="-mmacosx-version-min=11.0" CGO_LDFLAGS="-mmacosx-version-min=11.0"

for arch in arm64 amd64; do
  (cd "$root/desktop" && GOARCH=$arch go build -tags production -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "$work/flywheel-desktop-$arch" .)
  (cd "$root" && GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=v$version" \
    -o "$work/flywheel-$arch" ./cmd/flywheel)
done

app="$work/flywheel.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create -output "$app/Contents/MacOS/flywheel-desktop" "$work/flywheel-desktop-arm64" "$work/flywheel-desktop-amd64"
lipo -create -output "$app/Contents/MacOS/flywheel" "$work/flywheel-arm64" "$work/flywheel-amd64"
sed "s/@VERSION@/$version/g" "$root/desktop/build/darwin/Info.plist" > "$app/Contents/Info.plist"

iconset="$work/flywheel.iconset"; mkdir -p "$iconset"
src="$root/desktop/build/appicon.png"
for s in 16 32 128 256 512; do
  sips -z $s $s "$src" --out "$iconset/icon_${s}x${s}.png" >/dev/null
  sips -z $((s*2)) $((s*2)) "$src" --out "$iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$app/Contents/Resources/flywheel.icns"

codesign --force --deep --sign - "$app"
codesign --verify --deep --strict "$app"
lipo -archs "$app/Contents/MacOS/flywheel-desktop"

stage="$work/dmg"; mkdir -p "$stage" "$out"
cp -R "$app" "$stage/"
ln -s /Applications "$stage/Applications"
dmg="$out/flywheel-desktop-$version-macos-universal.dmg"
hdiutil create -volname "flywheel" -srcfolder "$stage" -ov -format UDZO "$dmg" >/dev/null
hdiutil verify "$dmg" >/dev/null
(cd "$out" && shasum -a 256 "$(basename "$dmg")" > "$(basename "$dmg").sha256")
echo "$dmg"
