# What V5 taught us

**The idea:** programs are made of other programs, and one action is one save.

**The saving held. The split did not.** When one action changes several things, all of
it is saved or none of it is, at every kill step. A retry gets the exact original
reply, and drawing continues while Think works. Every independent check passes, after
correcting two of them.

## What surprised us

Most of the trouble came from how Pencils was cut up, not from the machinery.

## Where it went mushy

1. **A process for every piece is too many.** Ten conversations ran 12 processes and
   used 644 MB. A process should hold the memory its cores can walk by themselves, so
   a canvas is one process.
2. **Every stroke locked every conversation**, because the supervisor had to hold
   whatever an action might reach.
3. **"Sent" and "maybe sent" look the same.** If Skai dies between saving a question
   and asking it, the question is reported as interrupted though it was never asked.
4. **An answer that crashes its core comes back on every open**, and nobody is told.

## Was the direction wrong?

Yes, about the split. The spec gave each conversation its own notes and its own
physics. Conversations may only be a projection, and physics may belong to the
projection too. That is why [SKAI-CANVAS.md](../../SKAI-CANVAS.md) starts again from
the smallest piece, the mark.

[SEAMS.md](SEAMS.md) has the full list.
