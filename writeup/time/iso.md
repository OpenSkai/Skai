# Time

*Written 23 December 2026. Not settled: the person has not confirmed the latest wording, and SKAI-CANVAS.md still lists an older meaning as agreed.*

`C:n` is line n of the conversation. It and the prototype sit in a temporary folder (`/private/tmp/skai-rooms/writeup/history/`), so keep a copy.

## Where it stands

A **crossing** is x run on y, giving z. x might be a function, a person or an AI. A **place** is something stored that a crossing can read or change.

**What it is.** Time is one input to a question: if x meets y again, how far can we trust that z comes out the same? The person said it is "a parameter in similarity equation" (C:3876). The assistant wrote that as `same(x, y, t)` (C:3904).

**What it is counted in.** The assistant's wording: "how many crossings have changed what x reads" (C:3906). It is not minutes, and it is not everything that happened.

**Whose it is.** It belongs to the place being read. If nobody has written there, no time has passed there, however busy the rest is (assistant, C:3901). This builds on the person's "state is local" (C:2945). Earlier, time belonged to the observer. Nobody has said whether that meaning is replaced or still stands beside this one.

The person's reply to all this was "We need to save this" (C:3923). That is not a yes to each part.

## What would follow

The assistant argued all of these. None has been built as a use of time.

- **Caching.** If t is 0, reuse z. If not, cross again.
- **Races.** The loser is the one whose t was no longer 0 when they landed.
- **One idea.** A race, a stale cache and "not there" are all "time passed at that place" (C:3915).
- **People.** t = 0 does not mean a person will do the same again, because we cannot record everything they read.
- **Labels.** The developer's label comes to mean "this is everything x reads". History can prove it wrong.

## How the idea changed

1. **What matters now.** Person: "I want time to be a projection of whats important now" (C:1385). The assistant pointed out that Studio already ages notes by how many came after, not by minutes. The code confirms this (`studio/Pencils/fade.js:47`).
2. **Relative, and counted in cores.** Person: "now is relative so it depends on you" (C:1433). Time is "the amount of cores something needs to go through to observe something" (C:1479). The assistant had been calling this distance, and the person corrected it.
3. **No clock.** Assistant: "A core running *is* the tick" (C:1505), so nothing ages while nobody works. The person later called time "the only hard thing we have" (C:1601).
4. **Tied to mass, then set aside.** The assistant used time to fade importance, or "mass". The person doubted either would be right that day (C:1673), and later called mass in that form wrong (C:1973). The assistant kept time as a plain count of steps, worked out and not saved.
5. **Races, not yet called time.** Person: "Let them race and then invalidate the emission if they lose" (C:2205).
6. **Trust comes from history.** The assistant treated "always gives the same answer" as a property of a function. Person: "you cant know something always gives the same output" (C:3726). Sameness is "a projection of history. and how much you trust it."
7. **Back to time.** The assistant split functions into those that replay and those that repeat. The person joined them again, with time as the parameter. The assistant agreed: "I was using the wrong clock" (C:3901).

## What was tested

**V7 tested a different time.** It counted the fewest links between two handles, in either direction. That was not the person's count, and the assistant did not say so until a crawler found it (C:3110). V7's LEARNED.md does not mention the switch.

138 of 141 independent checks passed. One failure matters most here: "Just before looks like just after", because links have no direction. A shared origin also acts as a short cut. So link distance does not tell you how long ago something was.

**The last prototype tested part of the new idea.** It is small, runs in memory, and the assistant wrote both code and tests. The crawler reran it and got the same output. For `open`, which reads a stored place:

| Writes to that place in between | Same answer |
|---|---|
| 0 | 100% |
| 1 | 7.4% |
| 2 | 13.3% |
| 3 | 8.0% |
| 4 or more | 3.2% |

Replaying the log from 11,044 cut points gave no wrong results.

## What the tests do not show

- **The 100% is built in.** `open` only reads a place, and only `put` changes one. The result shows the bookkeeping works, not that the rule holds for cores in general.
- **Only `open` was measured this way**, in 30 random games. The pairs compared are not independent.
- **The loop does not use time.** It is worked out afterwards. No crossing was skipped because t was 0.
- **The race rule in the code is different.** It compares values, not writes. In the crawler's probe, the AI wrote the same value again and the human still won. By the assistant's rule, the human should have lost.
- **V8 is related but not proof.** It judges races per item and passes its 171 independent checks, but its spec leaves time out. Its notes mark races "Partly" done.
- **Nothing here comes from real use.**

The person's own count, cores gone through to observe something, has never been tested.

## Still open

1. Does the person accept the latest wording?
2. Are "cores gone through" and "writes to that place" one idea or two?
3. Does writing the same value again count as time passing?
4. How do we know everything x reads? Today it is a label set by hand.
5. Does the rule hold for a core that reads several places, or for a real person or AI?
6. Logging every `open` makes the log long. In one saved run it was 459 of about 1,099 crossings. Is that acceptable?

**To fix once question 1 is answered:** SKAI-CANVAS.md, lines 84–102, still lists the old time, mass and distance as agreed.
