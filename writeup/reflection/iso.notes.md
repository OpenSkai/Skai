Line references are `C:n` for `conversation.md`. `exp/` means `experiments/` in the repository. Times in the conversation are UTC; git times are five hours earlier.

# 1. Answer

## Assumptions to correct first

- **"Mass was a dead end you called before the tests did" (assistant, C:2982) does not match the order of events.**
  - The assistant reported the failure first, at 01:29: "a note with ten others built on it does not outweigh the newest note" (C:1932), and "my formula ranks some things wrong" (C:1955).
  - The person's "I think mass in its current form is wrong" came at 01:30 (C:1973). The independent checks came at 01:34 (C:2071).
  - Mass was also the person's idea: "importance is mass" (C:1520) and "its a function of what references it" (C:1557). What the person did supply was the reason to drop it: "we cannot determine what either actor considers important" (C:1975).
- **"You said it plainly earlier" (assistant on whitespace, C:2702) is half the story. The person changed position.**
  - 00:08: "The whitespace is marks" (C:1183).
  - 00:11: "i want to describe it as the absense of something. not something itself" (C:1225).
  - 02:45: "no the white space is marks. remember we made the distinction earlier" (C:2694-2696).
  - The assistant took all the blame. The design doc still says "absence of something" (`SKAI-CANVAS.md:212`).

## Shape of the work

- One evening, 20:32 to 04:24 UTC (C:5, C:3964).
- By my count, the person wrote about 4,000 words and the assistant about 36,600.
- V1 to V3 came from Codex. V3 was "Cut off by the limit" (C:489). The assistant took over from V4.
- Local spec and build commit times:

| Version | Spec | Build |
|---|---|---|
| V4 | `3057df90` 16:46 | `7ff4720e` 17:15 |
| V5 | `126a73e3` 17:15 | `338279a0` 17:56 |
| V6 | `84e958e6` 19:54 | `aa64d6bb` 20:15 |
| V7 | `415d8494` 20:17 | `10eeed45` 20:36 |
| V8 | `f3cd8bfd` 20:45, revised `3550e979` 21:09 | `bdcfd47a` 21:24 |
| V9 | `d87c59cb` 22:00, revised `0d240bee` 22:32 | round one only, `fb5d0cbb` 22:27 |

- V4 to V8 are pushed; `origin/skai-2.0` is at `a0783eeb`. There are no `origin/experiment/*` branches here, so V9 and the separate spec and round commits are local only.

## Ways of working that found things out

**Two workers who cannot see each other.** This was the person's correction. The assistant had said "I'll do the work myself instead of spawning workers" (C:515). The person: "no id rather you spawn workers. isolation is important" (C:527).
- V4: "Two workers who could not see each other's work named the same three weak spots" (`exp/core-v4/LEARNED.md:12`).
- V7: "Both workers found all three" (`exp/core-v7/LEARNED.md:9-10`).
- V8: "Both workers found it separately" (`exp/core-v8/LEARNED.md:58`).
- First-run scores: V4 105 of 108 (C:598), V6 98 of 103 (C:1895), V7 138 of 141 (C:2075), V8 141 of 143 (C:2304), V9 103 of 104 (C:3385; also commit `0d240bee`).
- The limit of it, in the assistant's words: "it can't catch a mistake in the context I hand out, because everyone gets the same one" (C:3195).

**Writing "it is wrong if" before building.** V7 failed its own list: "A situation comes out in the wrong order | **Yes**, three ways" (`exp/core-v7/LEARNED.md:15`).

**Attacking the spec before trusting a build.**
- "It took under four minutes and found these before the build was done" (C:3233). It reported three flaws (C:3225-3227).
- One is visible in the code: any new act by an actor clears its loss, `last.delete(arrived.function)` (`/private/tmp/skai-rooms/v9/build/core-v9/chunks/race.js:71`).

**An independent reader (crawler).**
- It found that V7 tested the wrong definition of time (C:3110).
- It also found that nothing checks an actor was shown the view it names (C:3373). The code only checks that the view is a valid one: `if !a.states[input] || !s.givesView(a, core)` (`v9/build/core-v9/cmd/skai/supervisor.go:358`).

