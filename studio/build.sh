#!/bin/bash
set -eu
if [ -z "${DEVELOPER_DIR:-}" ] && [ -d /Applications/Xcode.app ]; then export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer; fi
cd "$(dirname "$0")"
base="$PWD/../build"
app="$base/Skyra Studio.app/Contents"
mkdir -p "$app/MacOS/Legacy" "$app/Resources"
(cd ../system && go build -o "$app/MacOS/skyra-project" ./cmd/project)
(cd ../controller/apprentice/typesys-prototype && go build -o "$app/MacOS/Legacy/skyra-supervisor" ./experiment/91-runtime-supervisor)
(cd ../controller/apprentice/typesys-prototype && go build -o "$app/MacOS/Legacy/skyra-node" ./experiment/studio)
(cd ../system && go build -o "$app/MacOS/skyra-boot" ./cmd/boot)
(cd ../controller/apprentice/typesys-prototype && go build -o "$app/MacOS/skyra-capabilities" ./experiment/capabilities/cmd/skyra-capabilities)
"$app/MacOS/skyra-capabilities" > "$app/Resources/capabilities.json"
cp "$app/MacOS/skyra-capabilities" "$app/MacOS/Legacy/skyra-capabilities"
(cd ../system && go build -o "$app/MacOS/skyra-supervisor" ./cmd/supervisor)
(cd ../system && go build -o "$app/MacOS/skyra-node" ./cmd/studio)
swift build -c release
cp .build/release/Studio "$app/MacOS/Studio"
cp ../controller/apprentice/typesys-prototype/experiment/80-plan-from-spec/planner.yaml "$app/Resources/"
cp -R Sample "$app/Resources/"
swift Icon/make-icon.swift "$base/Studio.iconset"
iconutil -c icns "$base/Studio.iconset" -o "$app/Resources/Studio.icns"
cat > "$app/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Skyra Studio</string>
<key>CFBundleIdentifier</key><string>local.skyra.studio</string>
<key>CFBundleExecutable</key><string>Studio</string>
<key>CFBundleIconFile</key><string>Studio</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>1</string>
<key>CFBundleShortVersionString</key><string>0.1</string>
<key>LSMinimumSystemVersion</key><string>14.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
codesign --force --deep --sign - "$base/Skyra Studio.app"
cp "$app/MacOS/skyra-boot" "$base/skyra-boot"
clang -Os launcher.c -o "$base/skyra-studio"
