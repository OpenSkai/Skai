#!/bin/bash
# Builds skai3 and runs every check on it, two parts at a time at most.
#   ./check.sh           all of it
#   ./check.sh race A    half of the Go tests again with the race detector; race B is the other half.
#                        Left out: what depends on time and memory, and the thousands of kills
# One line for each part: what became of it, its counts, its exit code and its seconds, and under it what failed.
# Only "ok" is good: it ended by itself with 0, in time, and said of at least one test that it passed.
# Output, logs and runs are in logs/<when>/<part>/, a new folder each time, and logs/last leads to the newest.
# Nothing is ever deleted here: old folders are yours to delete. Ends with 1 if any part is not ok.
# For another go: GO=/path/to/go. Every limit times N, on a slow or busy machine: SLOW=N.
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd) || exit 1
root=$(dirname "$here")
logs=$here/logs/$(date +%Y%m%d-%H%M%S)-$$
cd "$here" || exit 1
usage() { echo "usage: check.sh [race A|B]" >&2; exit 2; }
half=
case ${1:-} in
'') [ $# = 0 ] || usage; parts='build format vet v1 go-1 go-2 accept reserved viewer page tests' ;;
race) half=${2:-A}; [ $# -le 2 ] || usage; case $half in A | B) ;; *) usage ;; esac; parts="race-build race-$half" ;;
*) usage ;;
esac
export GOFLAGS=-mod=mod

# --- a time limit
# All processes under these, the nearest first.
under() {
	local level=$* next p
	while [ -n "$level" ]; do
		next=
		for p in $level; do next="$next $(pgrep -P "$p" | tr '\n' ' ')"; done
		level=$(echo $next)
		[ -z "$level" ] || echo "$level"
	done
}
# Ends this process and all it started: first politely, so that a test can clear up, and two seconds later for good.
# A process of ours may lead a group of its own, in which there can be some whose parent is gone already.
finish() {
	local all p i
	all="$1 $(under "$1" | tr '\n' ' ')"
	kill -TERM $all 2>/dev/null
	for i in 1 2 3 4 5 6 7 8; do
		sleep 0.25
		kill -0 $all 2>/dev/null || break
	done
	for p in $all; do
		kill -KILL -- "-$p" 2>/dev/null
		kill -KILL "$p" 2>/dev/null
	done
}
running=
trap '[ -z "$running" ] || for p in $running; do finish "$p"; done; echo "stopped: nothing here is a result" >&2; exit 1' INT TERM HUP

# --- parts
# limited PART SECONDS COMMAND…: runs it with its output in PART/out.txt there, and writes down how it ended.
# While there is no file "ended", the part has not run.
limited() {
	local part=$1 most=$(($2 * ${SLOW:-1})) child code late= began=$SECONDS
	shift 2
	"$@" >"$logs/$part/out.txt" 2>&1 </dev/null &
	child=$!
	trap 'finish "$child"; exit 1' TERM
	while kill -0 "$child" 2>/dev/null; do
		if [ $((SECONDS - began)) -ge "$most" ]; then
			late=late
			finish "$child"
			break
		fi
		sleep 0.2
	done
	wait "$child" 2>/dev/null
	code=$?
	echo "$code $((SECONDS - began)) $most $late" >"$logs/$part/ended"
}
# skip PART WHY
skip() { echo "$2" >"$logs/$1/skipped"; }
# together 'PART SECONDS COMMAND…' ['PART SECONDS COMMAND…']: one or two at the same time.
together() {
	local p
	running=
	for p in "$@"; do
		limited $p &
		running="$running $!"
	done
	wait $running 2>/dev/null
	running=
}
ended_well() { [ -f "$logs/$1/ended" ] && read -r code _ _ late <"$logs/$1/ended" && [ "$code" = 0 ] && [ -z "$late" ]; }

