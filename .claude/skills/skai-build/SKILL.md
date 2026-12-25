---
name: skai-build
description: Have an isolated worker build a Skai spec in its own room. Use when the user asks to build a spec that has been attacked and settled.
argument-hint: <run name> <path to SPEC.md> [code to start from]
---
Build a spec: $ARGUMENTS

1. Make the room: `.claude/skai/room.sh <run> build SPEC.md [starting code]`. Leave out old
   checks, and anything that says what is being checked.
2. Start the `skai-builder` agent with the room's path and anything specific to this build.
   Save that message beside the spec, so the result can be compared with what was asked.
3. When it is back, do not take its word. Run its tests yourself, check its runs with
   `.claude/skai/runs.cjs`, and put what you want to know about the code to `/skai-crawl`,
   not to the builder.
4. Copy the result out of the room if it is worth keeping. A restart can clear rooms.
