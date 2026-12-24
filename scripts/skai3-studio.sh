#!/bin/bash
# One stroke through the real app: draw, close, reopen, undo, reopen. Works on a copy of the built
# app with its own identity and log, so it does not touch anybody's drawings.
#   scripts/skai3-studio.sh [folder for pictures, marks and the log]
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-$(mktemp -d)}; mkdir -p "$out"; out=$(cd "$out" && pwd)
app="$out/Skai3 Check.app"; log="$out/studio-strokes.log"
rm -rf "$app"; rm -f "$log"
cp -R "build/Skai Pencils.app" "$app"
plutil -replace CFBundleIdentifier -string local.skai.pencils.skai3check "$app/Contents/Info.plist"
codesign --force --deep --sign - "$app" 2>/dev/null
for stage in draw reopen undo undone; do
  "$app/Contents/MacOS/Studio" -Skai3 YES -Skai3Log "$log" -Skai3Check $stage -Skai3Out "$out"
  while pgrep -f "$app/Contents/MacOS/skai3 " >/dev/null; do sleep .05; done
done
cmp "$out/draw.marks.json" "$out/reopen.marks.json" && cmp "$out/draw.canvas.png" "$out/reopen.canvas.png"
cmp "$out/undo.marks.json" "$out/undone.marks.json" && cmp "$out/undo.canvas.png" "$out/undone.canvas.png"
"$app/Contents/MacOS/skai3" verify "$log"
rm -rf "$app"
echo "The same marks and the same pixels after reopening. See $out"
