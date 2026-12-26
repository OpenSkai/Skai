#!/bin/bash
# Opens a copy of the built app as Finder does and checks how it starts and ends: one icon in
# the Dock, focus, opening it again, Cmd-Q, exit status, and that nothing is left running.
# The copy has its own identity, log and recovery file. It ends after 150 seconds,
# with all it started. Leave the keyboard alone.
#   scripts/skai4-launcher.sh [folder for the copy and the log]
# SKAI_APP is another app to copy than build/Skai Pencils.app. With SKAI4_DIRECT=1 the
# launcher is run without `open`, and what needs LaunchServices is left out.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=${1:-$(mktemp -d)}; mkdir -p "$out"; out=$(cd "$out" && pwd -P)
app="$out/Skai4 Launcher Check.app"
if [ -e "$app" ]; then echo "$out was used before. Name another folder." >&2; exit 2; fi
node "$here/limit.js" $$ 150 "$app" >/dev/null 2>&1 &
cp -R "${SKAI_APP:-$here/../build/Skai Pencils.app}" "$app"
plutil -replace CFBundleIdentifier -string local.skai.pencils.skai4launcher "$app/Contents/Info.plist"
plutil -replace SkaiFolder -string "$out/data" "$app/Contents/Info.plist"
codesign --force --deep --sign - "$app" 2>/dev/null
node "$here/skai4.js" launcher "$app" "$out"