**Tiny throwaway examples.**
- The "hi" and single `h` scripts (C:2417-2540) moved the model faster than V8's 5,201 inserted lines (`a0783eeb`). That comparison is my judgment.
- They are only as good as their setup. V7's idea was first "confirmed" by a small model that "won only because the model picked that note up again before each of the ten" (`exp/core-v7/LEARNED.md:63-65`).

**The person asking for something concrete.** "i need something hard. Whats a small example we could try" (C:2409-2411). "okay lets make it smaller" (C:2499).

**Runs instead of opinions.**
- The person's rule: "it can only report the test inputs and outputs and the function signatures" (C:3205).
- The assistant then reran the attacker's work: 1,170 of 1,175 lines were identical (C:3256). I did not check this.

## What cost time or misled

- **The assistant changed a definition without saying so.**
  - Design doc: time is "How many cores something goes through to be observed" (`SKAI-CANVAS.md:91`).
  - V7 spec: "**Time** from a handle to another is the fewest steps between them" (`exp/core-v7/SPEC.md:65`).
  - It later admitted "I tested the wrong definition of time" (C:3110). So the person's version was not tested in V7.
- **The assistant cut Pencils up wrongly in V5.**
  - "the split was mine" (C:771).
  - "Ten conversations ran 12 processes and used 644 MB" (`exp/core-v5/LEARNED.md:16-17`).
- **Known problems were not carried forward.**
  - V6: things placed from a combined item "do not follow the new word" (`exp/core-v6/SEAMS.md:73-74`).
  - V8 presents the same thing as its headline open question (`exp/core-v8/LEARNED.md:3-6`).
- **The assistant agreed quickly, then built the agreement into a design.**
  - By my text search, about 19 of its 176 messages contain "you're right", "I had it wrong" or similar.
  - It accepted the decomposer's rule at 03:36 with a test (C:3490-3498). It dropped it at 03:39, before testing the replacement: "I'm dropping both" (C:3537).
  - It asserted "You can't store the crossing itself" (C:3774). The person said "yes you can" (C:3791), and it reversed.
- **V9 was specified, revised, built once, checked and attacked twice, then set aside.** "I won't build round two of the current one" (C:3545).
- **The person's messages are often ambiguous, and direction changed mid-build.**
  - "wait no. idk what u mean by this" (C:2016) goes both ways.
  - The V9 "I don't understand" rule was added after both workers had started (C:2949).
- **Direct questions went unanswered, and work went on with defaults.**
  - Undo was asked at C:1924 and C:1961, then assumed: "That settles my earlier undo question, unless you object" (C:2247).
  - Never answered: whether attachments follow (C:2381), whether Studio comes next (C:3130), and whether to push the skills (C:3335, C:3377, C:3415). The skills are still untracked in git.
- **The fence first blocked workers' own reports.** "I only tried ways to break *out*. I never checked that a worker could still report *in*" (C:3476). It still blocks some work: from this crawler role, `lean` failed with "could not read settings file" and shell here-documents failed.
- **Promises not yet kept:**
  - "I'll fix the README and design doc when I push V9" (C:3130). V9 is not pushed.
  - `exp/README.md:15` still says "Losing, undo and history all work", while V8's own table says "**Partly**" and "**Two gaps**" (`exp/core-v8/LEARNED.md:21-22`).
  - `SKAI-CANVAS.md` was last changed in `800aabc5`, before V6. It still lists mass under Agreed (lines 84-102).
  - V7's held-back situations "were never run" (`exp/core-v7/LEARNED.md:68`).

## What kept coming back

**The end point was largely in the starting document.** `SKAI-STATE.md` was committed in `294c8a29`, before this work. The writer should not present these as new:

| Late "discovery" | Already in `SKAI-STATE.md` |
|---|---|
| Cores can be rerun, actors only recorded (C:2538, C:3651) | "Neither a human nor an LLM is a core… During replay, the core receives the recorded response" (:35) |
| V9's flaw: a core reading things mid-run (C:3699) | "file contents, human input, and model output enter through recorded emissions" (:33) |
| The log is a write-ahead log (C:3791) | "The supervisor's first effect is to log what arrived" (:45) |
| Record what was offered, not what was seen (C:2008) | "The frame tells us what was available. It makes no claim about which inputs influenced a decision" (:146) |
| Operations in front of the core (C:3514, C:3539) | search, mount, unmount, dispatch (:80-85) |

