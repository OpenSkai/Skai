# What building this showed

Written by the orchestrator. Four workers, none shown the others' work: one attacked the spec with a
model before anything was built, one built, one wrote 72 checks against a fake of its own, one
made the viewer. Eleven more situations were kept from all of them until the build was done.

## Measured

This laptop, macOS 15.6, `./check.sh measure`, one run of 200 acts each. The sync is Go's
`File.Sync`, which on macOS asks the drive to flush.

| Strokes there | One more, 60 points: median, p99 | 500 points: median, p99 | Syncs | Bytes, 60 points | Open | Look | Look's answer | `verify`, with 400 more |
|---|---|---|---|---|---|---|---|---|
| 10 | 5.0, 8.9 ms | 4.9, 9.2 ms | 1 | 3,099 | 10 ms | 4 ms | small | 180 ms |
| 500 | 5.0, 13.5 | 5.8, 9.4 | 1 | 3,109 | 48 | 7 | 0.8 MB | 260 |
| 2,000 | 4.9, 9.2 | 5.8, 10.1 | 1 | 3,110 | 175 | 14 | 3.1 MB | 455 |
| 5,000 | 5.0, 10.2 | 5.8, 10.3 | 1 | 3,119 | 432 | 27 | 7.7 MB | 870 |

- A sync alone: 4.9 ms median, 16.3 p99. **A stroke costs one sync and almost nothing else**, however
  many there are. An earlier run, on a busier machine, had the sync at 8.7 ms and strokes at 9 to 16.
- A stroke of 500 points saves 13.7 kB. The relations around a stroke are about 1.6 kB of any one.
- Opening is linear in history, about 85 µs a stroke, and runs no core.
- The history above 500 strokes was built with sync off and then opened with sync on.
- **Studio's real window**, 24 strokes with real mouse events: pen up to saved 6 ms median, 12 at
  most. While drawing, frames came every 17 ms, 18 at p95, 27 at most, on a 60 Hz screen. After
  closing and opening, the marks are the same bytes and the canvas the same pixels, before and
  after two undos.
- The longest mark that fits in a core's million steps has about 22,000 points.
- A core that doubles a list 22 times, some dozens of steps, takes 1.2 s and 919 MB.

What was run, and what came of it:

| | First time on the real build | Now |
|---|---|---|
| Independent checks | 70 of 72 | 72 |
| Reserved situations | 11 of 11 | 11 |
| The builder's Go tests, and with the race detector | pass | pass |
| Viewer | 19 of 19 | 19 |
| Studio, four launches | failed three times, each the check's own fault | pass |
| Studio's older smoke test, switch off | pass, see below | pass |
| `system/`, the kernel | pass | pass |

Of the two that failed, one was the **build**: a core asking for `""` ended its action without a
word, because the empty name also meant "did not ask". One was the **spec**: "if nothing was returned"
could mean `None` or never returning. The sentence was changed, and the check with it
([AMBIGUOUS.md](acceptance/AMBIGUOUS.md)).

The older smoke test fails when its window is behind others, because a covered window gets no
animation frames. The app from before this work does the same. In front it passes.

The checks were tested too. The checker planted 30 faults in its fake and all were caught. The
builder broke 11 rules in its own code: 10 were caught, and the test that missed one was mended.

## What held

- **Function, input, output is enough to record all of it.** People, AIs, cores, commands and the
  supervisor's own operations are one kind of record. Nothing needed a second kind.
- **A core that is told, asks, and is told again** never had to look anything up. `next` in
  [follow.go](follow.go) is the whole of an action, and the same function runs it and verifies it.
- **State needs no application code.** A state is the one before it and what changed. Restart,
  `mine`, answers to retries and old frames all come from adding those up.
- **One line per action, synced once.** It gives all or nothing without a commit record.
- **A frame is just the state's handle.** Two actors shown the same thing hold the same name.
- **A losing act is a result, kept in a place.** No error system was needed for it.
- **A handle has no owner, and an occurrence has a number.** Drawing the same stroke twice gives one
  handle and two crossings, and nothing had to be decided about which is the real one.

