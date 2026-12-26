#!/bin/bash
# Compiles and runs tests/recoveryTest.swift. Appends to runs.jsonl.
set -eu
cd "$(dirname "$0")/.."
node scripts/limit.js $$ 90 >/dev/null 2>&1 &
D=/Applications/Xcode.app/Contents/Developer
work=$(mktemp -d "$TMPDIR/recovery.XXXXXX")
HOME=$TMPDIR "$D/Toolchains/XcodeDefault.xctoolchain/usr/bin/swiftc" -swift-version 5 -parse-as-library \
  -target arm64-apple-macosx14.0 -sdk "$D/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk" \
  -module-cache-path "$TMPDIR/mc" studio/Sources/Studio/Recovery.swift tests/recoveryTest.swift -o "$work/test"
"$work/test" "$PWD/runs.jsonl" "$work"
