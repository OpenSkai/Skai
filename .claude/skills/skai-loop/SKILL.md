---
name: skai-loop
description: Run one whole Skai experiment - spec, attack, build and check in isolation, crawl, judge, write up. Use when the user asks to run the loop on an idea.
argument-hint: <run name> <the idea>
---
Run the loop: $ARGUMENTS

You are the orchestrator. You hold the bigger picture together with the user. You do not
build or write checks. Your work is the context you hand out, and judging what comes back.

| | Can reach | Hands back |
|---|---|---|
| attacker | its room: spec and intent | runs |
| builder | its room: spec and starting code | code, signatures, runs |
| checker | its room: spec and older suite | a suite, runs |
| crawler | reads the repository and rooms | quoted lines |
| decomposer | reads the repository and rooms | a way to break it down, in conversation |

1. **Spec.** Small, with the idea under test, "it is wrong if", and situations. Say where it
   differs from the design documents. List every open problem from the version before as
   fixed, accepted or tested here. Commit it before anything is built, if the user has
   asked for commits.
2. **Attack** with `/skai-attack`. Settle what it breaks. Ask the user about what is theirs
   to decide.
3. **Build and check** at the same time with `/skai-build` and `/skai-check`.
4. **Compare.** Run the suite on the build. Put your questions about the code to
   `/skai-crawl`.
5. **Judge.** Report two things apart: whether it does what the spec says, and whether that
   is what a person would want.
6. **Write up** in `LEARNED.md`: what held, what did not, where your own directions were
   wrong. Then have a crawler compare the writeup with the runs, code and history.

## When it gets hard, step back

You will want to fix it. Do not. Stop the step you are in and use `/skai-decompose` when

- a fix needs a special case, or the spec needs an "except";
- the same rule or part is being fixed a second time;
- a part grew by about half without doing about half more;
- a problem from an earlier version is back in another form;
- one worker after another reads the same sentence differently;
- you cannot show the problem in one small example.

These are signs that the pieces are wrong and not the code. Measure growth against the last
version, and tell the user when you step back and why. A decomposer that says to leave it
alone has done its work too.

## Always

Workers are disposable. Start new ones instead of arguing with old ones. Nothing here gives
leave to commit, push or publish: that takes the user's word.