## What the spec got wrong

Found by attacking it, before the build:

- An undo could reverse what another actor had done since, because an empty place equals an empty place.
- After a restart nobody could say what there was to undo. `mine` was added.
- A loss did not say whose it was, and a name with `*` could collide with another.
- A frame counted as shown when only its name had been sent.
- A core that read, ran a command and put would overwrite what came between. `put` now looks again.
- What a misbehaving core returned was thrown away. `verify` passed a log with a forged chain.

One removal settled more than any addition. Looks had been excused from the sync, which needed a `synced`
field and a rule for what a lost look meant. Syncing every entry removed all three.

## What I had to reconsider

- **"Unchanged" is not one thing.** The spec says a race is one comparison of handles. An undo also asks
  who left it so, and `put` after a command compares both. Three rules for one idea. This is the question
  of what time is, which was to stay open, coming back through the door.
- **"Deterministic" is not "harmless".** Steps are counted, so a core always ends. That says nothing
  about memory or about everyone who waits.
- **A core that only sees names** cannot use a value that is stored, unless the name is handed back
  to it as its own memory. It works, my counter does it, and nobody would guess it.

## Simpler and more complicated than expected

Simpler: recovery, retries, the canvas core (129 lines) and the Studio side (179 lines, not counting its
check). No reserved words, reply table, flush, bindings or process per piece.

More complicated: Go lines, not counting tests.

| | Go | JavaScript or Starlark in it |
|---|---|---|
| V4 | 1,491 | 470 |
| V5 | 1,914 | 733 |
| V6 | 722 | 658 |
| V7 | 902 | 744 |
| V8 | 754 | 955 |
| **This** | **2,364** | 148 |

These do not do the same things. V6 to V8 include a page of their own, and have moves or hanging
things that this lacks. This has `verify` and `index` (226), its own strict JSON (281), commands with
grants, and old states. **But it is about three times V8's Go, and dropping those two files
still leaves 1,857.** Fewer concepts did not give less code. I had expected them to.
The viewer is another 1,391 and nothing depends on it.

## Interpretation, not measurement

- The unification is real for recording and for reading, and much less so for running. `run`,
  `runCommand` and `refusal` stay three ways to act, and `next` has a case for each kind.
- Keeping the relation and leaving out the process looks right. Whether it holds where actions are long,
  as with an AI that works for an hour, was not tried.
- That workers apart found 15 faults in a spec, and later only two in a build, suggests that attacking the
  spec first was the better use of time. One project shows nothing general.

## Assumed and not tested

- Real power loss. The crash tests kill the process and cut off what was not synced.
- A disk that lies about a sync, a full disk, and logs over 15 MB.
- Studio when the helper dies while somebody draws. The bridge restarts it and sends again, and retries
  are tested without Studio, but the two were not tested together.
- A real AI, a trackpad or pen held by a person, more than one window.
- Quitting in the few milliseconds between pen up and saved. That stroke is lost.

## Concepts that could go

- `change`: a core could be given its own earlier states by `read`.
- `outbox`, which exists to test commands. `index`, which the viewer also works out.
- `id` on the act, if the actor's own output held something that made it unique. That would end
  "the same stroke is the same handle", so probably not.

## Worth investigating

1. One rule for "nothing happened here since", which is to say what occurrence is worth compared to content.
2. A bound on what a core costs others. A process for all cores, not one for each.
3. Opening without all of history. A state handle names its past already, so a checkpoint might need only
   the last state and the places.
4. Why 2,364 lines. The rules in SPEC.md take one page.

## Step 0 baseline recheck, 2026-12-24

The unchanged v1 suite at `575ea4f62ebf21909da4f0308865274e07f4c8ef` passed in an isolated copy on macOS 15.6 (24G84), arm64, Go 1.25.0, Node v26.0.0. The script sets `GOFLAGS=-mod=mod`. This run excludes the optional race and measurement modes. The temporary transcript is `/private/tmp/skai3-step0.60x9xH/check.txt`. Node details are in the copy's `logs/{accept,reserved,viewer}.txt`. Regeneration happened only in that copy.

