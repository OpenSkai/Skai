#!/bin/bash
set -eu
cd "$(dirname "$0")"
base=$(mktemp -d /private/tmp/SkaiGate.XXXXXXXX)
tag=${base##*.}
name="Skai Gate $tag"
app="$base/$name.app"
bin="$app/Contents/MacOS"
mkdir -p "$bin"
if [ -d /Applications/Xcode.app ]; then export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer; fi
(cd ../../skai3 && CGO_ENABLED=1 go build -ldflags "-X main.diagnosticPath=$base/lifecycle.log" -o "$bin/Skai" .)
swiftc -module-cache-path "$base/modules" *.swift -o "$bin/Studio"
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleName</key><string>$name</string>
<key>CFBundleIdentifier</key><string>local.skai.gate.$tag</string>
<key>CFBundleExecutable</key><string>Skai</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>1</string>
<key>LSUIElement</key><true/>
<key>LSMinimumSystemVersion</key><string>14.0</string>
</dict></plist>
PLIST
plutil -lint "$app/Contents/Info.plist"
codesign --force --sign - "$bin/Studio"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
echo "$app"
