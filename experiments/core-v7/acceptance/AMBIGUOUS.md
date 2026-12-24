# Problems found in SPEC.md while writing the V7 checks

Written from the spec alone. The most important come first. "Note" means a check
accepts each reading and prints the one it saw. Every number below was worked out
from the formula by the checks' own second implementation (`lib/time.js`). None has
been seen from the real build.

## The spec contradicts itself

Three checks assert a situation as it is worded and **must fail on a build that
follows the formula exactly**. They are left failing on purpose: "one of the situations
comes out in the wrong order" is the second "it is wrong if" test.

1. **Situation 2 is false under the formula.** One observer makes a note, places ten
   from it, then nine unrelated notes. The newest has mass 1.000, from the observer's
   current revision at time 0. The old note has 0.867: its ten references are now 10
   to 12 steps away. It wins after 7 unrelated notes (1.029) and loses from the 8th
   (0.941). If an AI placed the ten, nine are still enough (0.933). Being current is
   worth a whole 1, and ten references fade together.
2. **Situation 5 ties when the AI had made anything before.** The AI makes X, the human
   asks Q, the AI holds Q and answers. For the human X and the answer both have time 4
   and mass 0.250, and the handle's hash decides which comes first. X is one step before
   the AI held Q and the answer one step after, and steps have no direction. The parts of
   situation 5 that hold are checked separately.
3. **Two observers can be one handle.** An observer's revision is
   `{producer, dependencies, previous}` with value `{}`. Nothing says whose it is, so two
   first revisions holding the same are the same handle.
   - Both begin with `hold []`: from then on each sees everything the other makes
     (time 3), though neither held anything of the other's. This breaks situation 6.
   - The human's first act is to place Q and a new AI's first is to hold it: both are
     that one revision. The answer is then at time 2 instead of 4, and the AI's interest
     adds nothing to Q's mass (1.000).

   V6 had this too, but nothing was worked out from it there. Naming the observer in
   the revision would fix it.

## Where time or mass gives an answer a person would find wrong

Each is a "note" check that prints what the build gives.

| Smallest example | What the human sees |
|---|---|
| The AI places X. The human places Y and undoes it | X, never touched, at time 1 with mass 1.333. `undo` leaves the observer holding whatever is now current, so undoing your own note picks up someone else's, and everything reachable from it |
| Place A, place B, remove A | A 0.833, B 0.500. Removing refers to A, so what was thrown away outweighs what is there, and `seen` does not say that A is gone |
| The AI holds Q and answers three times | Times 4, 5, 6. The newest answer is the farthest, because time counts from where the two last met |
| Place N, then six notes from it | Notes 1 to 4 all have time 3, and notes 1 and 2 the same mass too. A shared origin is a short cut, so time stops saying how long ago |
| Place A, nudge it four times, place B | A 1.183, B 1.000. Dragging makes a note important |
| The AI once held something of the human's, then makes fifty things | The human sees all fifty. Situation 4 only holds for an AI that never held anything |

`seen` also lists moves and removes beside items, and only the canvas core can tell
them apart. The heaviest thing after a move is the move, not the note.

## Gaps in V7

4. **"Of its own" in situation 4** is read as "never held anything of the human's".
   For an AI that has, the check requires only that what was already there keeps its time
   and mass.
5. **`from` that is not a walked handle**: refused, or answered with nothing. *(either,
   note)*
6. **Does a revision see itself**, at time 0? *(either)*
7. **A `from` taken over from the first combined item.** The request does not name it.
   The table reads as if it were a dependency. *(either, note)*
8. **`hold` of a revision since undone**, and of the same one twice. *(note; an undone
   one must not be seen)*
9. **The order of adding up a mass.** Floating point sums differ in the last digit, which
   can decide a tie differently between two runs. *Checks: masses within 1e-9, and the
   order must fit the masses as reported.*
10. **What `undo` with nothing to undo leaves**: no revision, or one holding nothing.
    The second leads straight to problem 3. *(note)*
11. **Inputs of `hold` and `undo`** are walked, but nothing leads to them, so nobody
    outside can name one.
12. **A core that still returns `hold`.** *(refused or ignored, note)*
13. **"More than 100 ms".** The check takes the middle of nine views, for each of three
    cases, and only prints the first one after a restart.

## Still open from V6

- A handle does not say which application made it, only `core@version`.
- How a mark knows it was drawn by hand rather than for an alphabet.
- A core cannot ask for a flush, so "every canvas change is flushed" is either true of
  every application or knowledge of the canvas in the supervisor. *(note)*
- Mounts are "not recorded", but a name "always belongs to the same app". *(note)*
- What `add` starts from: `undefined`, `null` or `{}`. *(accept all three, note)*
- What things placed from a combined item are placed from afterwards. *(any, nothing may
  move, note)*
- Scale when combining: in the new item or in `at`. *(either, positions exact)*
- The same change after `undo` can give a handle already recorded. *It must become current.*
- Values that are not JSON. *(note)*
- "Ends the whole request" is taken to mean that `try`/`catch` around a `yield` cannot
  save it.

## Formats and names

| Topic | Problem | Checks |
|---|---|---|
| Canonical JSON | Number format, string escapes and key order beyond ASCII are not given | as `JSON.stringify`, keys in UTF-16 order |
| V4 and V5 specs | `flush`, `saved`, damage and test controls are only named here | the behavior of the V5 suite: `syncs`, `flushed_bytes`, `steps` in `-stats` |
| Name of the shipped application | Not given | the one whose root is `canvas` |
| Input `op` and `args` | The host's or the canvas's | accept both |
| `undo` with nothing to undo | `null` or a refusal | accept both, note |
| `place` with fields left out | Defaults or a refusal | note |
| `items` with `place`, or an item twice | Not defined | note |
| `text` that does not match its chars, a char from chars, a word from marks | Not defined | note |
| Same id with other content or target | Not defined | one change only, note |
| Handles of another mounted application | Readable, holdable or neither | note |
| "One letter" | Code point or grapheme | only single code points are used |

## Not checked

- Whether anything is saved that is not a handle. Seen from outside, viewing leaves the
  journal the same size and a restart gives the same answers.
- Whether removing the projection changes anything but `view`.
- The commit rules on hashes, order and pointers. Only the inside half could break
  them, so from outside only unknown dependencies can be tried.
- A core that never returns, one that does I/O, and one that changes its inputs.
- Whether a refused request's input handle was kept. Its exact form is not fixed.
- Two supervisors on one journal, and strings holding half of a surrogate pair.