The assistant noticed part of this: "I also think this is where you started… I'd drifted away from that" (C:3539).

Other things that returned:
- **Relative place and attachments.** V8: "Nearly all of it has one cause: places are relative" (`exp/core-v8/LEARNED.md:39`). V9 left out "Moving and placing" (V9 `SPEC.md:200`), so this was avoided, not solved.
- **Whose is it?** Observers were one handle in V7 (`exp/core-v7/LEARNED.md:25`), and frames without an owner came in V8 round one (`exp/core-v8/LEARNED.md:59`).
- **Caching.** The person: "coming up again and again which might be fundimental to a core" (C:2904).
- **Studio was put off every time.**
  - V4, V5, V6, V7 and V8 all exclude it (`exp/core-v4/SPEC.md:211`, `core-v5:180`, `core-v6:191`, `core-v7:112`, `core-v8:231`), and so does V9 (`SPEC.md:201`).
  - Priority 1 is "Unify frontend and backend work in one effect loop" (`priorities.md:3`).
  - V8: "tested a lot and drawn on never" (`exp/core-v8/LEARNED.md:67`).
- **The first bugs found are still there.** The 20:34 review said one failed Claude call kills a conversation (C:27-38). The last commit touching `system/` is `bc1937fc` (Dec 17), and the step limit is still `Steps: 100000` (`system/host/studio/program.go:117`).

## How each changed the design

**The person:**
- The new design replaces the old kernel (C:100).
- The program decides when to flush (C:427), and flush and checkpoint are one thing (C:459).
- State is separate from its projections (C:851), and a mark is the smallest unit (C:1124).
- A process bounds memory (C:744).
- Races: "Let them race and then invalidate the emission if they lose" (C:2205).
- Handle as input, function, output (C:2389-2393). "combine takes one input" (C:2459).
- "always" is only a claim backed by history (C:3726).
- "The log stores dynamic things" (C:3791). Time is a parameter (C:3876).
- Isolation, and no self-reports from workers (C:527, C:3205).

**The assistant:**
- A stroke instead of a rectangle (C:92).
- Explicit routing (C:86). The person did not rule on it; the assistant listed it as its own choice (C:543).
- A handle is named by its hash (C:1792).
- You lose only if the thing you are changing has changed (C:2219), and a loss is itself a handle (C:2221).
- "Removed things stay where they were, marked 'gone'" (C:2311), which "fixed four faults of the first round at once" (`exp/core-v8/LEARNED.md:35`).
- "Wrong if" lists, situations and public writeups.

## Tested, argued, open

**Tested by independent checks (I did not rerun these suites):**
- V4: one sync per stroke, down from ten (`exp/core-v4/LEARNED.md:6`).
- V5: all or nothing at every kill step (`exp/core-v5/LEARNED.md:5-7`).
- V6: 103 checks pass (`exp/core-v6/LEARNED.md:15`). "Less than half the supervisor" (`exp/README.md:13`) flatters it. For the same features it is about 824 lines against 1,300, and part of that is dropped concurrency (`exp/core-v6/SEAMS.md:106-109`).
- V8: 171 checks pass, and a stroke saves 2,250 bytes with 11 things and 2,262 with 2,001 (`exp/core-v8/LEARNED.md:16, 24`). The supervisor is slightly bigger than V7's: 696+220 lines against 710+182 (`exp/core-v8/SEAMS.md:103-104`).

**Tested only by its author: the last prototype.**
- I reran `try.js` and `time.js` and got the same figures, including "11044 / 0" (`try.out.txt:5`).
- The assistant's own caveat: "it runs in memory, and I wrote both the code and the tests" (C:3851).
- The "crashes" are a log cut short and replayed in memory: `Skai.replay(…s.log.slice(0,c)…)` (`try.js:16`). No process or disk is involved.
- "0 writes → 100% of 26,056" (`time.out.txt:12`) is true by construction. `open` returns `this.places[y]` (`loop.js:25`), and only `put` changes `places` (`loop.js:32`). It confirms the code, not the idea of time.
- The developer's labels are still a table in the code (`loop.js:21`), not in the log. The assistant said so (C:3869).
- Replay runs whatever core code is loaded now (`loop.js:26, 44`). V9 kept each core's code in its handle (V9 `SPEC.md:61-65`), so that was lost.