```text
cd /private/tmp/skai3-step0.60x9xH/skai3 && GOCACHE=/private/tmp/skai3-step0.60x9xH/cache GOMAXPROCS=2 ./check.sh
ok  	skai3	47.915s
accept: ℹ pass 72 ℹ fail 0
reserved: ℹ pass 11 ℹ fail 0
viewer: ℹ pass 19 ℹ fail 0
exit=0
```

### Log inventory before migration

The default `~/Library/Application Support/Skai Studio/Skai3` directory was absent and `local.skai.pencils` had no persisted `Skai3Log` override. A read-only check for the 13-byte v1 header across Skai Studio application support, the skai workspace and sibling skai-v3.0 skipped symlinks, .git, node_modules, go-cache and .build. Each of skai-4.0/codex, skai-4.0/claude and skai-v3.0/claude had 379 matches under skai3/logs (111 built, 72 accept, 11 reserved, 185 bundle) and one in skai3/viewer/studio. The latter worktree also had three in skai3/viewer/samples. These counts include copies and possible damaged fixtures. No other matching files appeared within scope. No drawing contents were inspected or files modified for the inventory.

Preserve these fixtures and v1 read support. No active drawing requiring import was identified. Arbitrary launch-time `-Skai3Log` and CLI `-log` paths outside this search remain unknown. Check the actual selected path before switching. Leave any v1 file intact and use a new v2 file. Carry forward a drawing only through explicit import.

## Step 0.5 packaged launch, 2026-12-24

The prototype passed the Finder and Dock launch checks. Studio took focus on both launches. Command-Q ended the child and supervisor with status 0 each time, with no orphan left running. The temporary Dock pin was removed and its absence verified. The prototype used an in-memory drawing. These checks predate the persistent drawing build.

## Step 1 supervisor and delivery checks, 2026-12-24

On this Mac, `go test -race -count=1 -v ./cmd/launcher` passed with real child processes and a test engine. One child left the pipes open and stopped reading a 2 MiB reply. Its request still reached the engine before the missed-heartbeat observation. The child resumed, read the complete reply, received its answer and another view, and quit cleanly. Another child dropped receipts through both retransmissions and full replacement. A stale delivery and a wrong session could not clear the stall. The matching late receipt did. Signal death and exit 17 each exhausted the three relaunches. Clean quit launched only once.

A separate CLI test used the live engine and a Python pipe peer in `/private/tmp/skai-flow.7jnGHj`. Three acts used the same initial delivery. The first implicitly acknowledged it. The others received answers while delivery 2 was outstanding. Its retry matched, then full delivery 3 included all three strokes. After quit and reopen the peer saw three places and three history items. A third boot had four child exits with status 19, each after receiving a fresh session's first full. The supervisor returned 19. On this combined drawing `verify` reported 13 checked, zero broken, zero differing and no open operations. `index` exited successfully.

This gate exercises one Studio session per boot at a time, full views and local actor binding. The test peer bypasses AppKit. The core still executes in the supervisor, so long-running core calls can delay heartbeat checks. No durable queue protects uncommitted gestures. Worker isolation, cross-session recovery, incremental projection limits and patches remain later work.

### Independent checkpoint, 2026-12-24

Step 1 passed the headless checks. From a disposable copy of `skai3`, run `./check.sh` and `go test -race -count=1 -v ./cmd/launcher`. The first regenerates logs and viewer data. Go passed along with 72 acceptance, 11 reserved and 19 viewer tests. The launcher race suite passed. For the Studio build and launch commands see [Packaged Studio](../studio/Launcher/README.md).

Compiled Swift Studio drew and reopened one stroke, then refused a null coordinate. Replay checked six computations with zero differences or broken records. Independent pipe peers recovered a full drawing after both processes died before the receipt, exhausted three relaunches in four crashes and resumed on the same PID after three missed heartbeats. The peer received `unresponsive` and `recovered`. The warning callback passed its test. Native alert visibility remains unverified.

