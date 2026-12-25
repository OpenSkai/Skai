# Claude and Codex: two builds of `plan.md`

25 December 2026. Based on the code, the notes and runs of copies in `tmp/compare`. `claude` and `codex` were not changed, and no window was opened.

## Verdict

**Continue from `claude`, and port a short list of things from `codex`.** Claude's build covers steps 0 to 7 and works inside the real Studio. Codex's covers steps 0 to 5, as its table says, and those steps hold up. But its Studio is a small separate app, so more than steps 6 and 7 is missing.

Codex is stricter about what it accepts and better at recovering from a lost view. Those are its best parts, and most can be moved over.

## Coverage

| Step | Claude | Codex |
|---|---|---|
| 0: contract | Done: `SPEC.md`, `STUDIO.md` | Done: `V2.md`, with better failure tables |
| 0.5: packaged launch | Done, scripted check | Done, checked by hand |
| 1: supervisor, sessions, receipts | Done | Done, with one actor and one core per start |
| 2: worker | Done | Done |
| 3: authority | Done | Done |
| 4: scenes, `seen`, undo | Done, with one departure (weakness 1) | Done |
| 5: recovery | Done | Done with full looks |
| 6: patches, push, coalescing | Done | Not done. Updates are coalesced, but every view is a full look |
| 7: viewer, measurements | Done, without Codex's architecture view | Not done. The viewer still reads only v1 logs |

## What I ran

| Check | Claude | Codex |
|---|---|---|
| Main script, `check.sh` | 10 of 11 parts passed at first. The last needs git history, which this folder lacks. It passed when I gave it Codex's untouched copy of the old page | Passed: Go tests, 72 acceptance, 11 reserved, 19 viewer |
| Counts | 89 Go tests (3 more skipped on purpose), 147 acceptance, 11 reserved, 28 viewer, 302 page | See above |
| Other | | Launcher tests and all three headless Studio tests passed |

Not run: anything with a window, the race detector, or Claude's own benchmark. For those I only have each side's notes. Claude's saved output shows its window check passing 29 of 29 and its launcher check 17 of 17 by its own count.

### Speed at 2,000 strokes

I sent the same 60-point strokes to both engines: 100 strokes per run, two runs each, in opposite order. The Mac was moderately busy. Both runs are shown.

| | Claude | Codex | Plan's target |
|---|---|---|---|
| Stroke to saved answer, median | 5.6 and 5.8 ms | 10.9 and 10.0 ms | under 10 ms |
| The same, 95th percentile | 8.0 and 10.8 ms | 15.5 and 14.3 ms | |
| Stroke to new view received, median | 5.6 and 5.9 ms | 12.2 and 10.9 ms | |
| Size of that view | 1.2 kB | 2.1 MB | |
| Log growth per stroke | 3.1 kB | 3.1 kB | under 4.5 kB |
| Log entries per stroke | 1 | 1 | 1 sync |

This stops when the view reaches the test program. It leaves out drawing it, and Codex's page would also have to decode 2.1 MB per stroke. Codex's cost grows with the drawing, because the full view is built before the stroke is committed. Step 6 is meant to fix that.

## Claude

### Strengths

1. **It is the real product.** The actual Studio page draws through the supervisor, and `studio/build.sh` packages it.
2. **Patches work.** A stroke sends about 1 kB instead of the whole drawing. Tests compare a following page with full looks across random histories of three actors.
3. **Several actors at once.** Studio and other sessions share one supervisor, so an AI can draw while a person does.
4. **The page's rules are in one file, `ink.js`, with no window or clock.** That is why 302 tests can cover so many orders of events.
5. **One kind of record.** Sessions, views, receipts and permissions are all crossings, as in the original model. The engine is also smaller: 4,160 lines of Go against 5,170, without tests.
6. **The worker is better separated.** It gets an empty environment. Codex's worker inherits everything in the supervisor's.
7. **Honest notes.** `SEAMS.md` lists its own faults and departures from the plan.

### Weaknesses

