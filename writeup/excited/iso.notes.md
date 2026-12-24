Reading is finished; here are the crawler's notes for the writer.

I read code and saved output but did not rerun any program. `conv` is `/private/tmp/skai-rooms/writeup/history/conversation.md`, and `proto/` is the `prototype/` folder beside it. Other paths are in the repository. Lines marked **Reading** are my inference.

# 1. Answer: four candidates, strongest first

## A. Time is local to a place

A race, a stale cache and "not there" may be one check: has anything written to what you read since you read it?

**Who said what**
- Person, early: "We define distance in terms of how many cores it takes to observe something" (conv:1475), then "What i described that right above me is time." (conv:1477).
- Person, on races: "Let them race and then invalidate the emission if they lose." (conv:2205). Later: "races exist everywhere, where they matter is actors, but the same rule exists everywhere because state is local." (conv:2945).
- The assistant had proposed two labels, "Replays" and "Repeats" (conv:3861-3862). The person answered: "that goes back to our time point. and its a parameter in similarity equation. your open example." (conv:3876).
- The assistant then measured it: "**I was using the wrong clock.** If nothing has written to that place, no time has passed there, however busy the rest of the system is." (conv:3901).
- The assistant's claim: "A race, a stale cache and "not there" are then all one thing: **time passed at that place.**" (conv:3915).

**Tested, in a small in-memory prototype**
- Counting all crossings, `open` gives the same answer 77.1%, 67.5%, 45.6%, then 25.9% of the time as the gap grows (proto/time.out.txt:7-10).
- Counting only writes to that place: "0        100.0% same of 26056" and "1        7.4% same of 18644" (proto/time.out.txt:12-13).

**Limits on that evidence**
- **The 100% follows from the code.** `open` only returns `this.places[y]` (proto/loop.js:25), and only `put` changes it (proto/loop.js:32). It confirms the bookkeeping and is not a surprise about the world.
- **Caching was never built.** The assistant wrote "We get caching without a rule. If t is 0, reuse z." (conv:3912). The loop always crosses (proto/loop.js:36), and replay reruns trusted functions (proto/loop.js:44).
- **Nobody independent checked it.** "This is still my own small prototype" (conv:3919).

**What nobody in the conversation mentioned: the same idea is already in two other places**
- **The old kernel, since 2026-12-15 (commit 1cedae35).**
  - It tells an agent: "$%d is stale: %s was written by frame %d at transaction %d after it was read at transaction %d." (system/kernel/run/regions.go:106). It does so only for overlapping paths (regions.go:102).
  - The same write also drops the remembered file contents: `r.forget(name)` (regions.go:84).
  - The design note says: "The notice is derived from committed transitions, so replay reproduces it." (ideas/concurrent-branches.md:99). A test covers the notice and the replay (system/kernel/run/branches_test.go:109-115).
- **V8's race rule.**
  - `if (find(canvas.now, item).last !== lasts[n]) lose('that was changed since')` (experiments/core-v8/apps/canvas/cores/canvas.js:114).
  - "Nothing else on the canvas matters to it." (experiments/core-v8/SPEC.md:175).
  - A check draws fifty strokes while the AI thinks, and its answer lands (experiments/core-v8/acceptance/situations.test.js:16-19).
  - V8's second round "passes all 171" independent checks (experiments/core-v8/LEARNED.md:16).
- **Reading:** the old kernel, V8 and the prototype each reached a per-place check. That is better support than the 100% figure.

**Where it strains**
- **The versions disagree on what "changed" means.**
  - The measurement counts writes (proto/time.js:8).
  - The prototype's race compares contents (proto/loop.js:15).
  - V8 compares versions and lets an undo restore the old one: "a change that was itself undone does not stand in the way" (core-v8/SPEC.md:191).
  - **Reading:** after a change and its undo, a write count says time passed and V8 says it did not. The assistant's "A race is the same check" (conv:3913) is therefore not literally what the code does.
