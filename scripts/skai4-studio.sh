#!/bin/bash
# STUDIO.md's situations in the real window, with real mouse events: draw, reopen, undo, kill
# the supervisor, kill Studio and its page, quit while a stroke is on its way. Compares marks
# and pixels, and prints milliseconds. Works on a copy of the built app with its own identity,
# log and recovery file, so it does not touch anybody's drawings. It ends after 150 seconds,
# with all it started. Leave the mouse alone.
#   scripts/skai4-studio.sh [folder for the copy, pictures, marks and the log]
# SKAI_APP is another app to copy than build/Skai Pencils.app.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=${1:-$(mktemp -d)}; mkdir -p "$out"; out=$(cd "$out" && pwd -P)
app="$out/Skai4 Studio Check.app"
if [ -e "$app" ]; then echo "$out was used before. Name another folder." >&2; exit 2; fi
node "$here/limit.js" $$ 150 "$app" >/dev/null 2>&1 &
cp -R "${SKAI_APP:-$here/../build/Skai Pencils.app}" "$app"
plutil -replace CFBundleIdentifier -string local.skai.pencils.skai4studio "$app/Contents/Info.plist"
plutil -replace SkaiFolder -string "$out/data" "$app/Contents/Info.plist"
codesign --force --deep --sign - "$app" 2>/dev/null
node "$here/skai4.js" studio "$app" "$out"
