#!/bin/bash
# Local checks for the terminal client, runtime and Studio bundle.
set -euo pipefail
cd "$(dirname "$0")/.."
bash -n install.sh
bash -n skyra
bash -n scripts/package-studio.sh
bash -n studio/build.sh
go test -race -count=1 ./tui/...
go vet ./tui/...
(cd controller/apprentice/typesys-prototype && go test -race -count=1 ./... && go vet ./...)
./studio/build.sh
codesign --verify --deep --strict "build/Skyra Studio.app"
