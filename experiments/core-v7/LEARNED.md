# What V7 taught us

**The idea:** how long ago something was (time) and how important it is (mass) can be
worked out from how handles were made, with nothing new saved.

**The build works. The rule for mass does not, and mass is being dropped.**

138 of 141 independent checks pass. The three that fail are left failing on purpose:
the build does what the spec says, and the spec contradicts itself. Both workers found
all three without seeing each other's work.

| It is wrong if | Result |
|---|---|
| It needs something saved that is not a handle | Nothing new is saved. But no handle says it was undone, so the holders' current revisions are needed too |
| A situation comes out in the wrong order | **Yes**, three ways, below |
| Deleting the projection changes anything else | No. Without its file, the rest of the builder's tests pass |
| Viewing 2,000 items takes over 100 ms | No, about 10 ms |

## What failed

1. **What you hold always wins.** A note with ten others placed from it, then nine
   unrelated notes: the old note has 0.87 and the newest has 1.
2. **Just before looks like just after.** The AI makes X, picks up your question, and
   answers. X and the answer have the same time and mass.
3. **Two observers can be one handle.** An observer's revision does not say whose it
   is. If both start by holding nothing, each sees the other's notes.

## Other answers a person would find wrong

- Removing a note makes it heavier than one still there.
- Nudging a note four times makes it heavier than a new one.
- The AI's newest answer is the farthest away of its three.
- Undoing your own note leaves you holding somebody else's.

## Why, and what replaces it

Mass tried to compute an opinion. How things were made does not say what anybody
found important. A better curve would move these mistakes around, not remove them.

What can be known is what an actor was given and what it made:

```lean
abbrev Frame := Handle            -- one handle, composed of handles
abbrev Actor := Frame → Handle    -- one frame in, one handle out
```

People and AIs subscribe to the same state, and each has their own frame. Keeping each
frame with what was made from it is the start of memory. Predicting what an actor does
next might come from that later. This is a direction, not yet a spec.

## Worth keeping

- `previous` in a holder's revision. A holder is now one pointer, and its history is
  found by following it.
- A move or a remove is a reference to what it changed.
- A path starts at zero and comes with its place.
- The projection is one file that nothing else depends on.

## Was the direction wrong?

Yes, in the rule itself.

- **A quick model was trusted too much.** Before writing the spec, the reviewer tried
  the rule on a small model, where the note with ten built on it won. It won only
  because the model picked that note up again before each of the ten.
- **The spec dropped the observer's name** while removing repetition, which caused
  the third failure.
- The situations the reviewer kept back were never run. The rule had already failed.

## Open question

Undo still belongs to the canvas, so the AI's undo can take back a person's change. If
each actor is independent, each should probably undo only their own.

[SEAMS.md](SEAMS.md) is the builder's own account, and
[acceptance/AMBIGUOUS.md](acceptance/AMBIGUOUS.md) lists what the spec left unclear.
