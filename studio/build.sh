#!/bin/bash
set -eu
if [ -z "${DEVELOPER_DIR:-}" ] && [ -d /Applications/Xcode.app ]; then export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer; fi
cd "$(dirname "$0")"
base="${STUDIO_BUILD_DIR:-$PWD/../build}"
name="Skyra Planets"
identifier=local.skyra.planets
case "${1:-}" in
  --planets|"") ;;
  --pencils) name="Skyra Pencils"; identifier=local.skyra.pencils ;;
  *) echo "Usage: $0 [--planets|--pencils]" >&2; exit 2 ;;
esac
app="$base/$name.app/Contents"
mkdir -p "$app/MacOS" "$app/Resources"
deps=../ideas/continuum
if [ ! -x "$deps/node_modules/.bin/esbuild" ]; then (cd "$deps" && npm ci); fi
"$deps/node_modules/.bin/esbuild" Planets/galaxy.js --bundle --minify \
  --alias:three="$deps/node_modules/three/build/three.module.js" --outfile="$app/Resources/galaxy.js"
cp Planets/Galaxy.html "$app/Resources/"
cp "$deps/node_modules/three/LICENSE" "$app/Resources/Three-LICENSE.txt"
if [[ "$identifier" == local.skyra.pencils ]]; then
  (cd Pencils && npm ci --ignore-scripts --no-audit --no-fund)
  mkdir -p "$app/Resources/Pencils"
  cp Pencils/node_modules/marked/lib/marked.umd.js "$app/Resources/Pencils/"
  cp Pencils/node_modules/marked/LICENSE "$app/Resources/Marked-LICENSE.txt"
  cp Pencils/*.html Pencils/*.js "$app/Resources/Pencils/"
fi
(cd ../system && go build -o "$app/MacOS/skyra-project" ./cmd/project)
(cd ../system && go build -o "$app/MacOS/skyra-supervisor" ./cmd/supervisor)
(cd ../system && go build -o "$app/MacOS/skyra-node" ./cmd/studio)
swift build -c release
cp .build/release/Studio "$app/MacOS/Studio"
cp -R Sample "$app/Resources/"
swift Icon/make-icon.swift "$base/Studio.iconset"
iconutil -c icns "$base/Studio.iconset" -o "$app/Resources/Studio.icns"
cat > "$app/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleName</key><string>$name</string>
<key>CFBundleIdentifier</key><string>$identifier</string>
<key>CFBundleExecutable</key><string>Studio</string>
<key>CFBundleIconFile</key><string>Studio</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>1</string>
<key>CFBundleShortVersionString</key><string>0.1</string>
<key>LSMinimumSystemVersion</key><string>14.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
codesign --force --deep --sign - "$base/$name.app"
if [[ "$identifier" == local.skyra.planets ]]; then clang -Os launcher.c -o "$base/skyra-studio"; fi
