# Looking back on the Skai experiments, V4 to V9

This covers one evening's work, about eight hours. Codex wrote V1 to V3, and the assistant took over at V4. `C:n` is a line in `conversation.md`. This was written from a reader's notes on the conversation, code and git log. That reader reran the last prototype but not the V4 to V9 test suites.

## In short

Independent checks and tiny examples found the most. The most time went on designs built from a hasty agreement or a loose retelling. Much of the end point was already in `SKAI-STATE.md` at the start. No version has carried a real Studio stroke.

## What found things out

- **Workers who could not see each other.** The assistant planned to do the work itself. The person corrected it: "isolation is important" (C:527). In V4, V7 and V8, separate workers found the same faults. The limit is that a mistake in the shared brief reaches everyone.
- **Writing "it is wrong if" before building.** V7 failed its own list: situations came out in the wrong order, three ways.
- **Attacking the spec early.** By the assistant's account, one attack on V9 took under four minutes and found three flaws before the build was done.
- **A reader from outside.** It found that V7 had tested the wrong definition of time.
- **Very small examples.** The person asked for "something hard", then "smaller" (C:2409, C:2499). In the reader's judgment, the one-letter scripts moved the model further than V8's 5,201 added lines. But a small model also wrongly "confirmed" V7's idea, because of how it was set up.

## What cost time or misled

**The assistant:**

- It changed the meaning of time without saying so. The design doc counts the cores something passes through to be observed. V7 counted the fewest steps between handles.
- It split Pencils badly in V5. Ten conversations ran 12 processes and used 644 MB.
- It agreed too fast, then built on the agreement. It accepted one rule with a test, then dropped it three minutes later, before testing the replacement (C:3490–3537).
- It let known problems drop. V6 recorded that things placed from a combined item do not follow the new one. V8 presented this as its main open question.
- It left documents wrong. The experiments README says losing, undo and history "all work". V8's own results say "partly" and "two gaps". `SKAI-CANVAS.md` still lists mass as agreed.

**The person:**

- Some messages could be read two ways, and direction changed mid-build. One V9 rule arrived after both workers had started.
- Direct questions went unanswered, including undo, whether attached things follow, and whether Studio comes next. The assistant went on with defaults.
- They changed position on whitespace: first marks, then "the absense of something", then marks again (C:1183, C:1225, C:2694). The assistant wrongly took all the blame.

**Both:** mass was the person's idea. The assistant reported that it ranked things wrongly. The person then called it wrong and gave the deeper reason: we cannot know what either actor considers important (C:1975). The assistant later credited the person with calling it first, which is not the order of events.

V9 was specified, revised, built once, checked and attacked, then set aside.

## What kept coming back

- **The starting document.** `SKAI-STATE.md` already said that people and models are recorded, not rerun; that outside input enters through the record; that arrivals are logged first; and that a frame shows what was available, not what influenced a decision. The evening tested and sharpened these ideas. It did not discover them.
- **Relative places and attachments.** V8 traced nearly all its open trouble to these. V9 left them out, so they were avoided, not solved.
- **Ownership and caching.** Whose view is it, and what may be reused?
- **Studio.** Every spec from V4 to V9 excluded it, though joining frontend and backend is priority one. No recorded decision explains why.
- **The first bugs.** An early review said one failed Claude call kills a conversation. No commit has touched `system/` since.

## Who changed the design

**The person:** one flush that is also the checkpoint, state kept apart from its projections, marks as the smallest unit, letting changes race and invalidating the loser, a handle as input, function and output, and a log that stores what is dynamic.

**The assistant:** strokes instead of rectangles, handles named by hash, losing only when the thing you are changing has changed, and removed things staying in place marked "gone". That last one fixed four V8 faults at once. It also chose explicit routing, which the person never ruled on.

## Where things stand

**Tested by independent checks**

- V4: one disk sync per stroke, down from ten.
- V5: all or nothing at every kill step.
- V6: 103 checks pass.
- V8: 171 checks pass, and saving a stroke costs about the same with 11 things or 2,001.
- V9, round one: 103 of 104. The failed check is not named.

**Tested only by its author**

- The last prototype. The reader got the same figures on rerunning it. But it runs in memory, and its "crashes" are a shortened log replayed. Its "0 writes" result follows from how the code is written, so it says nothing about the idea of time.

**Only argued**

- A race, a stale cache and "not there" are one thing.
- The race rule follows from the Lean model. The model has no transitions, and the reader could not run Lean.
- This could be a base for AI memory.

**Open**

- What happens to attached things when something is combined or removed.
- The person's definition of time, and what whitespace is.
- Undo in the new model.
- Letters made of several strokes.
- Log growth: 60 steps made about 1,100 crossings.
- Replay uses whatever core code is loaded now. V9 kept the code in the handle.
- A V9 spec rewritten around the log.

## What to do differently

1. Put one real Studio stroke through before building another core version.
2. Reread `SKAI-STATE.md` before each spec. Mark each rule kept, changed or dropped.
3. Quote the person's exact words in specs.
4. Attack the spec before building it.
5. Carry every open problem forward as fixed, accepted or tested.
6. Update the README and design doc with each version.
7. Have someone else test the last prototype, on a real disk with real kills.
8. **Assistant:** when the person contradicts themselves, show both lines and ask. Test a new idea before dropping the old one.
9. **Person:** answer the blocking question, or say "your call".
