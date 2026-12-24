# What V6 taught us

**The idea:** a canvas is small cores, `mark → char → word → canvas`, in one process
with half of the supervisor. How a handle was made is its type.

**It held.** The spec listed four ways to be wrong, and none came true.

| It is wrong if | Result |
|---|---|
| The supervisor is bigger than V5's for the same features | 824 lines against V5's 1,821. V5 does more, so a fair guess for the same features is about 1,300 |
| A new kind of thing means changing the supervisor or another core | No. New cores were dropped in as files and worked on an existing canvas |
| A hand-drawn word cannot be followed back to its pen gestures | It can, also after a restart |
| A kill at any step loses or doubles something | Not at any step tested |

103 independent checks pass, and so do the builder's own tests. The first run was 98.
One failure was a real bug: an observer could be told to hold nothing at all. The
other four were mistakes in the checks.

## What surprised us

- **Handles do not need an owner.** We expected creating them to be the hard part,
  because only the supervisor was trusted to. A handle is now the hash of how it was
  made and what it holds, so there is nothing to assign. The same typed `h` is the
  same handle in every word.
- **State has one way of being built.** The canvas's state is its revisions added up,
  live and after a restart. V5's machinery for undoing a failed action disappeared,
  because a failed action never touches the state.
- **An observer is the same thing as a canvas:** a holder with revisions.

## Where it went mushy

1. **A move is not a reference.** It names what moved inside its value, not as a
   dependency. Mass is made of references, so mass would not notice a move.
2. **A first revision looks like any other handle.** Nothing in it says there is no
   revision before it, so the journal has to remember the list.
3. **Undo belongs to the canvas, not to whoever acted.** The AI's undo takes back the
   human's last change. This is a design question, not a bug.
4. **Cores are trusted.** They share a process with half of the supervisor, and one
   that never returns stops everything.
5. **Everything is kept, twice over.** A drawn path is in the gesture and again in the
   mark. 4,000 strokes made a 15 MB journal.

## Was the direction wrong?

Partly. [DIRECTIONS.md](DIRECTIONS.md) is exactly what the workers were told.

- **The spec forgot how the canvas learns where a mark was drawn.** A mark moves its
  path to start at zero and has no way to say where it was. Both workers found this
  on their own. The builder had to add an unrecorded side channel. The better answer
  is that the pen sends a path starting at zero, and a place.
- **"The least code" and "wrong if bigger than V5" pushed the same way.** That could
  have rewarded squeezed code. On reading it, it did not: what went away was
  concepts.
- **Think was left out**, so V6 does not show how an answer arrives in a canvas built
  this way.

## Next

Fix the first two, then find out whether time and mass can be worked out from the
handles alone, with nothing new saved.

[SEAMS.md](SEAMS.md) is the builder's own account, and
[acceptance/AMBIGUOUS.md](acceptance/AMBIGUOUS.md) lists what the spec left unclear.
