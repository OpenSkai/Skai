# Agentic programs

Date: 2026-11-25 (as `act-programs.md`; renamed, with delegate programs added, the same day)  
Status: draft. **Act programs are built** (`act/`, `cmd/skyra-act`, library act-0.2) and tested in
[experiment 73](https://github.com/skyraOS/skyra/blob/4e60092717a1a61285ea4c836085188187a7b821/controller/apprentice/typesys-prototype/experiment/73-act-programs/README.md).
**Delegate programs are in the library** (act-0.3: `delegate`, bound by frame kind) and not yet
run; experiment 74 is to run them. Experiment 73 runs on experiment
[67](https://github.com/skyraOS/skyra/blob/4e60092717a1a61285ea4c836085188187a7b821/controller/apprentice/typesys-prototype/experiment/67-substitute-then-assert/README.md)'s
`ls`/`cat` setup. Builds on the substitution syntax of 67–72 and on
[28](../next/28-types-observations-checks.md)'s choice of `go.starlark.net`.
Comes from the branch-local discussion in
[goal stacks and local signals](../../ideas/goal-stack-and-local-signals.md).

## Two kinds

An agentic program is a frame's step written in Starlark against the skyra
library. It comes in the frame's own kind, the dimension 69 set beside the
substitute and assert phases:

| Kind | A frame that | Its program may call | It may not |
|---|---|---|---|
| **act** | holds k tools or fewer | `tools.<name>`: the frame's own tools | delegate |
| **delegate** | holds more than k tools | `delegate(...)`: children, each with a narrower goal and fewer tools | call any tool |

The rest of this note up to [Delegate programs](#delegate-programs) is the act
kind, as built. The library binds a program's names by the frame's kind, as it
binds tools by the frame's tools, so a delegate program cannot name a tool,
and an act program cannot name `delegate`.

## The rule

> **An act program is a step written in Starlark. It can do what a run of
> steps could do, and nothing more.** Every value it passes to a tool or a
> return is a handle: a part of what the frame received or of what arrived.
> Every tool it calls is one the frame holds. Each run is recorded as the
> steps it stands for, in today's syntax, and the existing checker reads
> those steps.

Starlark makes the steps cheaper to write. It does not change what counts as
evidence, who may act, or what the checker accepts.

## Why

In experiment 72, requests went on loops rather than on judgement. Codex
spent 22 requests paging one 2,111-entry listing, and Opus's frame 15 read a
16-page PDF one page per request. One command per step makes every loop a
round trip through the model, and every round trip resends the whole frame.

Plain Starlark would undo the discipline that 67–72 built. A model writing
Python types `"/Users/.../notes"` as a string, and a made-up value is
indistinguishable from an observed one. So the library, not the language,
is what the model writes against: the only way a value can reach a tool or a
return is through a handle.

## Not a procedure

[`procedures.md`](procedures.md) defines a procedure as wiring: a Merkle DAG of
calls, with no code in the body, and its refinements in CEL. An act program
is something else. It is computation inside an act frame, written live by the
model, with effects only through the frame's own tools. CEL stays where it
is, for checks and refinements: pure expressions that always terminate.
A delegate frame gets a delegate program, not an act program: parents still
only orchestrate.

## Handles

A handle is a pair: an **address** (`$1[1][2]`, `$4.stdout[3]`) and the
**value** at that address. Only the library makes handles.

| Written | Gives | Recorded address |
|---|---|---|
| `received` | the handle for `$1` | `$1` |
| `held(n)` | an arrival this frame holds | `$n` |
| `h.field` | a field of a record | `$k.field` |
| `h[i]`, `h[i:j]` | an item, or a run of items | `$k[i+1]`, `$k[i+1:j]` |
| `h.lines()` | the lines of a text, as a list of handles | `$k[1]`, `$k[2]`, … |
| `words(h, "error")` | the words, if they are a run of words in `h`; else `None` | `$k / "error"` |
| `a + b` | two handles joined with `/` | `$a+$b` |

Indexing is zero-based, as Python-trained models expect. The recorded address
is one-based, as the step syntax is. The runtime converts between them.

**Plain values are allowed for control, never for output.** `len(h)`,
`h.text` (the value as a plain string), comparisons and plain strings can
steer loops and conditions. Tools and finals accept only handles, so nothing
computed from a plain value can leave the program. `handle + "x"` is an error.
Branching on content and then choosing among existing handles is the same
choice a model makes today when it picks which part to substitute.

## Tools

The frame's tools are bound as functions on `tools`, and only those:
`tools.ls(...)`, `tools.cat(...)`. Their arguments must be handles. A flag is
substituted from the tool's description, as it is now:
`words(received[1].flags[3], "-a")`.

A call is one act. It returns a handle on the arrival, `$n`, with `.exit`,
`.stdout` and `.stderr`. A non-zero exit is an arrival, not an exception;
the program can test `r.exit.text != "0"`.

## Finals

A program ends in one of the following:

| Call | Is | Recorded as |
|---|---|---|
| `done(evidence, goal_part, answer, ...)` | the goal is done | `final: return: done $e $g $a ...` |
| `give_up()` | nothing held can reach the goal | `final: give-up` |
| falling off the end | the program has run, and the model writes the next step | nothing more |

The rules for a return are unchanged. The evidence comes first. Each answer
is a pair: a part of the goal, then a part of what arrived. Falling off the
end lets a program list a directory, stop, and let the model look at the
listing before writing the next step. `intermediate`, `assert` and `failed`
are left out of the first version. Experiment 73 has no delegation and no
phase 2.

## How a run is recorded

The runtime writes lines as the program runs. Before each tool call, it
writes the head's substitution, a substitution for each argument, and
`final: act: ...`. The arrival becomes the next held var. A final writes its
substitutions and its final line in the same way. A handle that the program
only looked at is not written as a line, because a line exists only when a
final names it.

For the goal *"which file in this directory mentions eggs:\n.../m"*, with
`ls` as tool 2 and `cat` as tool 3:

```python
goal = received[0]
d = goal.lines()[1]
listing = tools.ls(d)
for name in listing.stdout.lines():
    r = tools.cat(d + name)
    if words(r.stdout, "eggs"):
        done(r.exit, words(goal, "which file"), name)
give_up()
```

This is recorded as:

```text
$2 := $1[2].name
$3 := $1[1][2]
final: act: $2 $3
var $4: arrived
$5 := $1[3].name
$6 := $1[1][2]
$7 := $4.stdout[1]
final: act: $5 $6+$7
var $8: arrived
...
$13 := $12.exit
$14 := $1[1] / "which file"
$15 := $4.stdout[2]
final: return: done $13 $14 $15
```

Each recorded step goes through the existing checker as it is produced. A
step the checker refuses stops the program at that point.

**Replay** is the program re-run. Starlark has no clock, randomness or files.
Given the same arrivals, a program produces the same lines. The trace records
the program's text and its sha256, the library version, and the arrivals. A
replay re-runs the program against the recorded arrivals and checks that it
writes the same lines. This covers decisions made on values that were never
written as lines: the program text is the record of how those decisions were
made.

## When a program fails

| Cause | Code | What stands |
|---|---|---|
| a literal or plain value passed where a handle is required | `literal` | the calls before it |
| a recorded step refused by the checker | the checker's code | the calls before it |
| a Starlark error: syntax, type, or an index out of range | `starlark` | the calls before it |
| the call cap or the execution step cap reached | `calls`, `steps` | the calls before it |

In each case, the calls that ran stay recorded as steps, and their arrivals
stay held. The frame then shows the code, the message and the line of the
program, as a refusal does now. The model writes the next step, and this
counts as an attempt. The error messages teach the model the library. For
example: "literal path not allowed: derive it from `$4.stdout`."

## Bounds

- **k bounds tool types**, as now: the tools in `$1`. A program cannot make
  the frame hold more tools.
- **Calls per program**: 32 to start with. The trace records the actual count.
- **Execution steps**: `go.starlark.net`'s `SetMaxExecutionSteps`, at about
  10⁶, stops runaway loops.
- **Program text**: 8 KB.
- **The step bound** (six in 67) counts model replies, not calls.

## Telling the model

The prompt's library section is generated from the builtins: each one's
signature and docstring, followed by this frame's bound tools, so the prompt
and the runtime cannot drift apart. It carries a version number, and the trace
records it. A step is either lines in today's syntax or a program:
`{"program": "..."}` beside `{"step": "..."}`. Experiment 73 compares a
baseline, lines only, with a condition where both are allowed.

## Runtime

There is a Go helper, `skyra-act`, built on `go.starlark.net`. It runs one
program and speaks line-delimited JSON. The driver sends the frame's held
vars and the program. The helper replies with one call request at a time:
`{"call": "cat", "args": [addresses]}`. The driver checks the step, runs the
tool with its existing path guard, and returns the arrival. At the end, the
helper sends the final or the error. Tool execution, path checks and the
checker stay in the driver, so the helper holds no authority. It only
computes.

## Open questions

- **Returning a collection.** When a tool takes many inputs, one call gathers
  them into one arrival, and one answer covers it:
  `r = tools.cat(*[d + n for n in names])`, then `done(r.exit, g, r.stdout)`.
  This works within today's rules, but the answer does not mark where each
  input starts. For answers spread over many arrivals, the rules already
  allow pairing one part of the goal with each: the rule forbids substituting
  a part twice, not naming a var twice. A step can declare the goal part once
  and name it in every pair, `done $e $g $a1 $g $a2 $g $a3`, as GPT-6.1-Sol did
  in experiment 73's round 3. Whether `done()` should accept a list,
  `done(e, g, [a1, a2, ...])`, for programs to do this directly, is still open.
- **Unrecorded reads.** Is the program text enough provenance for a branch
  taken on `h.text`? Or should every handle the program reads also be
  recorded, in a lighter form than a line?
- **Calls per program against k.** Whether the call cap should scale with the
  branch-local bound in the ideas note.
- **Zero-based in the program, one-based in the record.** Whether this
  confuses the model when a refusal quotes the recorded address.

## Delegate programs

Not built. Agreed in outline on 2026-11-25; to be tested in experiment 74, on
72's engine (delegate frames, the scheduler, k) with 73's toy cases, at k=1
and k=2.

> **A delegate program is a step written in Starlark that can only make
> children.** It sequences them, reads what they return, and decides what
> next. It never touches the world: the paper's rule that parents only
> orchestrate, held by what the program can name.

`delegate(goal, tools)` opens a child frame. The goal is a handle, a part of
what the parent holds, as a child's goal is a substitution today. The tools
are handles on tools in the parent's `$1`, strictly fewer than the parent
holds, so authority only narrows. A child holding k tools or fewer is an act
frame, and may write an act program in turn. "One leaf per file", which Opus
wrote by hand in 72's frame 6, becomes:

```python
for name in listing.lines():
    delegate(d + name, [cat])
```

Each child's goal traces to an arrival, so the split keeps provenance without
creating a goal.

**It is the same pause.** A tool call pauses the program until the runtime
returns an arrival; `delegate` pauses it until the child's frame returns, and
the return is the arrival. The runtime runs the child, as it runs a tool; the
library still holds no authority. Each `delegate` is recorded as the
delegation step it stands for, and the checker reads it.

**k is the dial.** With `ls` and `cat`, k=1 makes the root delegate and each
child act; k=2 lets the root act directly, the ReAct end of the dial. The same
cases at both measure what structure costs and what it buys.

Decided on 2026-11-25, before building:

1. **`delegate` blocks.** `r = delegate(goal, tools)` pauses the program until
   the child's frame returns, and `r` is the return: 72's "delegate, then
   sleep until it returns". Children run one at a time, so a program's run is
   one line of steps and replays the same. A pending handle and `wait`, for
   children in parallel, can come later beside it.
2. **The return is a handle on the arrival**, in 72's shape. `r.status` is
   `completed` or `failed`, and `r.status.text` is the plain value that steers
   the program, as `.text` is everywhere. `r.answers[i].goal` and
   `r.answers[i].value` hold the pairs, and `r.evidence` the child's evidence,
   all handles, so a parent's final cites them by address, as 72's parents
   cite a child's return. A parent's evidence must be the child's evidence,
   never the child's answer, so evidence always ends at a tool's arrival. The
   checker holds this rule, not the library.
3. **No check-ins inside a program.** A program delegates with no check-in,
   so its recorded delegation step has none, which 72's checker refuses: 74's
   checker accepts it for a program's step, meaning run to the end;
   the child runs to its own end under its own bounds. Check-ins,
   `intermediate`, `continue` and `halt` stay ordinary steps, outside
   programs. A program cannot supervise a long-running child yet; Downloads
   can fall back to steps for that.
4. **Budgets.** Each `delegate` is one call toward the 32-call cap, as a tool
   call is. A child's asks and acts are its own, counted against its own
   bounds and the run's 128-ask cap. While blocked, a program spends none of
   its 1e6 Starlark steps.
5. **One program is one transition**, whatever it calls, for 72's phase bound
   and check-in allowance: the bounds count the model's choices, and a
   program is one. Its calls are still recorded as steps. A check-in
   allowance of N then no longer means N tool calls.

Open, from experiment 74:

- **A failed child's evidence.** In 74's round 2, an `ls` child returned
  `failed`, seeing two files where the goal said one, and its parent wrote a
  `done` citing that child's evidence, the listing, as evidence and answer.
  The checker accepted it: the evidence has provenance, and the checker does
  not ask whether it supports the answer. Whether a parent may finish `done`
  on a failed child's evidence is part of the stricter, relevance-checking
  checker that 73 deferred (73's `sum-cat`), not a rule to add for this case.
- **What a status means.** `completed` says the child finished, not what it
  found; 74's round 1 root read it as a match. The prompt now says so. Whether
  the return should carry more than finished or failed is open.
