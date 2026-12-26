# What the workers were told

Each worked in its own room and saw only what is listed. In the first round none saw another's work, or that it exists.
All were also told: keep any script to about a minute, split slow work and run the parts together, at most two at a time.

## Attackers (two)
The engine's: SPEC.md, INTENT.md and the old canvas core. The page's: SPEC.md, STUDIO.md and INTENT.md. "Do what the words say, and take every situation
and every *it is wrong if* through it." Their runs changed the contract before anything was built.

## Engine builder
Has SPEC.md, the v1 engine with its Go tests, a frozen copy in `v1/`, and Codex's `runtime.go` for reference. Turn it into what
SPEC.md says, in the order of the plan's steps: records, sessions, views and Studio's process; the worker; authority; scenes and `seen`; retries across
sessions; patches and following. Keep it runnable after each. Replace, do not wrap.

## Engine checker
Has SPEC.md and the v1 acceptance suite. Make it a suite for SPEC.md. The program is `SKAI3_BIN`.

## Studio builder
Has SPEC.md, STUDIO.md, Studio's source, and Codex's Swift bridge and page protocol for reference. Build Studio's side, the launcher and the
packaging, and a scripted check of the real window for the orchestrator to run.

## Page checker
Has SPEC.md and STUDIO.md. A suite for `ink.js`, which is `SKAI_INK`.

## Later
- Both contracts were changed after the first run on the real build, and each side was sent the same change. The engine's side got the sentence about `SKAI_SUPERVISED` only after the
  halves were joined.
- The viewer: viewer/VIEWER.md, SPEC.md, STUDIO.md and 133 real logs. The measuring script: measure/MEASURE.md, both contracts and both programs. Neither had an independent checker.
- The engine's checker also rewrote the situations kept from version 3's builders, and ran those on the real build. Then it wrote check.sh.
