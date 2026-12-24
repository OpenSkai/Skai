# Verification record

Base skai-2.0 at 5a2a96f6, Darwin arm64, Go 1.24.4 for first, Node 26.0.0. Commands below start at the repository root. Test concurrency limited to two packages and two Go processors. Caches were in the worktree. The original experiments and system were unchanged.

## Independent checks

The initial contract is 4b7f1e85, the post-attack contract 2b400868. The engine, checker and Studio worker used separate detached worktrees at the latter commit. I integrated their commits individually after development. The checker wrote 655 lines against the public contract. I wrote the canvas package, pipe host, viewer and additional probes. The first comparison passed. My probes cover mutable request slices, misleading character labels, distinct large numeric inputs, changes during an effect and two actors claiming one name.

```sh
export GOMAXPROCS=2 GOCACHE="$PWD/build/go-cache"
(cd first && gofmt -l . && go vet ./... &&
 SKAI_LOGS="$PWD/logs" go test -p 2 -race -count=1 -timeout=120s -v ./... &&
 node viewer/check.cjs)
for f in first/viewer/*.js studio/Pencils/{pencil,journal,sessions}.js; do node --check "$f"; done
(cd system && go test -p 2 -count=1 ./kernel/journal ./kernel/run)
git diff --check skai-2.0
```

[Race results](results/race-final.txt) include 11 acceptance tests, 14 SIGKILL subtests and four additional probes, all passed. Cost ran separately. The seeded model checks 72 operations and reopens every nine. The child process tests kill either side of writes, after sync and either side of the callback. Three subcases manually discard the unsynced batch. A separate check appends a partial line, and another damages a complete one. Loss of power and storage-controller behavior were not simulated.

The offline checker compared 471 entries from 29 valid logs with line-by-line decoding, checked forward links, duplicate loads, torn tails, missing initial records, an unresolved intent and rejected the corrupt fixture. A clean copy containing only Go files, go.mod, canvas, cmd, acceptance and probes passed go test -count=1 -p 2 ./... with identical generated journals (excluding the separate Studio run). Headless Chrome with a disposable profile loaded the viewer from file and localhost. The server listed 30 choices. I checked the incoming links on origins #14, static selection, uncertainty and corrupt input. Only explicit deps and of produce graph edges.

## Cost

```sh
mkdir -p build/cost
(cd first && SKAI_COST=1 SKAI_LOGS="$PWD/../build/cost" go test -run TestCost -v -count=1 ./probes)
```

[Raw timings](results/cost.txt) from one sequential run. Identical 32-point gestures, fixed-width IDs, current frame, new key each time. Save includes reduction, serialization, journal write, Sync and apply. Percentiles use the last 100 saves or fewer. Reopen includes file and directory sync with warm OS cache. Projection measures Snapshot, mark decoding and JSON encoding once. It excludes pipe transfer, Swift and WebKit.

| Marks | Syncs during saves | Journal bytes | Save p50 / p95 ms | Reopen ms | Projection ms |
|---:|---:|---:|---:|---:|---:|
| 10 | 10 | 126,434 | 6.91 / 13.85 | 15.93 | 16.34 |
| 100 | 100 | 1,265,902 | 6.91 / 14.62 | 65.92 | 4.74 |
| 1,000 | 1,000 | 12,670,440 | 6.18 / 12.78 | 381.86 | 49.79 |
| 2,000 | 2,000 | 25,349,440 | 6.77 / 11.66 | 732.82 | 87.97 |

There is no result cache. Observed scans the log. Key lookup uses the latest revision or binary search. Projection sorts all keys and decodes live marks. No sustained large-canvas UI benchmark was run.

## Studio

The build used installed dependencies offline. SwiftPM required running outside the nested command sandbox. This is the three-launch smoke procedure, with fresh paths to protect prior data.

```sh
export GOMAXPROCS=2 GOCACHE="$PWD/build/go-cache"
SKAI_BUILD_FIRST=1 ./studio/build.sh
app="$PWD/build/Skai Pencils.app/Contents/MacOS/Studio"
out=$(mktemp -d "$PWD/build/smoke.XXXXXX")
(
 set -e
 cd "$out"
 export HOME="$out" CFFIXED_USER_HOME="$out" SKAI_FIRST_JOURNAL="$out/ink.jsonl"
 for mode in --first-draw --first-undo --first-empty; do "$app" "$mode"; done
)
cp "$out/ink.jsonl" first/logs/studio.jsonl
out=$(mktemp -d "$PWD/build/default.XXXXXX")
(cd "$out" && unset SKAI_FIRST_JOURNAL && HOME="$out" CFFIXED_USER_HOME="$out" "$app" --smoke)
```

All three launches passed in the release app. The test delivers native NSEvents directly to the real WKWebView. Pan uses a wheel event, zoom calls the existing function and cancel uses a pointercancel event. A green size-7 stroke at 1.25× had 82 points. Release to acknowledgment was 12 ms in one successful run, animation frame gaps 8–19 ms with median 17 ms. This measures scheduled frames during the gesture, not stylus-to-display latency. The check compares the acknowledged gesture with the preview, cancels a second gesture, taps and immediately undoes it. The second launch compares the entire serialized active mark to the original before undo. The third checks empty recovery at sequence four.

I inspected WebKit snapshots. In the 3456 × 2042 captures, within x [200,960) and y [260,580), count pixels where green exceeds red by more than 50. Draw had 10,559, restore 10,578 and undo zero. Intersection over union was 0.9939. Paper texture varies. The ordinary --smoke suite passed, including editing, session switching, dividers, Markdown, stubbed agent interaction, project import, WebGL and reconstruction. No live provider or physical pen was used.

## Scope and size

Physical lines including comments and blanks, excluding tests, via wc -l. Compare the common supervisor and host role, without claiming feature parity. V6 cmd/skai had 885 lines including inside.cjs, V8 had 974 and local V9 (0d240bee) had 1,194. Here the four engine files total 625 and cmd/skai-first adds 74. The 104-line canvas package implements three reductions and a projection. V8's 387 JavaScript canvas lines also handle a broader set of layout, word and placement rules. Those versions include process management and application loading absent here. This version adds full results, explicit effects and Go callbacks. Studio changed by +272/−11 lines including its native smoke code. The viewer adds 263 lines plus 42 check lines. Counting these costs separately avoids presenting reduced scope as a pure efficiency win.
