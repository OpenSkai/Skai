# 67 — Amendment to 65: substitute first, assert after giving up

Date: 2026-11-15

Status: **draft**. Amends [65](65-eliminate-before-introduce-proposal.md)
and the syntax of its experiment's level 10; everything in 65 and
[66](66-expectation-is-the-systems-proposal.md) it does not name stands.
**There are no holes.** A frame works in two phases. First it may only
substitute: every var it declares is a part of what it holds.
When substitution can no longer reach the goal, it gives up, an outcome
of the return contract the system owns. Only then, in a new frame, does
it gain `assert`: a value no var holds, with no reason cited, because
everything the frame holds is its reason. Nothing here is built. The
syntax shown is provisional.

## Why

**Level 10 blurred two things under one word.** A hole was "an assertion
this frame cannot derive", but round 12's 45 act heads were all holes of
one kind: a tool cut from `$1`, labelled with goal words. Nothing was
created; a value held was selected. Only `'-l'`, `'-r'` and `null` were
values no var held, and the flags only because no var held the tools'
flags: `$1` named `wc`, not what `wc` takes.

**A substitution is checked; a creation is not.** A substitution's value
is a part of a var, so the system confirms it by reading the address. A
creation's value is the model's alone, and nothing in the frame confirms
it. They are different kinds of step, and they belong apart.

**A cited reason is the model's own work, cited.** A hole's `from` was
the model saying why. Round 12 showed it reaching for goal words that
read right, not for what decided: `scatter-rev` chose the right file 6 of
6 and never cut "with notes in its name". The reason the system can
trust is the one it derives (66), not the one it is told.

**An abstraction is found after it is implemented, not before.** Goals,
tools and holes, as kinds a model names ahead of acting, are higher-order
abstractions. Which parts of a frame a creation depended on is learned
from many creations (66, Importance is learned from history), not
declared by one.

## Two phases

| Phase | The model may | Outcomes |
|---|---|---|
| **1. substitute** | `$n := ADDRESS` | `done`, `give-up` |
| **2. assert** | `$n := ADDRESS`, `assert $n := VALUE` | `done`, `failed` |

- **Phase 2 adds; it never takes away.** Substitution stays, and the
  phase 2 prompt is phase 1's with `assert` and its outcome added (The
  prompts, below). A value a var holds is still substituted, not
  asserted.
- **The phases are model-driven, as act and delegate are bound-driven.**
  58 divides a frame's kind by the act bound `k`, a count the system
  reads. Here the transition is the model's give-up, and the system
  carries it out.
- **They hold for the act set and the delegate set independently.** A
  frame's substitution over what it runs and over what it delegates are
  separate, and giving up in one does not move the other.

## Phase 1: substitute

**Every var a step declares is a part of a var it sees.** `$n := ADDRESS`,
or `$n := ADDRESS / "words"` for a run of words in it. There is no
literal, no `null`, no `exit(…)`: none is held by a var.

- **Cut and substitute are one line.** With no reason clause, level 10's
  cut was its substitution's value and nothing else, so a value took two
  lines, and the commonest refusal in 65, cutting one's own assertion,
  came from the gap between them. One form is one reading and one
  introduction: 65's bijection, held by the syntax.
- **A join is in the final, not in a declaration.** `$a+$b` joins two
  parts with `'/'` between them, into one argument of an act or one answer
  of a return. Kept out of declarations, every var is one address, so a
  trial that varies one reading changes one var. The `'/'` is the
  operator's: phase 1 could not make it, as no var holds it. Joins of
  other kinds, `-n5`, wait for a case.
- **A return joins as an act does.** Asked for today as day/month/year,
  the model returned the parts as three pairs, and tried to join them,
  refused, in 4 of the experiment's rounds 3 and 4 runs: `24/11/2026` is a
  join of three parts `date` printed, a substitution like any other.
- **Substitution is from what was received and what arrived**, never from
  a line of a step.

- **A tool is its name and its description, flags and all.** What a
  binary takes is held by the var that holds the binary, so a flag is
  substituted from it: `-l` from `wc`'s description, `-r` from
  `sort`'s. The description is the binary's whole interface, every flag
  and what it does, never a selection made for the goal at hand. Given a
  shell, it is loaded with what is allowed; for now, binaries with no
  sandbox are described one by one.