- **It is easy to under-declare what was read.** In V8 the AI combines two strokes while you move what one hangs on: "It lands, and the char is 510 wide." (core-v8/SEAMS.md:29-32). V8 names the cause: "moving what a thing hangs on does not count as changing the thing" (core-v8/LEARNED.md:39-40).
- **It is not the person's first definition.** The design doc says time is "How many cores something goes through to be observed" (SKAI-CANVAS.md:91), relative to an observer (SKAI-CANVAS.md:86). The new clock belongs to a place. The assistant says only "This is close to that" (conv:3909). The original remains untested (conv:3110).
- **People do not fit.** "For a person, `t = 0` doesn't mean they'll do the same thing again" (conv:3917).

**What it could become (argued only)**
- One rule for when to reuse an answer, when an act loses, and when to tell an AI that what it holds is old.
- The developer's label becomes "this is everything x reads" (conv:3917).
- **Reading:** prototype cores request every read through the loop (proto/loop.js:10-18), so the log might supply that list without a label.

**What would have to be true**
- Every read goes through the loop.
- "Place" includes everything a position depends on.
- One meaning of "changed" is chosen.

**What would show it wrong**
- An answer changes with no write to anything it is recorded as reading. `drifts` does this on purpose through a hidden counter (proto/loop.js:19; proto/try.out.txt:6).
- Races, caching and "not there" need different meanings of "changed".
- V8's combine case still lands wrongly once the full read list is used.

## B. The record can check a rewrite

**Who said what**
- Person: "the more data that gets recorded the inputs and outputs you can abstract better and keep the same behavior." (conv:3516).
- Assistant: "You can replace what's inside a core with something simpler, run it on the same inputs, and see if the same outputs come back." (conv:3541).
- Person: "you only know that from cooroboration from history" (conv:3726).

**Tested**
- Replay caught a function labelled as repeating that did not: `[[1,"drifts did not repeat"],[3,"drifts did not repeat"]]` (proto/try.out.txt:6).
- "crashes at every line: cuts / wrong  11044 / 0   (20 games, 21 with a loser)" (proto/try.out.txt:5). These are logs cut short in memory (proto/try.js:16), not killed processes.
- The old kernel already recomputes each record and stops on a difference: "journal mismatch at record %d" (system/kernel/run/run.go:414-422).

**Not tested**
- Swapping a core for a simpler one. The assistant proposed it (conv:3545), but no saved program does it.

**Where it strains**
- **Reading:** replay also complains if a core asks for different things on the way: `'went another way'` (proto/loop.js:42). A simpler core that reads less would fail even with the same final answer.
- A wrong label destroys evidence: "**the stroke was gone for good**" (conv:3866). The saved run shows the mark with no path (proto/try.out.txt:7).

**What it could become:** real use becomes the test suite, and a worker can prove a simplification.

**What would show it wrong**
- Useful rewrites nearly always change the intermediate steps.
- Past inputs miss the cases that break.

## C. Keep what an actor was shown beside what it did

**Who said what**
- Person: "What we can know is the emission an actor received and the handle it produced." (conv:1977).
- Person, on making the input the view that was shown: "yes thats a dependency we are willing to die on." (conv:2859).
- Person: "I think this is a fundinmental layer for AI memory." (conv:2978).
- Assistant: "**the foundation for memory, not memory itself**" (conv:2999).

**Tested**
- In the prototype, a replay up to that moment gives back what the human was shown, including the missing X: "true" (proto/try.out.txt:2; check at proto/try.js:9).
- The log writes `x` and `y` before the result exists (proto/loop.js:27).

**Where it failed**
- V9 takes the view from the caller (`/private/tmp/skai-rooms/v9/build/core-v9/cmd/skai/supervisor.go:355-357`). It checks only that the view belongs to the application (:358).
- The assistant reports that a crawler found this gap: "nothing checks that an actor was ever *shown* the view" (conv:3373).
- A revised spec adds "A showing records that this actor was shown this view." (`/private/tmp/skai-rooms/v9r2/attack/SPEC.md`). I found an attacker's model of it, but no build.
- The assistant reported that what an actor was shown changed later in "754 of 2,254" forced cases (conv:3496). I found no saved program or output for that figure.

