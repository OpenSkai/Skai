# Skai: what happened, from first message to now

The person is the one whose design this is. The assistant is the AI they talked with. No tests were rerun for this document: scores come from each version's own notes. "Checked" means the line was found in code, output or git.

## Before the experiments

The person asked for a look at `system` and `studio`. The assistant reported two bugs: one failed Claude call kills a conversation for good, and conversations have a hidden lifetime compute limit. It said it reproduced both with a fake model. No fix was found in git.

The person said the new design replaces the current kernel, and that its first case should be a stroke, not a rectangle. They wanted state that can be created at runtime.

## The versions

| | What it tried | What happened |
|---|---|---|
| V1 | Supervisor, Pencils worker, storage. Built by Codex | Full snapshots were journaled repeatedly |
| V2 | Save only the new stroke | Journals shrank about 83% |
| V3 | Outcome and reply in one record | 8 journal syncs, not 10. Unfinished, replaced by V4 |
| V4 | The program decides when to flush; a program is a folder | One journal sync, down from ten in V2 |
| V5 | Programs made of programs; one save per action | "The saving held. The split did not." |
| V6 | `mark → char → word → canvas` in one process | Held. 98 of 103 checks at first, then all |
| V7 | Time and mass worked out from handles | 138 of 141. The build works; the mass rule does not |
| V8 | A handle is a value and parts; actors race | 141 of 143. After a spec change, all 171 |
| V9 | `input, function, output` | Round one: 103 of 104. Spec revised, not rebuilt |

## Why each one changed

**V2 to V4.** The assistant injected failures into V2 and found that a crash between authorizing and confirming a save stopped the project opening. V2's notes partly agree. The person proposed that a program define its own recovery point, then that flush and checkpoint be one thing.

The person also moved the work from Codex to the assistant. The assistant wanted to build it itself. The person refused, because isolation mattered. From V4 on, one worker builds and another writes checks from the spec alone.

**V5 to V6.** Ten conversations ran 12 Node processes using 644 MB. The person called this a decomposition problem. The assistant said the split was its own.

Between these versions they settled `SKAI-CANVAS.md`: state is separate from how it is shown, a mark is the smallest unit, and place is relative.

**V6 to V7.** Two V6 faults came from the assistant's spec: where a mark was drawn, and a move not counting as a reference.

**V7 to V8.** In V7, whatever you held always won, "just before" looked like "just after", and two observers could be one handle. The assistant withdrew an earlier claim about mass. The person said attention belongs to the actor, and that actors should race, with the loser's result invalidated. V8's second round kept removed things, marked as gone, and made undo exact.

**V8 to V9.** The person proposed `input, function, output`. The assistant reported five throwaway scripts trying it. They were not found, so those results rest on its word.

**V9.** An attacker worked from the spec and a note of intent. The assistant reran its programs and judged three results wrong. Code supporting each was found in the build:

- A loser may never be told it lost.
- What an actor was shown can change later.
- The cache can change an answer.

The revised spec adds "a showing" and situations 13 to 17. A second attack produced 1,245 runs, which the assistant said it had not rerun or judged. It then said it would not build round two of this design.

## Thrown away

- **Assistant's ideas:** marks holding marks, `Arrangement`, an "empty page" handle, and whitespace as the pen moving without ink.
- **Whitespace as an absence:** the person first said whitespace is marks, then an absence, then marks again.
- **A core seeing only what its input walks back to:** this got none of 800 normal views right, and all 800 after the assistant's repair. It was dropped after the person said the core needs operations in front of it.

## The latest design: log, state, loop

The person said a handle is static, and a relation is the crossing where something static becomes dynamic. The assistant had said a crossing could not be stored. The person said it can, and that this is what the log stores. They added that developers can label what may be rerun.

The assistant wrote a 49-line prototype, `loop.js`. Its printed output shows:

- 11,044 cut logs replayed with 0 failures. No process was killed.
- With no write to a place in between, `open` gave the same answer in 100% of 26,056 pairs. With one write, 7.4%.

It runs in memory. Labels are still in the code, not the log. It has `open` and `put`, but no `search` or `mount`.

## How sure we are

**Tested by a separate checker:** V4 to V8, and V9 round one, with the scores above.

**Tested only by the assistant:** the prototype. It wrote both the code and the tests. It also says two small Lean files compiled.

**Only argued:**
- A race is the same check as time passing at a place. The prototype compares contents instead.
- `search` as a handle with holes, run only on a three-line record.
- Skai as a foundation for AI memory, which was the person's idea.

**Open:**
- What happens to things attached to something combined or removed.
- Time as the person defined it: how many cores something passes through to be observed. V7 tested fewest steps instead.
- Log growth: 60 steps made about 1,100 crossings.
- Who does the mounting.
- Studio: V8's notes say the core has been "drawn on never".
- Which V9 check failed, and why.

## Where it stands

- `skai-2.0` holds V4 to V8 and matches the local copy of the remote branch. V1 to V3 and V9 are only on local experiment branches.
- The worker skills under `.claude/` are not in git.
- `SKAI-CANVAS.md` is out of date: it still lists mass as agreed and whitespace as an absence.
- `experiments/README.md` says V8's losing, undo and history all work. V8's own notes say "Partly" and "Two gaps".
- The assistant last offered to rewrite the V9 spec around the log, attack it, then build and check it. The person replied, "We need to save this", and asked for these documents. The rewrite has not been agreed.