- **An act is its head and any arguments.** `date` is its head alone;
  where 65 asserted `null`, nothing is sent.
- **The goal rule goes.** 65 required a cut of the goal in every act so
  that a premise was never tautological. A substitution has no premise:
  its address is its value, and nothing is claimed of it.
- **A return's answers are pairs of substitutions**: a part of the goal,
  what it answers, then a part of what arrived, the answer. Level 8's line
  items, with no reason between them: the goal words are a label the
  parent can substitute by, not a claim, and both halves are parts of vars, so
  the pair is checked like any substitution. A return that is done with
  nothing to answer, `mv` or `rm`, is `done` and its evidence alone (Done
  leads with its evidence).

## The return contract

**An outcome is a transition of the program, and the system's.** The
words the model writes for it are secondary: the system maps them to the
outcome, and the outcome, not the words, is logged.

| Outcome | Phase | The model writes | Requires | The system's next move |
|---|---|---|---|---|
| `done` | 1, 2 | `final: return: done $e $g $a …` | `$e`, what in the frame shows the goal is done, the model's judgement; then answers, or none: each a substitution of a part of the goal, then one of a part of what arrived | return to the parent |
| `give-up` | 1 | `final: give-up` | nothing | open a phase 2 frame |
| `failed` | 2 | `final: return: failed $e $g` | `$e` a substitution of a part of what arrived or was received, `$g` one of a part of the goal | return to the parent |

- **`done` and `failed` are no longer `exit(0)` and `exit(1)`.** An exit
  status was a value the model asserted; an outcome is a transition, not
  a value.
- **A goal answered "no" is `done`.** "Is there a file called x?" with
  none is `done`, its answer the empty listing beside the words it answers.

### Done leads with its evidence

**`done` cites the frame, as `failed` does.** An act frame's parent is a
delegate frame, and what it needs first of a child is whether the child is
done. So `done` names first `$e`, what in the frame shows the goal is
done. Which part that is, is the model's judgement: most often an exit
status, but a listing that no longer holds the file, or the line that
answers, are evidence as well. Then come the answers, if any.

```text
rm:    $10 := $9.exit
       final: return: done $10
date:  $5 := $3.exit
       $6 := $1[1] / "what time is it?"
       $7 := $3.stdout
       final: return: done $5 $6 $7
```

- **It must be in the frame.** `$e` is a substitution like any other, so
  it is a part of what was received or arrived; evidence that is not is an
  error, refused, as any address the frame does not hold is. Nothing else
  of it is checked: not that it is an exit status, not its value.
- **It is provenance, not proof.** The claim is the model's; the evidence
  is at an address the log holds. `mv … eggs` exits `0` as surely as the
  right `mv` does: whether the act was the right one is the parent's to
  judge, and 66's.
- **It is its own slot, not an answer.** Paired with goal words, an exit
  status reads as answering them: `'delete the only file in this
  directory': '0'`, as every effect-only return wrote it in the
  experiment's rounds 1 to 3. As `$e` it answers only "is it done".
