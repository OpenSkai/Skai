#!/bin/bash
set -eu
if [ -z "${DEVELOPER_DIR:-}" ] && [ -d /Applications/Xcode.app ]; then export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer; fi
cd "$(dirname "$0")"
base="${STUDIO_BUILD_DIR:-$PWD/../build}"
name="Skai Pencils"
identifier=local.skai.pencils
case "${1:-}" in
  --pencils|"") ;;
  *) echo "Usage: $0 [--pencils]" >&2; exit 2 ;;
esac
app="$base/$name.app/Contents"
mkdir -p "$app/MacOS" "$app/Resources"
deps=../ideas/continuum
if [ ! -x "$deps/node_modules/.bin/esbuild" ]; then (cd "$deps" && npm ci); fi
"$deps/node_modules/.bin/esbuild" Project/galaxy.js --bundle --minify \
  --alias:three="$deps/node_modules/three/build/three.module.js" --outfile="$app/Resources/galaxy.js"
cp Project/Galaxy.html "$app/Resources/"
cp "$deps/node_modules/three/LICENSE" "$app/Resources/Three-LICENSE.txt"
(cd Pencils && npm ci --ignore-scripts --no-audit --no-fund)
mkdir -p "$app/Resources/Pencils"
cp Pencils/node_modules/marked/lib/marked.umd.js "$app/Resources/Pencils/"
cp Pencils/node_modules/marked/LICENSE "$app/Resources/Marked-LICENSE.txt"
cp Pencils/*.html Pencils/*.js ../website/doodles.js ../website/assets/wordmark.jpg "$app/Resources/Pencils/"
(cd ../system && go build -o "$app/MacOS/skai-project" ./cmd/project)
(cd ../system && go build -o "$app/MacOS/skai-supervisor" ./cmd/supervisor)
(cd ../system && go build -o "$app/MacOS/skai-node" ./cmd/studio)
(cd ../skai3 && go build -o "$app/MacOS/skai3" .)
swift build -c release
# One file with two names: see Launcher.swift.
cp .build/release/Studio "$app/MacOS/$name"
ln -sf "$name" "$app/MacOS/Studio"
cp grants.json "$app/Resources/"
cp -R Sample "$app/Resources/"
swift Icon/make-icon.swift "$base/Studio.iconset"
iconutil -c icns "$base/Studio.iconset" -o "$app/Resources/Studio.icns"
cat > "$app/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleName</key><string>$name</string>
<key>CFBundleIdentifier</key><string>$identifier</string>
<key>CFBundleExecutable</key><string>$name</string>
<key>LSUIElement</key><true/>
<key>CFBundleIconFile</key><string>Studio</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>1</string>
<key>CFBundleShortVersionString</key><string>0.1</string>
<key>LSMinimumSystemVersion</key><string>14.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
codesign --force --deep --sign - "$base/$name.app"
clang -Os launcher.c -o "$base/skai-studio"
