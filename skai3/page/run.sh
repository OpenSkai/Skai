#!/bin/bash
# run.sh SECONDS NAME FILES…   runs some files of the suite, two at a time, and says how it went. SKAI_INK and SKAI_RUNS as ever
cd "$(dirname "$0")" || exit 2
s=$1; n=$2; shift 2
perl guard.pl "$s" node --test --test-reporter=spec --test-concurrency=2 "${@/#/ink/}" > "out-$n.txt" 2>&1
code=$?
echo "$n: exit $code"
grep -E "^. (tests|pass|fail|duration)" "out-$n.txt"
grep -E "\([0-9]{4,}\.[0-9]+ms\)" "out-$n.txt" | sort -u
sed -n '/failing tests/,$p' "out-$n.txt" | grep -vE "^ +at " | cut -c1-600 | head -40
exit $code