# The sum of what node says (as TAP, or as text for people), or of the lines of go.
count() { # PART pass|fail|skip
	local file=$logs/$1/out.txt
	case $1 in
	go-* | race-[AB]) case $2 in pass) grep -c '^--- PASS' "$file" ;; fail) grep -c '^--- FAIL' "$file" ;; skip) grep -c '^--- SKIP' "$file" ;; esac ;;
	*) case $2 in pass) set -- 'pass' ;; fail) set -- 'fail|cancelled' ;; skip) set -- 'skipped|todo' ;; esac
		sed -E $'s/\x1b\\[[0-9;]*m//g' "$file" | awk -v want="^($1)\$" '($1 == "#" || $1 == "ℹ") && $2 ~ want && $3 ~ /^[0-9]+$/ && NF == 3 { n += $3 } END { print n + 0 }' ;;
	esac
}
# Node counts a file in which there is no test as one test that passed, named after the file.
empty() { grep -E '^ok [0-9]+ - .*\.test\.[cm]?js *$' "$logs/$1/out.txt" 2>/dev/null; }
what_failed() {
	local file=$logs/$1/out.txt
	case $1 in
	go-* | race-[AB])
		grep -E '^ *--- FAIL|^panic|^FAIL|WARNING: DATA RACE' "$file" | sort -u | head -40
		grep -E -A6 '^ *[a-z0-9_]+_test\.go:' "$file" | head -60
		;;
	build | format | vet | v1 | race-build) head -40 "$file" ;;
	*) empty "$1"; if grep -qE '^ *(not ok|✖)' "$file"; then grep -E '^ *(not ok|✖)' "$file" | sort -u | head -40; else tail -15 "$file"; fi ;;
	esac | cut -c1-400 | sed 's/^/    /'
}
# One line for each part that there should be, whether it ran or not.
report() {
	local part code took most late counts state bad=0 pass fail skipped bare
	for part in $parts; do
		counts= state=
		if [ -f "$logs/$part/ended" ]; then
			read -r code took most late <"$logs/$part/ended"
			[ "$code" = 0 ] && state=ok || state=FAILED
			case $part in
			build | format | vet | v1 | race-build) ;;
			*)
				pass=$(count "$part" pass) fail=$(count "$part" fail) skipped=$(count "$part" skip)
				counts="$pass passed, $fail failed, $skipped skipped, "
				[ "$fail" = 0 ] || state=FAILED
				bare=$(empty "$part" | wc -l | tr -d ' ')
				if [ "$bare" != 0 ]; then
					counts="$counts$bare of them a whole file that names no tests, "
					# A script that only exits is fine among the page builder's own; in the others nothing of it ran.
					case $part in accept | reserved | viewer) state=FAILED ;; esac
				fi
				if [ "$state" = ok ] && [ "$pass" = 0 ]; then state=FAILED counts="no test said that it passed, "; fi
				;;
			esac
			[ -z "$late" ] || { state='TOO LATE' counts="${counts}ended after its limit of $most s, "; }
			printf '%-11s %-8s %sexit %s, %s s\n' "$part" "$state" "$counts" "$code" "$took"
			[ "$state" = ok ] || { bad=1; what_failed "$part"; echo "    all of it: $logs/$part/out.txt"; }
		else
			bad=1
			printf '%-11s %-8s %s\n' "$part" 'NOT RUN' "$(cat "$logs/$part/skipped" 2>/dev/null || echo 'it did not come to an end')"
		fi
	done
	return $bad
}

# --- go
# The go on the path, or else the toolchain that go.mod asks for, out of the module cache.
go=${GO:-go}
if ! "$go" version >/dev/null 2>&1; then
	wants=$(sed -n 's/^go //p' go.mod)
	for g in "${GOMODCACHE:-$HOME/go/pkg/mod}/golang.org/toolchain@v0.0.1-go$wants".*/bin/go; do [ ! -x "$g" ] || { go=$g && export GOTOOLCHAIN=local; break; }; done
fi

