#!/bin/bash
# Local checks for the system module and the Studio bundle.
set -euo pipefail
cd "$(dirname "$0")/.."
bash -n install.sh
bash -n skai
bash -n build-runtime
bash -n studio/build.sh
node --test scripts/placement.test.cjs
(cd system && test -z "$(gofmt -l .)" && go vet ./... && go test -race -count=1 ./...)
./studio/build.sh
codesign --verify --deep --strict "build/Skai Pencils.app"
