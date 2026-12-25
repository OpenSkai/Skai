# Seams

Worst first. By the orchestrator, from the code, the workers' reports and the runs. Version 3's are in [SEAMS-v3.md](SEAMS-v3.md); 3 there is closed, and 1 is
now 3 here.

## 1. Four crashes end the app, however far apart
Studio is started again three times in the life of a supervisor, and the count never goes back. It does what the spec says, and it is not what a person would want. A limit within
a stretch of time would be better.

## 2. A command may run forever
Commands have no time limit, and a supervisor that Studio or stdin asked to end waits for them. Studio itself quits after five seconds, and until the command ends, opening the app again only looks for a Studio that is not there.
What a command prints is collected without a limit, in the process that owns the log. If the supervisor is killed, the command goes on, which STUDIO.md calls wrong. A command that leaves a child holding its
output counts as running. [command.go](command.go). From reading the code, not from a run. The app as built grants no command, so none of this can happen in it yet. **Mend it before granting one.**

## 3. One core can hold up everybody for two seconds, again and again
Cores run one at a time, and everybody waits. A bad one is stopped after two seconds, and nothing stops its actor from sending the next.

## 4. A hung Studio is told to nobody
It is recorded, and written to a file that the person does not see. The plan wanted it surfaced.

## 5. The worker is apart, not locked in
It gets no path to the log, no environment and no files, and the language of cores cannot open any. The operating system would not stop it. The plan left sandboxing for later. Memory is sampled
each millisecond, so a core can pass 256 MiB for a moment.

## 6. What `verify` cannot say
It cannot tell a true output of a command from a false one, whether a stopped step was really stopped, whether a page told the truth, whether the end is missing, or whether a whole log was rewritten. On a slow computer a core near its
two seconds comes out `inconclusive`.

## 7. The engine knows two words of the page
Every scene must have a `view` and a `brush`, also one for `outbox`. [scene.go](scene.go).

## 8. An actor may undo its own edit after its grant is gone
Permission is asked for changing what others left, and the last to leave it was the actor. It is in the spec, and it may surprise somebody who takes a grant away to stop an actor.

## 9. Everything is in memory, and opening reads all of history
262 ms and 85 MiB at 2,000 strokes, more than version 3, unless that looked after each stroke. Checkpoints were left for later.

## 10. An interrupted command is still a dead end
It stays open forever. Nothing can say "I checked, it was sent". The same as in version 3.

## 11. Three rules for "unchanged"
Erase compares the handle; undo and `put` also ask who left it. The same as in version 3.

## 12. Whoever has stdin can be anybody
`open` takes any name, `human` too, and gives that actor's grants. The plan wanted sessions bound to authorized actors.

## 13. Sentences that can be read in more than one way
The suites accept more than one reading of those in [acceptance/AMBIGUOUS.md](acceptance/AMBIGUOUS.md) and [page/AMBIGUOUS.md](page/AMBIGUOUS.md).

## Where this differs from the plan
- The branch is `skai/v4-claude` and not `skai/v3-merged`.
- `pending` in a scene may name requests that never reached the log. The plan wanted them checked. If one is in the log, it has to be of the same actor and core.
- The architecture map is version 3's, redrawn. Codex's view was not added.