build() { "$go" build -o "$logs/build/skai3" . && "$go" test -c -o "$logs/build/skai3.test" . && cp "$logs/build/skai3" "$here/skai3.new" && mv -f "$here/skai3.new" "$here/skai3"; }
format() {
	local gofmt list
	gofmt=$("$go" env GOROOT)/bin/gofmt
	list=$("$gofmt" -l .) || return 1
	[ -z "$list" ] || { echo "not formatted:"; echo "$list"; return 1; }
}
vet() { "$go" vet . && (cd v1 && "$go" vet .); }
# The frozen version reads its own logs, and this one does not.
v1() {
	local d=$logs/v1
	(cd v1 && "$go" build -o "$d/skai3-v1" .) || return 1
	printf '{"id":"a","op":"look","by":"human","core":"canvas"}\n' | "$d/skai3-v1" -log "$d/old.log" >"$d/answer" || return 1
	[ -s "$d/answer" ] && "$d/skai3-v1" verify "$d/old.log" || return 1
	cp "$d/old.log" "$d/before"
	if "$here/skai3" -log "$d/old.log" </dev/null; then echo "a log of version 1 was opened"; return 1; fi
	cmp "$d/before" "$d/old.log"
}
# gotest PART ARGUMENTS…: its own limit is before ours, for it says where it was.
gotest() {
	local part=$1 bin=$logs/build/skai3.test
	shift
	case $part in race-*) bin=$logs/race-build/skai3.race ;; esac
	SKAI3_RUNS="$logs/$part/runs.jsonl" SKAI3_LOGS="$logs/$part" "$bin" -test.timeout "$((170 * ${SLOW:-1}))s" -test.v "$@"
}
race_build() { "$go" test -race -c -o "$logs/race-build/skai3.race" .; }

# --- node
nodetest() { # PART FILES…, with its logs and runs in its own folder
	local part=$1
	shift
	SKAI3_BIN="$here/skai3" SKAI3_LOGS="${LOGS_FOR:-$logs/$part/logs}" SKAI_RUNS="$logs/$part/runs.jsonl" node --test --test-concurrency="${AT_ONCE:-1}" --test-reporter=tap "$@"
}
accept() { AT_ONCE=2 nodetest accept "$here"/acceptance/*.test.js; }
reserved() { nodetest reserved "$here/acceptance/reserved.test.mjs"; }
# The logs that the suite left are what it is tried on.
viewer() { LOGS_FOR="$logs/accept/logs" nodetest viewer "$here/viewer/viewer.test.js"; }
page() { SKAI_INK="$root/studio/Pencils/ink.js" AT_ONCE=2 nodetest page "$here"/page/ink/*.test.js; }
# Without a supervisor the page is compared with the one from before this work, out of git.
tests() {
	mkdir -p "$logs/tests/before" && git -C "$root" archive 575ea4f6 studio/Pencils | tar -x -C "$logs/tests/before" || return 1
	cd "$root" && PENCILS_BEFORE="$logs/tests/before/studio/Pencils" nodetest tests "$root"/tests/*.test.js
}

# --- all of it
for part in $parts; do
	mkdir -p "$logs/$part/logs" || exit 1
done
ln -sfn "$(basename "$logs")" "$here/logs/last"
slow='S13|S14|S28|Torn|TimeOf|Memory'
if [ -n "$half" ]; then
	out='S13|S14|S16|S28|Torn|Survives|TimeOf|Memory|Inconclusive|AtRandom'
	some='S0|S1|Canvas|Asked|Host|State|Start|S3|Studio|Who|Last|Busy|Limit|Before'
	together 'race-build 300 race_build'
	if ! ended_well race-build; then
		skip "race-$half" 'it was not built'
	elif [ "$half" = A ]; then
		together "race-A 180 gotest race-A -test.run $some -test.skip $out"
	else
		together "race-B 180 gotest race-B -test.skip $out|$some"
	fi
	report
	exit
fi

together 'build 300 build'
together 'format 60 format' 'vet 180 vet'
if ended_well build; then
	together 'v1 180 v1'
	together "go-1 180 gotest go-1 -test.run $slow" "go-2 180 gotest go-2 -test.skip $slow"
	# The suite runs two files at a time itself, and measures how long some things take: nothing beside it.
	together 'accept 420 accept'
	if ls "$logs"/accept/logs/*.log >/dev/null 2>&1; then
		together 'reserved 90 reserved' 'viewer 120 viewer'
	else
		skip viewer 'the suite left no logs to try it on'
		together 'reserved 90 reserved'
	fi
	if [ ! -f "$root/studio/Pencils/ink.js" ]; then
		skip page "there is no $root/studio/Pencils/ink.js"
		together 'tests 180 tests'
	else
		together 'page 300 page' 'tests 180 tests'
	fi
else
	for part in v1 go-1 go-2 accept reserved viewer page tests; do skip $part 'skai3 was not built'; done
fi
report
exit
