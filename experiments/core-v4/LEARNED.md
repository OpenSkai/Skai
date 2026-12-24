# What V4 taught us

**The idea:** the program decides when to flush, flush is also the recovery point,
and a program is a folder.

**It held.** A saved stroke costs one journal sync, down from ten in V2. A new program
needs no supervisor change. 105 of 108 independent checks passed first time. The
other three came from one unclear line in the spec.

## What surprised us

Two workers who could not see each other's work named the same three weak spots.

## Where it went mushy

1. **The stroke is saved, but the reply saying so is not.** After a power cut, a
   retry could only say "accepted", not the original "committed".
2. **Programs could not use each other's state.** A program could name another
   program, but state belongs to an instance.
3. **Retrying a mount means nothing after a restart**, because mounts do not outlive a
   process.

## Was the direction wrong?

In one place. The spec let a program say which *programs* it needs, and never said
which *instance* that meant. The builder could only refuse.

[SEAMS.md](SEAMS.md) has the full list. V5 took on all three.
