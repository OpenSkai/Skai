# What V8 taught us

> **Open question: what happens to the things hanging on something when it becomes part
> of something else, or goes away?** A note hangs on your stroke. You combine the stroke
> into a char and move the char. Today the note is left behind. The likely answer is that
> it follows what the stroke became.

**The idea:** a handle is a value and its parts. People, AIs and cores are all functions
from one handle to one handle, and each use of a function is kept as a handle too. Actors
race, and whoever loses is told so in their next frame.

**It mostly held.** The records are right. What is left to settle is how things on a
canvas hang together.

It took two rounds. The first passed 141 of 143 independent checks, and the spec was then
changed. The second passes all 171, and the builder's own tests.

| It is wrong if | Result |
|---|---|
| State needs anything besides handles and names | No. Replies are also kept so a retry gets the same answer, but state does not depend on them |
| A race loses work, lands on something changed, or the wrong actor loses | **Partly.** Nothing is ever lost without a trace. But moving what a thing hangs on does not count as changing the thing, and two actors hanging a and b on each other makes one lose |
| You cannot get back to every actor and frame behind a thing | **Two gaps.** Whoever put a removed thing back is not found from it. Neither is the maker of a thing placed by its name instead of copied |
| The supervisor has to know what a canvas is | No. A plain list runs on it unchanged |
| A stroke costs more on a bigger canvas | No. 2,250 bytes with 11 things, 2,262 with 2,001 |

## What worked better than expected

- **There is no error system.** The canvas is a function, and its output is the next
  canvas or a `lost` handle that says why. That goes into the actor's work, which is in
  its next frame.
- **A slow AI does not lose for being slow.** You can draw fifty strokes while it thinks,
  and its answer still lands.
- **Undo as exact restoring.** Each actor undoes only their own changes, as many times as
  they like, and nothing leaves the history.
- **Leaving things in place, marked gone,** fixed four faults of the first round at once.

## Where it went mushy

Nearly all of it has one cause: **places are relative, and moving what a thing hangs on
does not count as changing the thing.**

1. Notes are left behind when what they hang on is combined (the question above).
2. Undoing a combine can bring its pieces back far apart, if somebody moved what one of
   them hung on.
3. A removed thing still ties others together, with nothing on the screen to explain it.

Smaller:

- After drawing something you need a new frame before you can build on it or undo it.
- Whoever presses undo has to remember what to undo next.
- Nothing ever leaves, so work grows with history. A frame and a stroke took about 12 ms
  with 2,000 things.

## Was the direction wrong?

- **A name that was not a name.** The first spec named things by the version that last
  changed them, and one version can change two things. After undoing a combine, nobody
  could move either piece. Both workers found it separately.
- **The first spec broke its own first rule.** A frame did not say whose it was, so the
  supervisor had to keep a list.
- **The second round was expected to remove code.** It did in the supervisor, but the
  canvas grew: 316 lines, against 166 in V7. Racing and undo live there now.

## Next

Settle the question above, then put a real pen stroke from Studio through this. The core
has been tested a lot and drawn on never.

[SEAMS.md](SEAMS.md) is the builder's own account, and
[acceptance/AMBIGUOUS.md](acceptance/AMBIGUOUS.md) lists what the spec left unclear.
[DIRECTIONS.md](DIRECTIONS.md) is what the workers were told.