1. **Pending requests are not fully checked.** A scene may name a pending request that never reached the log. The plan wanted those references validated. Claude admits this.
2. **Repeated JSON keys are accepted.** I sent a stroke with `size` twice and it was saved without complaint. Codex refused it.
3. **A lost receipt has no timed recovery.** If the page never reports a view as installed, the supervisor does not resend it or report a stall. It waits for an act, a report or a new look.
4. **A hung Studio is barely visible.** It goes to the log and stderr. Codex shows a macOS alert.
5. **Four crashes end the app, however far apart.** The restart count never resets. Codex has the same limit.
6. **Commands have no time limit**, and quitting waits for them. Codex stops waiting after five seconds.
7. **Opening is slower than in version 3**: 262 ms against 197 ms at 2,000 strokes, by its own measurements.
8. **The final review is unfinished.** `LEARNED.md` says an independent reader's findings are not included.

## Codex

### Strengths

1. **Strict input.** It refuses repeated keys, unknown fields in a request, deep nesting and pending requests it cannot trace.
2. **Careful delivery.** An unconfirmed view is resent after two seconds, replaced by a fresh full look after four, then reported as stalled. A late receipt recovers it.
3. **Strong recovery file.** It has a checksum and a lock, and its requests are checked before replay. A damaged or conflicting file pauses drawing and is kept. Claude's has no checksum or lock.
4. **Recovery is tested with the compiled Studio child and real processes**, including failed writes, syncs and renames.
5. **More is checked on opening.** It recomputes `put`, `read` and `seen` results and rejects a log that disagrees. Claude leaves more of this to `verify`.
6. **More editing commands in its app**: redo, erase last and combine last two.
7. **Clear contract.** `V2.md` pairs each record with a counterexample and each crash point with an outcome.

### Weaknesses

1. **It is not in the real Studio.** The new work is an 864-line stand-in in `studio/Launcher`. The real Studio still has the old bridge, which starts the engine itself and uses v1 logs.
2. **A large drawing can become impossible to open.** I drew 60 long strokes, 36.5 MB in all. Every one was accepted and saved. On reopening, the supervisor exited with `invalid full delivery 1 (34698331 bytes)`. A view may be at most 32 MiB, and `V2.md` says a change that would exceed this must be refused before it is saved. That check is missing. The log is intact and passes `verify`. Claude reopened the same drawing. At the size of my test strokes, I estimate the limit is near 32,000 strokes.
3. **Every stroke sends the whole drawing**, so it slows down as the drawing grows and is already at or over the 10 ms target at 2,000 strokes.
4. **One actor and one core per start.** A person and an AI cannot work together live.
5. **`check.sh` misses much of the new work.** Its 72 acceptance and 11 reserved checks test the v1 path. New behavior is in the Go tests, but the launcher tests and three Python tests must be run separately.
6. **The v2 log cannot be inspected in the viewer.**
7. **Two ways to record things.** It adds separate records beside crossings and still carries the v1 engine in the same code, which helps explain its size.

## About equal

- Both commit an ordinary stroke in one log entry and never rerun an interrupted command.
- Both stop a core that uses too much time, memory or output, and the next stroke works.
- Both check editing rights by place and allow undoing your own edit after a grant is removed.
- Both can lose a stroke if both processes are killed before it is saved. The plan accepts that.
- Neither tested real power loss, a real pen or a real AI.

## What to do next

Port to `claude`, in this order:

1. Refuse repeated JSON keys.
2. Resend, replace and then report a view that is never confirmed.
3. Check pending references, or change the plan to allow unknown ones.
4. Add a checksum and lock to the recovery file.
5. Show an alert when Studio hangs.
6. Let the crash limit reset after a quiet period, and limit how long quitting waits for commands. The first is in neither build.

If you continue `codex` instead, fix the 32 MiB problem first. Then do step 6, move the work into the real Studio, and allow several actors.

## Limits of this comparison

- Claude's build is further along, so some differences are only unfinished work. Codex's weaknesses 3 and 6 belong to steps it had not reached. The others do not.
- I am a Claude model comparing Claude's work with Codex's. The test results and the reopening failure can be reproduced with `tmp/compare/bench.py`. The ranking is my judgment.
