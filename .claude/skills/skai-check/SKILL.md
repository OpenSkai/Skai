---
name: skai-check
description: Have an isolated worker write checks for a Skai spec without seeing the build, then run them on it. Use together with skai-build.
argument-hint: <run name> <path to SPEC.md> [older suite to start from]
---
Check a spec: $ARGUMENTS

1. Make the room: `.claude/skai/room.sh <run> check SPEC.md [older suite]`. Put nothing of
   the build in it.
2. Start the `skai-checker` agent with the room's path. It can work while the builder does.
3. When both are back, run the suite on the build yourself, with `SKAI_RUNS` set.
4. For each failure decide which is wrong: the build, the check or the spec. Look at the
   input and output, not at what either worker said. If the spec is wrong, change it and
   send both the same change.
