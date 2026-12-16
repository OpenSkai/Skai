#!/bin/bash
# Local checks for the system module and the Studio bundle.
set -euo pipefail
cd "$(dirname "$0")/.."
bash -n install.sh
bash -n skyra
bash -n build-runtime
bash -n studio/build.sh
(cd system && test -z "$(gofmt -l .)" && go vet ./... && go test -race -count=1 ./...)
./studio/build.sh
codesign --verify --deep --strict "build/Skyra Planets.app"
