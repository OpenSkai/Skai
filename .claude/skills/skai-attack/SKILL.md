---
name: skai-attack
description: Try to break a Skai spec before anyone builds it. Use when a spec is written or changed, or when the user asks to attack one.
argument-hint: <run name> <path to SPEC.md> [what you want from it]
---
Attack a spec: $ARGUMENTS

1. Write `INTENT.md` in a temporary folder: what the user wants, in their own words where
   you have them, quoted. Mark what is your reading. This is the only context the attacker
   gets, and a mistake here is one nobody downstream can catch.
2. Make the room: `.claude/skai/room.sh <run> attack SPEC.md INTENT.md`
3. Start the `skai-attacker` agent. Tell it the room's path and nothing about what you
   suspect.
4. When it is back, judge by its runs and not by its message: `.claude/skai/runs.cjs check
   <room>/runs.jsonl <room>/SPEC.md`, then run its programs again in a copy of the room and
   `runs.cjs compare` the two.
5. Decide which outputs are wrong, and tell the user: input, output, and why you call it
   wrong. That judgement is yours, so say so.
