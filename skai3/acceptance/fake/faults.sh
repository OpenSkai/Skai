#!/bin/bash
# faults.sh BIN [FAULT…]: runs the checks that concern each deliberate fault on the fake with that fault, and lists those that fail.
# Two files at a time at most. All faults take some minutes: name a few at a time.
cd "$(dirname "$0")/.."; bin=$1; shift
files() { case $1 in
  undo-any|undo-left|no-race|no-seen|any-name|order-by-put|order-forgets) echo canvas grants handles cores random;;
  any-held|no-put-recheck|one-read|shared-state|seen-is-now|rounds|numbers) echo cores commands handles;;
  no-edit-grant|any-actor|new-identity) echo grants views commands;;
  mine-forgets|patch-forgets-empty) echo views random canvas;;
  report-twice|view-each-act|sync-each-report|view-unsynced|any-view|any-scene) echo views kill-studio;;
  stroke-grows) echo size;;
  short-output|id-reuse) echo views handles canvas verify;;
  partial-publish|answer-before-sync) echo kill handles commands;;
  no-sync-before-command|slow-blocks|retry-reruns) echo commands kill-command;;
  no-lock|no-cut|opens-damage) echo damage kill;;
  verify-blind) echo verify;;
  view-first) echo views kill-studio random;;
  guesses-id) echo handles;;
  never-busy|busy-late|stays-busy|takes-ahead|no-budget|failed-not-stopped) echo limits;;
  silent-is-death|never-back) echo silent;;
  *) echo studio;; esac; }
all="undo-any undo-left no-race no-seen any-name order-by-put order-forgets any-held no-put-recheck one-read shared-state seen-is-now rounds numbers no-edit-grant any-actor new-identity mine-forgets patch-forgets-empty report-twice view-each-act sync-each-report view-unsynced any-view any-scene stroke-grows short-output id-reuse partial-publish answer-before-sync no-sync-before-command slow-blocks retry-reruns no-lock no-cut opens-damage verify-blind view-first guesses-id never-busy busy-late stays-busy takes-ahead no-budget failed-not-stopped silent-is-death never-back reads-on no-disconnected never-kills signal-is-exit starts-more unrun-is-exit no-supervised supervised-once supervised-alone supervised-all"
for f in ${@:-$all}; do
  out=$(FAKE_FAULT=$f SKAI3_BIN=$bin SKAI3_REQUEST_MS=4000 SKAI3_RANDOM=120 SKAI3_SEEDS=1 node --test --test-concurrency=2 --test-reporter=tap $(files $f | xargs -n1 printf '%s.test.js ') 2>&1)
  echo "$f: $(grep -E '^ *not ok .*\[' <<<"$out" | sed -E 's/.*\[([a-z0-9-]+)\].*/\1/' | sort -u | tr '\n' ' ')"
done
