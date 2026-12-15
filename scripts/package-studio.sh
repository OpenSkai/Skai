#!/bin/bash
# Package the already built app for local testing.
set -euo pipefail
cd "$(dirname "$0")/../build"
codesign --verify --deep --strict "Skyra Studio.app"
ditto -c -k --sequesterRsrc --keepParent "Skyra Studio.app" Skyra-Studio.zip
unzip -tq Skyra-Studio.zip
