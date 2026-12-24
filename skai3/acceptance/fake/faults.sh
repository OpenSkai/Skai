#!/bin/bash
# faults.sh BIN: runs the suite on the fake with each deliberate fault, and lists the checks that fail.
cd "$(dirname "$0")/.."
faults=${FAULTS:-undo-any undo-left race-presence retry-reruns no-sync-before-command partial-publish short-output answer-before-sync numbers rounds slow-blocks no-put-recheck one-read any-name any-actor any-frame always-shown frame-now id-reuse shared-state stroke-grows order-by-put order-forgets mine-forgets no-lock no-cut opens-damage verify-blind prints}
for f in $faults; do
  out=$(FAKE_FAULT=$f SKAI3_BIN=$1 SKAI3_REQUEST_MS=4000 SKAI3_RANDOM=120 SKAI3_SEEDS=1 node --test --test-concurrency=4 --test-reporter=tap ${FILES:-*.test.js} 2>&1)
  echo "$f: $(grep -E '^ *not ok .*\[' <<<"$out" | sed -E 's/.*\[([a-z0-9-]+)\].*/\1/' | sort -u | tr '\n' ' ')"
done
