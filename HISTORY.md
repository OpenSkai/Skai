# How Skai got here

The experiments behind the present engine: what each one tried, what happened, and what was kept. Their code has been removed from this
folder. It is all in git, and [the end of this file](#finding-the-old-code) says where.

Scores and measurements are from each version's own notes. They were not run again for this document.

## In short

1. **A stroke went from ten disk syncs to one.** Most of its time is now the disk itself.
2. **The model shrank to one kind of record:** a function was given this, and this came out. People, AIs, cores and commands are all
   functions.
3. **Trying to compute what matters failed.** Recording what each actor was shown and what they made replaced it.
4. **Fewer concepts did not mean less code.** The engine has grown with every version since V8.
5. **Attacking a spec before building it** found more, sooner, than testing the build did.

## The versions

| | The idea | What happened |
|---|---|---|
| **V1** | A supervisor, a Pencils worker and storage | Worked, and wrote the whole drawing to the log for every stroke |
| **V2** | Save only the new stroke | The log shrank by about 83%. Around 10 syncs and 75 ms for each stroke |
| **V3** | One record for an outcome and its reply | 8 syncs, not 10. Left unfinished for V4 |
| **V4** | The program decides when to save. A program is a folder | **One sync.** 105 of 108 checks at first |
| **V5** | Programs made of programs, one save for each action | All-or-nothing saving held. A process for every piece did not: 12 processes and 644 MB for ten conversations |
| **V6** | Small cores in one process: `mark → char → word → canvas` | Held. A handle became the hash of how it was made, so nobody has to assign it |
| **V7** | Work out time and importance from how things were made | **The rule failed.** The build worked. 138 of 141 checks |
| **V8** | A handle is a value and its parts. People, AIs and cores are functions, and they race | Mostly held. All 171 checks in the second round |
| **V9** | Everything is input, function, output | 103 of 104 checks, then the spec was found wrong. Not finished |
| **Skai 3** | A log of `R(function, input, output)`, and state worked out from it | The first to take strokes from the real Studio. All 72 checks |
| **Skai 4** | The supervisor owns Studio. Views, patches, several actors | What is in [skai3](skai3) now. All 147 engine and 302 page checks |

V1 to V9 are all dated 23 December 2026, Skai 3 the 24th, and Skai 4 the 24th and 25th.

**The names are confusing.** The folder `skai3` holds the Skai 4 engine. The log format of Skai 3 is `skai3-log-v1`, and that of Skai 4 is
`skai3-log-v2`. Neither has to do with experiments V1 and V2.

## What changed our minds

**V1 to V4: the disk is the cost.** Choosing where to send a stroke took under 100 nanoseconds. Syncing took 54 to 61 ms for each stroke. So the way
forward was fewer syncs, not faster routing. V4 let the program say when to save, and made that the recovery point too.

**V5: cut along the right line.** The machinery worked and the pieces were wrong. Every stroke locked every conversation. That led to
taking the canvas apart from its smallest piece, the mark, in [SKAI-CANVAS.md](SKAI-CANVAS.md).

**V6: a handle needs no owner.** We expected creating handles safely to be the hard part. Naming them by their content removed the
problem. State also got a single way of being built, live and after a restart.

**V7: importance cannot be computed from structure.** Whatever you held always won, nudging a note made it heavier, and just before looked like just
after. A small model had made the rule look right, because the model happened to pick the note up again each time. Importance belongs to the actor.

**V8: losing is a result, not an error.** Actors race, and the loser is told. A slow AI does not lose for being slow. Nearly all the trouble left
came from things hanging on other things, which was dropped.

**V9: a core must not look things up.** Three faults came out of attacking the spec: a loser might never be told, what somebody had been shown
could change later, and a cache could change an answer. The answer was a simpler rule: a core *asks*, and a loop answers.

**Skai 3: one kind of record is enough.** Function, input and output covered everything that happened. A person and an AI are functions that cannot be
run again, so what they did is kept. A core can be run again, so it can be checked.

**Skai 4: passing two test suites does not make a system.** The engine and the page each passed everything, and the first real start
failed: one side expected a setting that the other did not know of. A sentence about two parts has to be in both contracts.

## What was kept

| Lesson | From |
|---|---|
| One sync for each stroke | V4 |
| Save before doing anything outside Skai, and never run a command twice | V4, V5 |
| All of an action, or none | V5 |
| Handles named by their content | V6 |
| State is built one way | V6 |
| Losing is an ordinary result. Undo only your own work, exactly | V8 |
| A core asks, and never looks | V9 |
| One kind of record | V9, Skai 3 |
| Cores in a process of their own, with limits, but only one process | V5, Skai 3 |

[skai3/DECISIONS.md](skai3/DECISIONS.md) has the full list, with evidence.

## What was dropped

- **Mass, and time counted in links.** V7's rule failed.
- **Things hanging on other things.** The cause of six of V8's seven worst faults.
- **A process for every piece.** Too much memory, and too many locks.
- **Cores calling cores.** The canvas can combine things without knowing what they are.
- **Saved views and caches of outputs.** One could change an answer.

`mount`, `unmount` and `search` were dropped because one canvas did not need them. They return as later steps in [SUPERVISOR.md](SUPERVISOR.md).

## How the work was done

- **Workers who could not see each other.** One built from the spec, another wrote checks from the spec alone. When both named the same weak spot,
  it was usually the spec that was at fault.
- **Then an attacker** who tried to break the spec before anybody built it. In Skai 3 that found 15 faults in the spec, and only two were left for
  the build.
- **Runs instead of opinions.** Workers hand back what they ran and what came out.
- **Tests can be wrong too.** Several failures were mistakes in the checks, and a stand-in hides whatever it lacks.

## Two builds of Skai 4

Claude and Codex each built Skai 4 from one plan. This branch is Claude's, and Codex's is `skai/v3-merged`. The comparison says to go on from Claude's and
bring over some of Codex's stricter checks. It was written by a Claude model.

```sh
git show skai-2.0:christmas-comparison.md
```

## Still open

- What happens to things attached to something that is combined or removed.
- Three rules for "nothing changed here since". It is the question of what time is, coming back.
- Opening a drawing without reading all of its history.
- Real power loss, a real pen and a real AI have not been tried.

The next step is [SUPERVISOR.md](SUPERVISOR.md): the engine as state machines and effects.

## Finding the old code

| What | Where |
|---|---|
| V4 to V8 | `experiments/core-v4` to `core-v8`, in commit `3ae1a227` |
| The Skai 3 engine and its spec | `skai3/v1`, in commit `3ae1a227` |
| V1, V2, V3 | branches `experiment/skai-core-v1` to `-v3`, all in the folder `experiments/core-v1` |
| V9 | branches `experiment/skai-core-v9` and `-v9-checks` |

**On 25 December 2026 the `experiment/` branches were only on one Mac, and not on GitHub.** `3ae1a227` is on GitHub, in `skai/v4-claude`.

Read one file, or take a whole version out into a folder:

```sh
git show 3ae1a227:experiments/core-v8/LEARNED.md
mkdir /tmp/old && git archive 3ae1a227 experiments/core-v8 | tar -x -C /tmp/old
```

Each version has `LEARNED.md` (read this first), `SPEC.md` and `SEAMS.md`. The [writeups](writeup) from 23 December tell the story of V1 to V9 in
more detail, and their paths into `experiments/` are to that commit.

To read a `skai3-log-v1` log, or to measure against the old engine, build it:

```sh
mkdir /tmp/skai3-v1 && git archive 3ae1a227 skai3/v1 | tar -x -C /tmp/skai3-v1
go build -C /tmp/skai3-v1/skai3/v1 -o /tmp/skai3-v1/engine .
/tmp/skai3-v1/engine verify FILE.log
```