**Only argued:**
- "A race, a stale cache and 'not there' are then all one thing" (C:3915).
- "Your race rule falls out of `Allowed s`" (C:3615). In `Op.lean:32-33` the before and after states are written by hand. No transition is modelled. I could not run Lean.
- That this is a base for AI memory. The person: "a fundinmental layer for AI memory" (C:2978). The assistant: "the foundation for memory, not memory itself" (C:2999).
- Search as a crawler that hands back one handle (C:3032-3044).

**Open:**
- What happens to attached things when something is combined or removed.
- The person's own definition of time.
- What whitespace is.
- Letters made of several strokes (V9 `SPEC.md:200`). Skipping along one chain read about 6,000 handles instead of 24 (C:2486).
- Log growth: 60 steps made about 1,100 crossings (C:3870).
- Undo in the new model.
- A V9 spec rewritten around the log. It was offered (C:3919), and the person asked for writeups instead (C:3923).
- A real pen stroke.

## What to do differently (each rests on something above)

1. Put one real Studio stroke through before another core version. The crawler ranked this fourth and the assistant agreed (C:3122, C:3126). Nobody has decided it.
2. Reread `SKAI-STATE.md` before each spec, and mark each rule as kept, changed or dropped.
3. Quote the person's exact words in specs, not a retelling. The attacker's `INTENT.md` already does this.
4. Attack the spec before building it.
5. Carry every open problem forward as fixed, accepted or tested. This is now written into the loop (`.claude/skills/skai-loop/SKILL.md:19-22`).
6. Update `SKAI-CANVAS.md` and the README with each version.
7. For the assistant: when the person contradicts something they said earlier, show both lines and ask. Test a new idea before dropping the old one.
8. For the person: answer the one blocking question, or say "your call", so defaults are chosen and not drifted into.
9. Have someone other than the author test the last prototype, on a real disk with real kills.

# 2. Unknown

- What the crawler, attacker, builder and checker actually wrote. The conversation has only the assistant's retelling. Their raw reports would be needed.
- Which V9 check failed (103 of 104). The conversation never says, and I found no results file.
- Whether the test suites pass today. I did not rerun them.
- Whether the first two Think bugs still reproduce. I only saw that no commit has touched `system/` since.
- Whether `Op.lean` and `Rel.lean` compile. The assistant says so (C:3589); the fence stopped me from checking.
- What the person thinks of the defaults chosen for them (undo, explicit routing, attached moves following).
- Why Studio kept being put off. No line gives a decision.

# 3. Path

1. Room and repository listings, `git log`: to see what exists.
2. `conversation.md`, all 3,972 lines, in five parts.
3. `prototype/`: all seven files, then reran `try.js` and `time.js`.
4. `experiments/README.md`, `priorities.md`, and `LEARNED.md` for V4 to V8: the claims made in public.
5. `SKAI-CANVAS.md`: to compare agreed ideas with what was tested.
6. Branch logs for V1 to V9: order and times.
7. V7 `SPEC.md`; `SEAMS.md` for V5 (first 90 lines), V6, V7 (most) and V8; V8 `DIRECTIONS.md`: time definition, recurring problems, line counts.
8. V9 room: `SPEC.md`, `race.js`, part of `supervisor.go`; the diff between its two specs; its `AMBIGUOUS.md`.
9. `SKAI-STATE.md` in full; `SKAI-IMPLEMENTATION.md` by search only: what was there at the start.
10. `.claude/` agents, fence, README and loop skill: which rules became tools.
11. `v9r2/attack/INTENT.md` and the line count of `runs.jsonl` (1,245).
12. `system/` (`turn.star`, `session.go`, `program.go`) and a search of `pencil.js`: whether the first findings still stand.
13. A word count and a search for "you're right" in the conversation.

I listed the repository's `writeup/` folder by name only and opened nothing in it.
