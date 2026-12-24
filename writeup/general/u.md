# What happened

*Written by the assistant in the conversation, December 23, 2026, without reading `iso.md`.*

One day, about eight hours. It began as a review of Skai's kernel and ended at what a
relation is. Nothing in `system/` or `studio/` was changed.

## Before the canvas

The design in `SKAI-STATE.md` and `SKAI-IMPLEMENTATION.md` was meant to replace the kernel.
Its shape came partly from LiquidityTheory, where effects are addressable and all state is
known at the start. Skai lets state be created while it runs, which is harder.

V1 to V3 existed or were under way before the experiments that were kept. The person then
gave the loop to the assistant, on one condition: "spawn workers. isolation is important."

## The versions

| | Idea | What came of it |
|---|---|---|
| **V4** | The program decides when to flush, and flush is the recovery point | One sync for a saved stroke, down from ten. Programs could not use each other's state |
| **V5** | Programs made of programs, one save per action | The saving held. A process for every piece did not |
| **V6** | `mark → char → word → canvas`, in one process | It held. A handle became the hash of how it was made |
| **V7** | Time and mass worked out from how handles were made | The build worked and the rule failed. Mass was dropped |
| **V8** | People, AIs and cores are functions, and they race | Mostly held, in two rounds. Things attached to other things did not |
| **V9** | One shape: `{input, function, output}` | Round one passed 103 of 104 checks. The spec was then found wrong. Not finished |

V4 to V8 are in `experiments/` and pushed. V9 is on its own branches.

## Between V5 and V6: the canvas

The canvas was taken apart in conversation, down to the mark: "the single unit of anything
on a canvas. even the canvas is made of marks." The holder of marks was separated from the
white space, and the white space turned out to be marks as well. That is `SKAI-CANVAS.md`.
It still describes mass as agreed, which is out of date.

## After V7: actors

Mass had tried to compute what matters. It was replaced by recording what an actor was
shown and what they made: "attention belongs to the actor." Two actors reaching for the
same thing race, and the loser is told.

## V9, and what replaced it

The first spec let a core look things up while it ran, and never saved a view, because a
core can be run again. Three things came out of the attack on it and of reading the code:

- a loser might never be told;
- what an actor had been shown could change later, if something had been missing;
- nothing recorded that an actor was shown the view at all.

The assistant's repair needed a new kind of handle and an exception. A new agent, the
decomposer, suggested limiting what a core can see. That worked in a small test, after one
repair, and the person replaced it with something simpler: a core does not look. It emits
what it needs, and a loop does it.

From there, in about an hour: handles are static, relations are crossings, the log stores
crossings, state is overwritten, and time is counted in writes to a place. A 49-line
prototype of that survived a crash after every line. See `../time/`.

## The way of working

It grew alongside. First workers who could not see each other. Then a rule that workers
report runs and signatures, and never opinions. Then a crawler that reads the code instead
of asking its builder. By the end there were five agents (attacker, builder, checker,
crawler, decomposer) and six skills, in `.claude/`, not committed.

## Where it stands

- V9's second spec is committed on its branch and **should not be built**. The loop and the
  log replace much of it.
- The new model exists as a prototype and in these documents. It has no spec.
- The rows for V6 and V8 in `experiments/README.md` claim a little too much, and V7's
  `LEARNED.md` has one wrong fact. These are known and not yet corrected.
- No pen stroke from Studio has gone through any of it.
