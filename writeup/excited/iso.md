# Time is local to a place

**The idea most worth being excited about is a small check: has anything written to what you read since you read it?** If nothing has, then for you no time has passed, however busy everything else was.

It may be the one rule behind three problems we treat separately: races, stale caches, and things that are no longer there. That is not proven. What makes it exciting is that three pieces of code here already contain a version of it, and nobody in the conversation pointed that out.

This document rests on a crawler's reading of the conversation, code and saved output. Nothing was rerun for it.

## Who said what

**The person** said early on that distance is how many cores it takes to observe something, and that this is time. On races, they said: "Let them race and then invalidate the emission if they lose." Later: "the same rule exists everywhere because state is local."

**The assistant** had proposed labelling each function as one that repeats or one that doesn't. The person sent it back to time, and the assistant measured it. It concluded: "I was using the wrong clock. If nothing has written to that place, no time has passed there, however busy the rest of the system is." It then claimed that a race, a stale cache and "not there" are all one thing: time passed at that place.

**The person has not replied to that claim.** It also isn't their first definition, which counts the cores something goes through to reach an observer. The new clock belongs to a place. The original remains untested.

## What was tested

**The prototype.** The assistant measured how often `open` gave the same answer again.

| Clock | Same answer |
|---|---|
| Counting everything that happens | Falls from 77.1% to 25.9% as the gap grows |
| No writes to that place | 100% of 26,056 |
| One write to that place | 7.4% of 18,644 |

Don't lean on the 100%. In that code `open` only returns what is stored at a place, and only `put` changes it, so the result had to come out that way. It shows the bookkeeping works.

**The old kernel.** Since 15 December 2026 (commit 1cedae35) it has told an agent when a file it read was later written by someone else. The same write drops the remembered file contents. A test covers the notice and its replay. So one write already drives both a warning and a cache here.

**V8, the canvas experiment.** An act loses if the thing it was based on has changed since. The spec says "Nothing else on the canvas matters to it." In one check, fifty strokes are drawn while the AI thinks, and its answer still lands. V8's second round passes all 171 independent checks.

To me, these two are better support than the prototype's figures. I can't say they were reached independently, because the notes don't show whether one influenced another.

## What it could become

This part is only argued.

- **One rule** for when to reuse an answer, when an act loses, and when to tell an AI that what it holds is old.
- **No hand-written label.** Nobody would have to declare that a function repeats. The system would need to know what it read. Prototype cores already ask for every read through the loop, so the log might supply that list.

Caching from this rule was never built. The prototype's loop always does the work again.

## What would have to be true

1. **Every read is seen.** A read that bypasses the loop makes the check wrong without anyone knowing.
2. **"What you read" includes everything the answer depends on.** V8 already fails here. The AI combines two strokes while you move the thing one of them hangs on. The act lands, and the character comes out 510 wide. V8 doesn't count moving the parent as changing the child.
3. **"Changed" has one meaning.** Today it has three:
   - The prototype's measurement counts writes.
   - The prototype's race check compares contents.
   - V8 compares versions, and an undo restores the old one.

   After a change and its undo, a write count says time passed and V8 says it didn't. So the claim that a race is "the same check" is not yet true of the code.

Even then, it won't predict people. The assistant noted that a person may act differently when nothing has changed. The rule can say their footing is unchanged, not what they will do.

## What would show it wrong

- **An answer changes with no write to anything it is recorded as reading.** The prototype has a function built to do this, using a hidden counter. If real cores do it often, the rule can't be trusted for reuse.
- **Races, caching and "not there" each need a different meaning of "changed".** Then this is a family resemblance, not one rule.
- **V8's combine case still lands wrongly with the full list of reads.** Then the problem is not just missing reads.

## The next step

Build one check that serves all three uses. Take the list of reads from the log. Run it on V8's combine case, on a change followed by its undo, and on the hidden counter. Have someone other than its author test it.

## Still open

- Does one rule hold outside the prototype?
- Which meaning of "changed" is right?
- Does the person accept a clock that belongs to a place, and how does it relate to their first definition?
- Does it help in real use? V8's own notes say the core "has been tested a lot and drawn on never."
