# Seams in V7

Worst first. "Outside" is the Go half, "inside" is `cmd/skai/inside.cjs`, and the
projection is `cmd/skai/view.go`. Every number here comes from a passing test, most
of them in `TestWhereTheRuleIsWrong` in `cmd/skai/view_test.go`. A slow second
version, written from the spec's sentences, agrees with the projection on random
histories, so these are the rule's answers and not faults in the code.

## Where time or mass is wrong

**1. Situation 2 comes out in the wrong order.** One note, ten placed from it, then
unrelated notes. The newest note always has mass 1, because you hold it. After nine,
the first note has 1/11 + 1/12 + 9/13 = 0.87. It stays heavier for seven unrelated
notes, and loses from the eighth. Ten references ten steps away can never add up to
one being held, so this is the curve and not an edge case. (The third part holds: one
from the middle has 0.2.)

**2. Situation 5 can tie.** The AI places X, holds the human's question, and places an
answer. From the human, X and the answer are both 4 steps away with mass 0.25, so the
handle's hash decides. Observers' `previous` goes both ways: what the AI did just
before picking up your question is as near as what it did just after. Only if the AI
made something else in between is X later than the answer.

**3. Two observers can be one handle.** An observer's revision says what it holds and
what came before, but not whose it is. If two observers' first revisions hold the same
thing, they are the same handle, and everything either does next hangs from it.
Smallest: the human and the AI each start with `hold []`. Each then sees the other's
notes, which breaks situations 4 and 6. In situation 5, an AI whose first act is to
hold the human's first question is 2 steps from the human, not 4. *Change:* make the
observer's revision depend on its input, or put its name in the value. Even the input
does not carry `by`. Both contradict "its value is `{}`", so I left it.

**4. Removing a note makes it heavier.** Place A, place B, remove A. A has 0.83, B has
0.5, and the heaviest of all is the removal itself. A removal is a reference like any
other, and `seen` lists changes, not items on the canvas. The same goes for `move`:
you are left holding the move, not the note. Anyone using `view` must first look up
which revisions are still items.

**5. Undo makes you hold what you never picked up.** The human places A, the AI places
B, the AI undoes B. The AI now holds A, because that is the root's current revision.
A's mass for the human goes from 1 to 1.33, and all the AI makes next is joined to the
human. Situation 4 holds only while the AI does not undo.

**6. Picking something up can make it lighter.** Seven notes are placed from A and all
seven are held. A has 3.75. Pick up A itself: it is sooner (2 to 1) but has 3.67,
since its other references each moved a step away. Situation 3 holds in the ordinary
case, not always.

**7. Fidgeting adds mass without limit.** Holding the same note again adds a new
reference every time. After nine repeats a lone note has 4.17.

## The projection needs one thing that is not a handle

A revision that was undone is not walked, but no handle says that it was undone. Two
histories can record exactly the same handles and end with different notes undone
(`TestUndoneIsNotInTheHandles`: A, mine, undo, theirs, against A, theirs, undo, mine).
So `project` also takes the holders' current revisions (`walk`). Those were already
recorded for other reasons, and nothing was added for the projection. Still, "a pure
function of the recorded handles and one starting handle" is not quite possible.

## Where the design resisted

- **`place` cannot do without a count.** Its dependencies end with the combined items
  and then perhaps `from`, and nothing separates them. The value has `items`, how many
  were combined (`canvas.js`, `place` and `add`).
- **"Only what cannot be told from them" has no clear end.** The input is a dependency
  and holds the whole request, so a move's value could be `{}`. I kept `op`, `dx`,
  `dy` and `scale`, because `add` is not given its dependencies' values.
- **The projection knows two producers,** `input@1` and `observer@1`. They are the
  supervisor's own and no core can have them, but the constants are in both halves.
- **"A reference with no time adds nothing" never happens.** A reference is a step, so
  whatever has a time has a time for all its references.
- **Holds and undos leave an input that nothing refers to.** Nothing leads from an
  observer's revision to the request that caused it.

## Readings I chose

- The projection is outside, where all handles and pointers already are. `view` never
  sends a message to the application. The file adds itself to a table
  (`projections` in `supervisor.go`), so deleting it needs no other edit.
- `hold` accepts a revision of the root that has been undone. It is not walked, so
  holding it leads nowhere. `view` from one is refused, as from a mark or a word.
- A dependency listed twice is one reference.
- `from: null` is the same as leaving it out. `view` by the root's name is refused,
  except while the root has no revision, when it is the empty view.
- Outside refuses a commit with a revision that no holder moves to, and allows exactly
  one holder to go back in an `undo` and none otherwise.
- The journal header says V7, so a V6 journal is refused.

## Still there from V6

Its SEAMS 4 to 7: cores are inside the trust boundary, one request at a time for
everything, every commit is flushed, and undo belongs to the root. The last now
matters more (5 above). Fixed: 1, 2 and 3.

## Line count

| | V6 | V7 |
|---|---|---|
| Go, without `main.go` or the projection | 664 | 710 |
| JavaScript half | 163 | 182 |
| Projection | | 134 |
| Canvas application, without the alphabet | 159 | 166 |

The outside half grew because it now reads a handle once and keeps the parts, and
checks `previous`. The stack of revisions is gone: a holder is one pointer, and the
rest is found by following `previous`.