With 65,237 bytes queued from a 153,518-byte view, the log advanced before the reader resumed. All 32 answers arrived in order, followed by one full view covering 33 strokes. A separate run exceeded answer credit and disconnected. Replay rejected forged delivery references and a mismatched exit PID. Sync ordering was reviewed in source. Temporary traces are in `/private/tmp/crawl1.oSFnGT/final/`.

Resume at step 2 of merge plan revision 1, §8. Core execution still runs inside the supervisor. Isolate it in a replaceable worker and test the 919 MB case, step exhaustion and oversized replies. Require a successful next stroke and bounded verification.

## Step 2 worker integration, 2026-12-24

Live core calls and verification share the same worker protocol. Each supervisor uses one serial child with a compiled program cache. Commands still run separately. The action meter follows the original act across reads, changes and suspended commands. Its two-second allowance charges the worker exchange including serialization. Queue, launch and termination time are counted separately. Command wait does not consume the allowance. The supervisor still waits synchronously during a worker turn, so heartbeats may be delayed.

A v2 boot names the worker limits. Launch and kill have a synced intent before dispatch, a separate outcome and a wait observation on exit. A stop commits the failed invocation with its core handle, input and reason before kill. A replacement starts before further work. A crash can leave an open operation. A new boot never resends it. V1 retains the ordinary failure shape and identifies the invocation, core and input through the crossing. Excessive depth gets bounded diagnostic text. Replay skips recorded stops. Exhaustion during replay prints an inconclusive count and exits unsuccessfully even with zero differences.

On Darwin 24.6 arm64 with Go 1.25.0, the following focused race run passed in 14.030 s.

```sh
GOMAXPROCS=2 go test -race -count=1 -run '^(TestV2|TestWorkerRecovery|TestVerifierExhaustion|TestWorkerActionClock|TestWorkerShutdown)' -v .
```

The live engine used an instrumented canvas core. A step loop, a 9,000,000-byte return and a list doubled 22 times each left the drawing unchanged. A normal stroke succeeded after each stop. A separate run sampled 272,138,240 bytes at the memory stop and rejected a rewritten invocation reference. The 256 MiB resident threshold is sampled and can overshoot. The detector does not bound supervisor memory. The action clock test resumed after a 2.1 s command and timed out during repeated read continuations. A stopped idle worker was killed on shutdown after a one-second grace period. The verifier test distinguished a recorded stop from exhaustion replaying a claimed success.

These tests cover the engine and subprocesses. They do not measure pen latency, end-to-end queueing before the worker call, or resident memory of a full Studio session.

## Step 3 boot grants and edit decisions, 2026-12-24

