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
