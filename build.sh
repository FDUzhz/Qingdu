#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
out="${QD_OUTPUT:-dist}"
app="$out/轻渡.app"
tmp="$(mktemp -d)"
export GOCACHE="${GOCACHE:-${TMPDIR:-/private/tmp}/qingdu-go-cache}"
export MACOSX_DEPLOYMENT_TARGET=14.0
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$tmp/AppIcon.iconset"
cp packaging/Info.plist "$app/Contents/"
swift -module-cache-path "$GOCACHE/swift" packaging/icon.swift "$tmp/AppIcon.iconset" "$app/Contents/Resources/AppIcon.icns" "$out/Qingdu.ico"
cp "$app/Contents/Resources/AppIcon.icns" "$out/Qingdu.icns"
cp "$tmp/AppIcon.iconset/icon_512x512@2x.png" "$out/Qingdu.png"
cp "$tmp/AppIcon.iconset/icon_128x128.png" "$out/Qingdu-preview.png"
(cd "$tmp/AppIcon.iconset" && xcrun clang -target x86_64-pc-windows-msvc -c icons.s -o icons.syso)
# Only the Windows build includes the PE icon resources.
cp "$tmp/AppIcon.iconset/icons.syso" qdicon_windows_amd64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o "$out/Qingdu.exe" .
mv qdicon_windows_amd64.syso "$tmp/"
cp "$out/Qingdu.exe" "$app/Contents/Resources/Qingdu.exe"
go build -trimpath -ldflags="-s -w" -o "$app/Contents/MacOS/Qingdu" .
codesign --force --sign "${QD_SIGN_IDENTITY:--}" --identifier local.qingdu.bridge "$app"
codesign --verify --deep --strict "$app"
ditto -c -k --keepParent --norsrc "$app" "$out/Qingdu-Mac.zip"
(cd "$out" && shasum -a 256 Qingdu.exe Qingdu-Mac.zip > SHA256SUMS.txt)
