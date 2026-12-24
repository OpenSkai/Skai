#!/bin/bash
# Builds skai3, runs every check on it, and puts every log they made in the viewer. About 90 s.
#   ./check.sh          all but the race detector and the measurements
#   ./check.sh race     the Go tests again with the race detector, about 3 min
#   ./check.sh measure  the table in README.md, about 45 s
# SKAI3_ALL=1 also bundles logs over 400 kB, which are otherwise left in logs/ to open by hand.
set -uo pipefail
cd "$(dirname "$0")"
export GOFLAGS=-mod=mod
if [ "${1:-}" = race ]; then exec go test -race -count=1 -timeout 15m .; fi
if [ "${1:-}" = measure ]; then SKAI3_MEASURE=1 exec go test -count=1 -run TestMeasure -v .; fi
rm -rf logs; mkdir -p logs/{built,accept,reserved,bundle}
bad=0
unformatted=$(gofmt -l .); [ -z "$unformatted" ] || { echo "not formatted: $unformatted"; bad=1; }
go vet . && go build -o skai3 . || exit 1
export SKAI3_BIN="$PWD/skai3"
(cd acceptance && SKAI3_LOGS="$OLDPWD/logs/accept" node --test --test-concurrency=3 ./*.test.js) > logs/accept.txt 2>&1 & accept=$!
SKAI3_LOGS="$PWD/logs/built" go test -count=1 . || bad=1
wait $accept || bad=1
SKAI3_LOGS="$PWD/logs/reserved" node --test acceptance/reserved.test.mjs > logs/reserved.txt 2>&1 || bad=1
node --test viewer/viewer.test.js > logs/viewer.txt 2>&1 || bad=1
for t in accept reserved viewer; do echo "$t: $(grep -E '^ℹ (pass|fail) ' logs/$t.txt | tr '\n' ' ')"; grep '^✖' logs/$t.txt; done
for f in logs/{built,accept,reserved}/*.log viewer/studio/*.log; do
  if [ "$(stat -f %z "$f")" -gt 400000 ] && [ -z "${SKAI3_ALL:-}" ]; then echo "not in the viewer, over 400 kB: $f"; continue; fi
  name=$(basename "$f"); case $f in logs/built/*) name=built-$name;; logs/accept/*) name=accept-$name;; esac
  cp "$f" "logs/bundle/$name"
done
node viewer/cases.js && node viewer/bundle.js logs/bundle || bad=1
exit $bad