**Still open**
- The belief test: the AI forms a belief from a drawing, the drawing is erased, and we see whether the AI can tell (conv:3001). I found no sign that it was run.
- The record shows what was offered, not what mattered: "It makes no claim about which inputs influenced a decision." (SKAI-STATE.md:146).

**What would show it wrong**
- The AI cannot find the lost footing by crawling.
- The record grows too fast. Sixty steps made about 1,100 crossings (conv:3870).

## D. Readers who owe nobody agreement

**Who said what**
- Person: "isolation is important. We can compare a spec against the work it did." (conv:527).
- Person: "it can never self report its feelings." (conv:3205).

**Checked in files**
- **A crawler caught a switched definition.** The assistant reports this (conv:3110), and the files agree. The design says time is "How many cores something goes through to be observed" (SKAI-CANVAS.md:91). V7 tested "the fewest steps between them" (experiments/core-v7/SPEC.md:65).
- **Separate workers found the same faults:** three in V4 (core-v4/LEARNED.md:12), three in V7 (core-v7/LEARNED.md:9-10), and the naming fault in V8 (core-v8/LEARNED.md:56-58).

**Reported only in the conversation**
- The attacker's work was rerun and 1,170 of 1,175 lines matched (conv:3256).

**Where it strains**
- Isolation "**can't catch a mistake in the context I hand out**" (conv:3195). Both V7 workers followed the wrong definition (conv:3192).
- The decomposer took "state is local" literally and found a fix (conv:3486). The assistant dropped that fix after the person's next correction (conv:3537).

**What it could become:** each spec rule points to the person's own words, and a reader asks "*which of your words did nobody use?*" (conv:3506). This was only proposed.

**What would show it wrong:** crawlers mostly return what is already known, or miss drift that the person then finds.

## Cautions for any choice
- Nobody has drawn on this core: "The core has been tested a lot and drawn on never." (core-v8/LEARNED.md:66-67).
- Mass is a warning about small models. V7's rule looked right only because the model "picked that note up again before each of the ten" (core-v7/LEARNED.md:63-65).
- The person's last direction was to save the work (conv:3923). They did not answer the offer to rewrite V9 around the new clock (conv:3919).

# 2. Unknown
- **Whether A holds outside the prototype as one rule.** This needs one implementation serving races, caching and "not there", checked by someone else.
- **Whether the person accepts the assistant's version of A.** They have not replied to it.
- **Whether the assistant knew the old kernel already did this.** It said it read "most of `system`" (conv:25), but never mentions the stale notice.
- **The source of these figures:** 754 of 2,254, 1,170 of 1,175, and 1,085 of 2,595 lost notices (conv:3225). I found them only in the conversation.
- **Whether the saved outputs reproduce.** I did not rerun them.

# 3. Path
1. `conversation.md`, all of it in five parts: who said what.
2. `prototype/`, all seven files: checked the last claims against code and output.
3. `experiments/README.md` and the V4 to V8 `LEARNED.md` files: what held and what failed.
4. `priorities.md`, `SKAI-CANVAS.md` (its time, mass and observer sections), `SKAI-STATE.md`, `SKAI-IMPLEMENTATION.md`: the original intent and the definition of time.
5. V9 build in the rooms (`SPEC.md`, `race.js`, `text.js`, `inside.cjs`, part of `supervisor.go`): how a view is recorded.
6. V9 second-round attack room (spec changes, `INTENT.md`, some runs): whether showings were built.
7. `git log`: order and dates.
8. V8 `canvas.js`, and parts of its `SPEC.md`, `SEAMS.md`, situation checks and random test: what "changed since" means.
9. Parts of V7's `SPEC.md` and `SEAMS.md`: which time was tested.
10. `system/kernel`: `regions.go`, and parts of `branches_test.go`, `recovery.go`, `run.go` and `process.go`: found the existing stale notice and replay check.
11. `ideas/concurrent-branches.md`, in part: the reason for the stale notice.
12. `.claude/skai/` and the starts of the crawler and decomposer instructions: how isolation is enforced.

I listed the file names in the repository's `writeup/` but opened none of them.