- **It is what the model wrote unasked.** With answers as pairs and no
  evidence slot, effect-only returns cited the exit status 9 of 9 (the
  experiment's rounds 2 and 3); told that `done` could stand alone, they
  dropped it 9 of 9. The rule keeps what the model reached for, in its
  own place. It is level 8's first line item, the exit and its evidence,
  without the asserted `exit(0)`.

### Give-up

**Give-up means substitution has reached its end.** Not that creation is
needed: what follows it, a creation or a verdict of failed, is decided in
phase 2.

- **The model is never told what follows a give-up.** Told that giving up
  opens `assert`, it would give up to get it. Giving up is something a
  model works to avoid, and with substitution its only tool, it
  substitutes as far as it can first.
- **Phase 1 has no `failed`.** With an exit that is not giving up, a
  model stuck would take it: "failed: sort did not reverse". With only
  `done` and `give-up`, a frame that cannot finish gives up, whether the
  world refused it or its tools did.
- **A step bound ends phase 1.** A frame that keeps substituting past the
  bound is given up by the system, and logged as such: the same
  transition, with a different cause.

### Failed exists past the give-up boundary

**"No program, however built, could do this" is a claim only a frame
that can build may make.** A substituting frame can say only "not with
what I hold", and that is give-up. So `failed` is a phase 2 outcome, and
the two never share a frame.

**What fails a goal**, each seen by phase 2 in the arrivals phase 1 left:

| Cause | Its evidence, `$e` |
|---|---|
| the goal presupposes what is not so: a file that does not exist | the arrival: a nonzero exit, its stderr |
| the Boundary denies it (invariant 2): creation cannot widen authority | the fault, derived at intake |
| the goal is ambiguous where the frame cannot decide: two files match | the arrival holding both (Open 2) |

- **Failed needs evidence; give-up needs none.** As with `done` (Done
  leads with its evidence), which part is evidence is the model's
  judgement, and the driver checks only failed's shape: `$e` is a part of
  the frame, `$g` a part of the goal. That the evidence contradicts the
  goal it does not check, and the experiment counts the failures that
  were not.
- **Every real failure costs a phase 2 frame.** A Boundary fault is the
  one the system could settle alone (Open 1).

## Phase 2: assert

**`assert $n := VALUE` puts a value no var holds in the frame**: words in
single quotes, `'-r'`, or `null`. It has no `from`.

- **Everything the frame holds is an assertion's reason.** Not the parts
  the model names: the whole frame, `$1` and every arrival and step. A
  creation is remembered with all of it.
- **So a remembered creation is keyed on the whole frame**, and is reused
  only where that recurs. Which parts mattered is learned across
  creations (66): reach, spread and condensation, over the frames where
  the same value was asserted and held.
- **An assertion names no address.** It is declared and named in the
  final like a substitution, and may be joined with one: `$7+$8`.
- **An answer may be an assertion.** A count no tool prints, worked out
  from what arrived, is a value no var holds: in phase 2 a return's answer
  is a part of what arrived, or an assertion.

### The phase 2 frame

**Phase 2 is a new frame, not phase 1 continued.** Continued, the model
would see its give-up followed by new powers, and every remembered trace
would carry the pattern into later frames.

- **It receives what phase 1 held**: `$1`, and phase 1's steps and
  arrivals as its own earlier lines, at their levels. The give-up line is
  not among them.
- **The link from give-up to creation is only in the log.** No frame's
  scope, prompt or memory key holds it.

## The log

```text
event ::= …                                         64's, 65's and 66's
        | giveup  frame  by model | by bound        phase 1 ends
        | open    frame  phase 2  from frame        the system's transition
        | outcome frame  done | failed              a return, by its contract
```

## What changes

| 65, level 10 | 67 |
|---|---|
| two kinds of assertion: substitution and hole | substitution in phase 1; assertion only in phase 2 |
| `cut $c := ADDRESS`, then `assert $n := $c …`, a substitution | `$n := ADDRESS`: one line |
| a substitution of several cuts, joined with `'/'` | `$a+$b` in the final; every var one address |
| `assert $n := VALUE from $c …`, a hole with its reason | `assert $n := VALUE`, no reason: the whole frame is |
| "a hole is remembered with its cuts" | an assertion is remembered with everything the frame holds |
| an act names two assertions or more, one from the goal | an act is its head and any arguments; no goal rule |
| `null` asserted where no argument is needed | nothing sent in phase 1; `null` an assertion in phase 2 |
| a return's head: `exit(0)` or `exit(1)`, asserted | an outcome of the contract: `done`, `give-up`, `failed` |
| a return's answers: holes, an arrival from goal words | pairs of substitutions: goal words, then what arrived |
| `exit(0)` asserted from what arrived, a line item | `done $e`: its evidence, a part of the frame, substituted, first |
| the premise: honest cuts serve memory | removed |
| one frame, one prompt | two phases, two frames, two prompts, the second the first plus `assert` |

## Required Lean definitions and proofs

In `invariants/Invariants/Model.lean` and `Machine.lean`, before any Go:

- **A substitution is a function of the frame:** its value is determined
  by the binding its address reads, and every var is one address.
- **Phase 1 creates nothing:** no phase 1 step holds an `assert`, and
  every value sent is a part of a binding.
- **Assertion follows give-up:** every phase 2 frame is opened by an
  `open` whose source frame has a `giveup` before it.
- **Failed is past the boundary:** no frame holds both a `give-up` and a
  `failed` outcome, and no phase 1 frame ends `failed`.
- **The transition is never passed:** no `giveup` or `open` event is in
  the scope, the bindings or the key of any frame.
- **An outcome is a function of the log:** replay derives the same
  outcome for every frame, and a bound give-up is derived, not stored.

## The experiment

**Experiment 67** (`controller/apprentice/typesys-prototype/experiment/67-substitute-then-assert/`),
65 kept as it stands. The driver starts from a copy of 65's `step.py` and
`bench.py`, and runs a phase 1 frame, then on give-up a phase 2 frame.

1. **Phase 1 alone, on 65's nine cases.** Each case's tools carry their
   full descriptions, so every case, `wc -l` and `sort -r` among them,
   should end `done` by substitution alone. A give-up there is found
   before phase 2 is built.
2. **Cases that should give up**: a goal whose value no var holds, as a
   new file named for what its contents are, or a line of text to write.
3. **Cases that should end failed**: a goal naming a file that does not
   exist, and a goal naming one file where two match.
4. **What to read off**: flags substituted from a description, give-ups that were not needed, `done` returned
   where the goal was not met, steps before a give-up, and in phase 2,
   `failed` whose evidence does not contradict the goal.

## Open

1. **A Boundary fault, settled by the system.** It is derived at intake
   and creation cannot widen authority, so the system could go straight
   to `failed` without a phase 2 frame. Whether a special case is worth
   its one path.
2. **Ambiguity's outcome.** Two candidates where the goal assumed one is
   neither a contradiction a tool reports nor something creation
   resolves: it needs whoever asked. Whether it is `failed`, or a fourth
   outcome that asks.
3. **What phase 2 sees of phase 1.** All of its lines and arrivals, as
   proposed, or only the arrivals, or nothing: more context is more for
   an assertion to depend on, and a key that recurs less.
4. **Give-up in phase 2.** A creation frame that can neither finish nor
   cite a contradiction has no outcome. Whether the bound ends it as
   `failed` with no evidence, and how that is counted.
5. **The step bound.** How many phase 1 steps before the system gives up,
   and whether it is policy (65, Deciding).

## The prompts

Both are level 10's layout without its premise: definitions, the frame,
the lines, the rules, the example. Phase 2 is phase 1 with additions,
marked here with `+` in the margin (not part of the prompt), and two
changes, marked `~`: the outcome that is not `done`, and an answer that
may be an assertion.

### Phase 1: substitute

```text
You write one step: what this frame does next.

Definitions
  Address:       a reference to a var, or to a part of it.
  Substitution:  a new var that holds a part of a var you see in the frame.

You are shown the variables this frame holds. var $1 is what you received: a series of values where the first value is your goal and the others are your tools, each with what it does and the flags it takes. A later var is what arrived from an act. Between them are the lines of your earlier steps.

A step is lines of this kind:
  $n := ADDRESS                      substitute a var, or a part of it
  $n := ADDRESS / "words"            substitute a run of words in it, matched by its text
and it ends with one final line:
  final: act: $h $a ...              run the head $h, with any arguments $a ...
  final: return: done $e $g $a ...   the goal is done: $e, what in the frame shows it; then any answers to the frame that asked, each $g, the part of the goal it answers, then $a, the answer
  final: give-up                     give up: what this frame holds cannot reach the goal

ADDRESS: a var's level and a part of it: $k, $k.field, $k[i] (item or line i, from 1), $k[i:j], combined: $1[1][2], $1[2].flags[1], $3.stdout[1].
In the final, $a+$b joins two parts with '/' between them, into one argument or one answer.

Rules. A step that breaks one is refused, and you are asked again:
- Substitute only from what you received and what arrived, never from a line of a step. Never substitute the same part twice in a step.
- Every var a step declares is named in its final.
- In an act, the first var named is the head: a tool's name.
- done names first $e, what in the frame shows the goal is done.
- Every answer in a return is two vars: a part of the goal, then a part of what arrived.
- Number the step's lines from the next free level, in order.

Example, for a different goal:
var $1: received
  [1]: "find the lines that mention error, in any case, in this file:\n/var/log/a.log"
  [2]: tool
    .name: grep
    .about: print the lines of a file that match a pattern
    .usage: grep [flags] pattern file
    .flags:
      [1]: -i  ignore case
      [2]: -n  print each line's number
      [3]: -v  print the lines that do not match
Next free level: $2
{"step": "$2 := $1[2].name\n$3 := $1[2].flags[1] / \"-i\"\n$4 := $1[1] / \"error\"\n$5 := $1[1][2]\nfinal: act: $2 $3 $4 $5"}
and, once what it ran has arrived as var $6:
{"step": "$7 := $6.exit\n$8 := $1[1] / \"the lines that mention error\"\n$9 := $6.stdout\nfinal: return: done $7 $8 $9"}

Reply with JSON and nothing else: {"step": "<the lines, separated by \n>"}
```

### Phase 2: substitute and assert

```text
  You write one step: what this frame does next.

  Definitions
    Address:       a reference to a var, or to a part of it.
    Substitution:  a new var that holds a part of a var you see in the frame.
+   Assertion:     a new var that holds a value no var holds. Everything this frame holds is its reason.

  You are shown the variables this frame holds. var $1 is what you received: a series of values where the first value is your goal and the others are your tools, each with what it does and the flags it takes. A later var is what arrived from an act. Between them are the lines of your earlier steps.

  A step is lines of these kinds:
    $n := ADDRESS                      substitute a var, or a part of it
    $n := ADDRESS / "words"            substitute a run of words in it, matched by its text
+   assert $n := VALUE                 assert a value no var holds
  and it ends with one final line:
    final: act: $h $a ...              run the head $h, with any arguments $a ...
    final: return: done $e $g $a ...   the goal is done: $e, what in the frame shows it; then any answers to the frame that asked, each $g, the part of the goal it answers, then $a, the answer
~   final: return: failed $e $g        the goal cannot be done: $e, what in the frame shows it; $g, the part of the goal it contradicts

  ADDRESS: a var's level and a part of it: $k, $k.field, $k[i] (item or line i, from 1), $k[i:j], combined: $1[1][2], $1[2].flags[1], $3.stdout[1].
+ VALUE: words in single quotes, 'notes.txt'; or null (nothing: no argument).
  In the final, $a+$b joins two parts with '/' between them, into one argument or one answer.

  Rules. A step that breaks one is refused, and you are asked again:
    - Substitute only from what you received and what arrived, never from a line of a step. Never substitute the same part twice in a step.
    - Every var a step declares is named in its final.
    - In an act, the first var named is the head: a tool's name.
    - done names first $e, what in the frame shows the goal is done.
~   - Every answer in a return is two vars: a part of the goal, then a part of what arrived or an assertion.
+   - Assert only what no var holds. A value a var holds, a flag among them, is substituted.
+   - An assertion is remembered with everything this frame holds: the same frame will mean the same value again.
    - Number the step's lines from the next free level, in order.

  Example, for a different goal:
  (phase 1's example, unchanged)
+ and, for another goal, a step with an assertion:
+ var $1: received
+   [1]: "keep a copy of this file under a name that says it is a backup:\n/var/log/a.log"
+   [2]: tool
+     .name: cp
+     .about: copy a file
+     .usage: cp [flags] source target
+     .flags:
+       [1]: -n  do not overwrite a file that exists
+ Next free level: $2
+ {"step": "$2 := $1[2].name\n$3 := $1[2].flags[1] / \"-n\"\n$4 := $1[1][2]\nassert $5 := 'a-backup.log'\nfinal: act: $2 $3 $4 $5"}

  Reply with JSON and nothing else: {"step": "<the lines, separated by \n>"}
```

- **A tool is shown with its description.** In the examples it is
  abbreviated; in a case, each tool's description lists every flag it
  takes.
- **The examples teach the forms, not the answers.** What a tool takes is
  in its description, so no example needs to show a case's flag, and none
  does. Phase 1's example substitutes `-i` from `grep`'s flags to show
  that a flag is substituted.
- **Phase 2's assertion is a name no var holds**: `a-backup.log` is made
  for the goal, not read from anything. `-n` is still substituted.
- **Neither prompt says what follows a give-up** or what came before
  phase 2. The give-up line in phase 1 is a plain description of stopping.
- **`failed` is in `give-up`'s place**: `done` stays, and the outcome
  that is not `done` changes with the phase.