The [Studio v2 CLI](README.md#studio-v2) records the complete actor and core policy, command handles, source handles and selected session scope on each boot. One supervisor still selects one actor and core per boot. The host is trusted to choose the actor and policy. A pipe peer cannot select another identity. The log identifies a command by argv. It cannot prove which executable bytes ran at that path.

A session authorization shares an entry with the session it permits. A denied launch records the decision and starts no child. Command decisions precede the synced command start. The event loop reserves answer credit through suspension and continues accepting other acts. After child exit it waits up to five seconds for outstanding commands, then leaves incomplete starts open. Reopening never reruns them. The serial Go API `NewConfiguredEngine(path, actor, core, coreDir, grantsFile)` waits for commands within Act unless the caller registers a session completion queue with SuspendCommands.

A put affecting someone else's places gets one decision containing all target names and their current producers, including empty places. A denial ends the action before any write. Restoring an earlier producer requires that producer to have left that exact pair at the same place. The zero producer represents an originally empty place. Undo can therefore restore the previous actor's mark after revocation, while redo must ask again. This adds no authority crossing for ordinary fresh strokes or the actor's own places.

```sh
go vet ./...
go test -race -count=1 -run '^Test(V2|StudioLifecycle|MissingStudio|Transport|RejectBeforeBody|HeartbeatWarning)' ./...
```

Both commands passed. The race run reported 7.175 s for skai3 and 11.121 s for the launcher, with a linker warning about LC_DYSYMTAB. The tests covered a mixed combine denial, tombstones, undo after revocation, forged decisions, a replacement source with identical behavior, invented producers and a command whose side effect occurred once across verification. A suspended action read a place, another action wrote it, then the resumed put failed its read check. The suspension test exercised the launcher's completion API directly. These timings measure total test duration.

## Step 4 scenes and canvas targeting, 2026-12-24

A scene carries the installed state, private view and brush, and ordered pending IDs. The act crossing carries the session and delivery. Equal scenes with a null view in two sessions shared one handle and retained separate occurrences. In a gesture test two pending strokes landed before submission. The original scene still reached the first core step, and the answer retained the original frame alongside the new state.

```sh
go test -count=1 -v -run '^TestV2(Scene|.*Suspension)' .
go vet ./...
```

Both commands passed. The six scene tests and one suspension test took 5.310 s as a group. The tests rejected missing, duplicate, reversed, self, foreign actor and foreign core references. A handle visible elsewhere in the scene could not justify an erase at an absent place, even with a pending overlay. An intervening deletion after a valid sighting produced a lost edit. With a test core that could repaint the same place, an equal replacement handle passed erase while the changed producer blocked undo. Combine, undo and redo through undo retained the expected producers across reopen. A command suspension still triggered the current read conflict check.

These Go tests exercise the engine and workers. They simulate the page. Replay checks the original delivery, state and earlier acts in submission order. The page must submit in capture order. The log cannot independently establish what the actor perceived, whether an overlay was still visible, or whether the actor supplied the actual brush and viewport. Cross-session recovery of an original request remains future work.

### Independent step 4 checkpoint, 2026-12-25

Step 4 passed. In a disposable copy, unchanged `./check.sh` passed Go, 72 acceptance, 11 reserved and 19 viewer tests. A suspended put failed after an equal-value rewrite changed the producer. A seen-only control and a fresh read on resumption both committed. Same-session retry returned the original act. Changing the viewport, pending order or delivery was rejected.

The [packaged Studio probes](../studio/Launcher/README.md) ran headlessly. The held gesture retained its original state, viewport, brush and two pending IDs. Immediate undo waited through an unknown answer, resolved to the reported act and skipped on a separate failure. A single empty full view covering draw and undo worked in both answer orders. Live held gesture, immediate undo, combine and erase with undo and redo, null, zero and reopen logs verified without differences, broken records or open operations. Evidence is in `.checks/step34/run4/`.

Resume at step 5. Cross-session retries still fail and pending undo is in memory only. These checks cover neither restart recovery nor AppKit interaction.

### Independent step 5 checkpoint, 2026-12-25

Full delivery passed the focused recovery checks. In an isolated copy, unchanged `./check.sh` passed Go, 72 acceptance, 11 reserved and 19 viewer checks. The compiled Swift probes passed all 13 recovery scenarios, queue and page tests, including six live page runs verified on reopen. The blocked quit drained for 5.363 seconds.

In `.checks/step56/run5/`, `matrix.txt` records two retries after each injected cut. An intact line needed no further execution. A missing or torn line needed one. Twelve binding and content changes were declined. A historical retry returned the original result without acknowledging the live delivery. Failed intent and held preparation syncs published nothing. A real command left open across two restarts ran once and blocked a dependent request. Additional probes interrupted an answer and killed replay after undo resolution.

Invalid startup snapshots stayed byte-identical. When a live conflict arrived after new capture, replay paused and disconnect rewrote the snapshot with both original records intact plus the new edit. See `conflict.py`. These headless checks used injected failures and process kills. They do not cover physical power loss, every instruction boundary or a complete automated comparison to the two-mode oracle. Repeat recovery with patches at step 6.
