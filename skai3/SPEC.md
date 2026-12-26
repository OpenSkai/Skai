# Skai 3, log v2

This is the whole contract. Words in *italics* are defined here. It is step 0 of
`merge-plan-revision-1.md`. It grew from the spec of version 1, which is in git: `git show 3ae1a227:skai3/SPEC-v1.md`. Where the two differ, this holds.

## The model

```text
Handle     a value, and references to other handles. Static.
Function   Handle → Handle
Crossing   one time a function was given an input, and what came out: R(f, x, z)
Log        the crossings, in order. The only thing that is authoritative.
State      which handle each place holds, as the log left it.
```

A person, an AI, a core, a command on this machine and the supervisor's own operations are
all functions, and so are Studio and the page in it. Only some can be run again to the same result. A
**core** can, and so can the supervisor's `read`, `seen`, `change`, `put`, `look`, `session` and `authority`. An
**actor**, a **command**, **Studio**, a **page**, and the supervisor's `boot`, `watch` and `terminate` cannot: we know only
what was observed.

It is **wrong** if any of these turn out true:

1. Something about what was supplied, what acted or what came out cannot be told from the
   log alone.
2. State after a restart differs from state before it, or needs anything run again.
3. A new core needs a change to the supervisor, or the supervisor knows what a stroke is.
4. An action is partly published, or something that was answered is not in the log.
5. An actor loses though every place it named still holds what it named, or lands though one
   does not. Or an undo changes something another actor did since.
6. A command runs before its request is synced, or runs again for the same crossing.
7. What one stroke saves grows with the canvas or with history.
8. A core stops anybody else for longer than its budget, or takes the supervisor down with it.
9. Something is said to be known that was only assumed: a view that was sent is called installed, a
   signal is called an exit, a timeout is called a death.
10. A page shows, for a state, something else than a full look at that state has.

## Handles

`{"value": any JSON, "parts": [names]}`. Its name is `h/` and the SHA-256, in hex, of its
canonical JSON, which is RFC 8785: keys sorted by UTF-16 code units, numbers and strings
written as ECMAScript's `JSON.stringify` does. Numbers are finite binary64. Every part names
a handle recorded earlier. A handle has no owner: equal handles are the same
handle, whoever made them. `-0` is `0`. Text that is not valid Unicode, a number that a
binary64 cannot give back (`0.1` it can, `9007199254740993` it cannot), and values nested more than 1,000 deep, have no canonical form: an error from the host, `failed` from a core.

Where a handle below lists contents, `parts` never repeats one: they are in order of first
use, going through places in canonical key order, `was` before `now`.

| Handle | `value` | `parts` |
|---|---|---|
| an actor | `{"actor": name}` | |
| a core | `{"core": name, "source": its source text}` | |
| a command | `{"command": [program, arguments…], "name": name}` | |
| a supervisor operation | `{"supervisor": "look" \| "read" \| "seen" \| "change" \| "put" \| "authority" \| "session" \| "boot" \| "watch" \| "terminate"}` | |
| Studio | `{"studio": [program, arguments…]}` | |
| a page | `{"page": actor name}` | |
| a *scene* | `{"scene": {"view": any, "brush": any}, "pending": [request ids]}` | the state that was shown |
| a *configuration* | `{"log": id, "cores": {name: index}, "commands": [[actor, index]…], "edits": [[actor, core name]…], "studio": index or null, "actor": who Studio is for}` | the cores, commands and Studio it names |
| nothing | `null` | |
| a core's first state | `{"state": core name}` | |
| a later state | `{"act": n, "by": actor name, "put": {place: [was, now]}}` | the state before, then the contents |

What a place holds is written `[index, act]`: an index into that handle's own `parts`, or
`null` for empty, and the act that left it so. A place never filled is `[null, 0]`.
Looking like one of these gives a handle no power. Only the log says what acted.

## The log

A file: the line `skai3-log-v2`, then one line for each *entry*:
`<sha256 of body, hex> <body>`. The body is canonical JSON:

```text
{"seq": 1…,
 "handles": [handles not recorded before, parts first],
 "crossings": [crossings]}
```

A crossing is one of

```text
{"n", "f", "x", "z", "after"?, "id"?, "session"?, "delivery"?, "base"?}   it was run and this came out
{"n", "f", "x", "after"?, "session"?}   it was about to be run. Nothing is known to have come out
{"n", "of", "z"}                        what came out of the started crossing `of`
```

- `n` counts 1, 2, 3… over the whole log. It is the *occurrence*: two crossings with the
  same `f`, `x` and `z` have different `n`. A started crossing keeps its own `n`; the third
  form has an `n` only for its position.
- `after` is the crossing this one follows from in its action. Only what is in an action after its act has one. What follows
  from a command names the started crossing, not the line with its output.
- `id` is the request id, on acts only.
- `session`, `delivery` and `base` say which occurrence this was, and so are not in any handle. See *Sessions and views*.
- Each output is written in full the first time its handle appears. After that its name
  is enough to find it in the same log. Handles have no name in the log: it is worked out.

An entry is all of one *action*, or all of it up to a command, or all of it after one; or one of
the other things below. Reports of pages that came in since the entry before go first in it, and the view that an entry gives
rise to goes last. It is one checksummed line, so it is there or it is not. **Every entry is synced before the next is
written and before anybody is answered**, a view too. So an intact entry proves that all before it were
synced.

## A core

One file, `<name>.star`, in Starlark, defining `run(input)`. Its handle holds the source, and
it is run from there. It has no `load`, no clock, no files, no chance, and at most 1,000,000
Starlark steps. `print` does nothing. What else limits it is under *The worker*. The input is

```text
x = {"value": "step", "parts": [memory, f, x, z]}
```

its own memory (*nothing* at first) and the crossing it is being told of. First that is the
act: `f` the actor, `x` the scene, `z` what the actor made. `run` gets this opened one level:
`{"value": "step", "parts": [{"handle", "value", "parts"}, …]}`, where the inner `parts` are names.
Nothing in it says what `n`, which request or which session this is. It returns one of

```text
{"value": {"ask": name}, "parts": [memory, request]}           run this, and tell me
{"value": {"done": any, "put": {place: held}}, "parts": [contents]}   finished
```

`held` is an index or `None`, and then this act left it so; or `[index or None, act]`, to
say that an earlier act did, which is how an undo restores exactly what was.

A part is the name of something in its input, at either level, or a new
`{"value", "parts"}`. `put` may be left out. Numbers that are whole arrive as integers.

A core that throws, runs too long, or returns anything else (an index out of range too) has made
`{"value": {"failed": why, "returned": it}, "parts": []}`. `returned` is JSON if it can be,
else Starlark's text for it. It is left out if the core did not get to return.

**An action ends** with a core that is done and puts nothing (`{}` is nothing), with a `put`, or with an output
of the form `{"failed": why, …}` from a core, from `put` or from `authority`. Then nothing changes.

## An action

```text
1. R(actor, scene, made)                     the act, with its request id, session and delivery
2. R(core, step[nothing, 1's f, x, z], out)  after 1
3. if out asks:  R(g, …, answer)  after 2,  then R(core, step[memory, g, x, z], out)  after 3, and so on
4. if out is done and puts something:  R(put, …, the next state)  after the last step
```

| Asked | The crossing | Its output |
|---|---|---|
| `read`, request `{"value": {"read": [places]}}` | `R(read, {"value":"now","parts":[state now, request]}, …)` | `{"value": {place: [index or null, act]}, "parts": [contents]}` |
| `seen`, request `{"value": {"seen": [places]}}` | `R(seen, {"value":"then","parts":[scene, request]}, …)` | the same, of the state in the act's scene |
| `change`, request `{"value": {"change": n}}` | `R(change, {"value":"now","parts":[state now, request]}, …)` | the state that act `n` made, if it is one of this core's name, or *nothing* |
| anything else, or a request that makes no sense | `R(authority, {"value": {"actor", "asked", "ask": k}, "parts": [configuration, request]}, …)`, this being the action's `k`th ask | `{"value": {"granted": name}, "parts": [the command]}`, or `{"value": {"denied": why}, "parts": []}` |
| and if it was granted | the command, on the request, `after` that: started, synced, run, then what came out | `{"value": {"exit": code, "output": JSON if stdout is JSON that a handle can hold, else text, "stderr": text}, "parts": []}`, or `{"value":{"unrun": why},"parts":[]}` if it could not be run or was killed |

The core is told of the command and what came out of it, or of the denial, and not of having been granted.
The 101st ask of an action, whatever it asks, goes to `authority`, which answers `{"value": {"failed": why}, "parts": []}`.

`put` is `R(put, {"value": {"act": n, "by": actor}, "parts": [state now, out, each `read` answer of this
action in order…]}, next state)`. (Here a repeated answer is repeated. What `seen` answered is not among them: it was
never about now.) The next state is the only way anything changes.
Its output is `{"value": {"failed": why}, "parts": []}` instead if

- a place that was read no longer holds what the last read of it said, the same handle left by the same act (only possible after a command);
- a new place is badly named, or two names come out the same. In the name of a place, `*`
  stands for `#` and the act's `n`: act 17 puts `*` in `#17` and `lost/*` in `lost/#17`. No other *new* place may have `#` in
  its name. A name as the core gives it is 1 to 100 characters;
- it says that an earlier act left a place so, and that is not true: `[index or null, act]` has to be exactly what this place held in some earlier state of
  this core, `[null, 0]` being what a place held before it was ever filled. The act itself, `n`, may also be said.

**Editing what somebody else left.** Before a `put`, the supervisor looks at each place that would then hold something else, or the same by another act, and at the act that `state
now` says left it as it is. If that act is 0 there is nobody to ask. If every other such act is this
actor's, `put` follows at once and nothing more is written. Otherwise comes first, after the last step,
`R(authority, {"value": {"actor", "act": n, "edit": core name}, "parts": [configuration, state now, out]}, …)`, and its
output is `{"value": {"granted": [the places others left, in key order]}, "parts": []}` if the configuration has
`[actor, core name]` among its `edits`, else `{"value": {"failed": why}, "parts": []}`, which ends the action. Then `put` follows
from it, with the input it would have had. It does not matter who first made what is there, only
whose act left it there. So an actor can undo its own edit after its grant is gone.

A core has its own places, kept under its name whatever its source is, and no core sees another's.

Everything up to the end is one entry with one sync, however many crossings it has. For a command, the entry that starts it is synced first,
then the command runs without holding anything else up, and what came out begins a second
entry. In between other actions happen, and `state now` may have changed. A core that wants
to land anyway reads again.

## Configuration

`skai3 -log FILE [-cores DIR] [-grants FILE] [-actor NAME] [-studio PROGRAM [ARGUMENTS…]]`. `-studio` is the last flag, and takes all that is
after it. `-actor` is who Studio is for, `human` if left out. `-cores` adds to the built-in cores, and replaces
those with the same name. `-grants` is a JSON list of

- `{"actor","name","command":[…]}`: this actor may have this command run. It gets
  the request's canonical JSON on stdin. It is run directly, not by a shell. It cannot be called `read`, `seen` or `change`, and the same name twice for one actor is an error at the start;
- `{"actor","edit": core name}`: this actor may change what others left in this core's places.

Every start writes, before anything else is done, `R(boot, nothing, configuration)`: what was read at
this start. `log` in it is 32 hex digits, chosen at random when the file is made and the same at every boot. It is the
log's *identity*. The core that a name stands for, and every decision of `authority`, follow from the latest `boot`
before them. A log can have one supervisor.

## Sessions and views

A **session** is one connection of one actor. Its name is `s` and the `n` of the crossing that opened
it, so it needs no other record. It ends when its connection does, or the supervisor.

| Opened by | The crossing |
|---|---|
| starting Studio | `R(Studio, {"value": {"to": actor}, "parts": [configuration]})`, started |
| `open`, on stdin | `R(session, {"value": {"to": actor}, "parts": [configuration]}, the actor)` |

A **view** is something to show an actor: a state, and from which state on. Its *delivery id* is the `n` of its crossing,
`R(look, {"value": {"to": actor, "version": 1, "follow": true or false}, "parts": [state, base state?]}, state)` with its `session`, and with `base`, the delivery
id of the view it continues, if there is one. This is the **Prepared** record. It is synced before the view
is sent, and claims only that. A view without a base is a *full look*. One with a base is a *patch*, and is always one that follows.

**Installed** is `R(page, the look's input, the look's output)` with the same `session`, and the
view as `delivery`: the page says that it applied it. An act names the last view its page had installed when the gesture began, as
`delivery`, and this is the same report, so no other is written for it, also if one came and was still waiting to be written. A view with neither report is
one of which nothing more is known. No report proves that a person saw anything. There is no record of sending.

What a view says:

```text
{"id"?, "view": delivery, "session", "core", "state", "base": delivery or null,
 "places": [[place, handle or null, rank]…], "mine": [n…], "handles": {name: {"value","parts"}}}
```

- `rank` counts, over the core's whole history, the places in the order they were first ever filled, from 0; within one put,
  in canonical key order. It never changes. `places` is in order of rank, and a page draws in that order.
- A full look has the places that hold something. A patch has every place that holds another handle in its state than in its
  base state, once, with what it holds in the end, `null` if nothing.
- `mine` has this actor's acts that made a state, up to this state: what it might undo. In a patch, only those after its base.
- `handles` has everything under what `places` names, but stops at a state. In a patch the page may have some of it already.

A page that applies a patch to exactly its base has what a full look at that state has.

**Following.** `look` with `"follow": true` asks to be kept up to date with a core. The first view is a full look.
After it there is at most one *outstanding* view for each session and core: one that follows, is prepared and not reported installed. When
none is outstanding and the core's present state is not that of the last installed view that follows, the next is prepared, as a patch with that
view as base:

- at the end of the entry that ends an action, whoever's, if one is being written, for each such session in the order they were opened;
- else, when a report arrives and the state had moved on meanwhile, in an entry of its own.

A look without `follow` changes nothing of this. A session that ended is not followed any more.

So a view held back costs one sync, at most one for each report. An answer to an act never waits for a view. A new
look with `follow` takes the place of what was outstanding, and is full.

A report is ignored if the session is not one of this connection, the view is not that session's, or it was made before. A report about
an earlier view than the outstanding one is written down and changes nothing else.

## What is said

JSON lines, one connection for each of: the supervisor's stdin and stdout, and Studio's pipes, on which Studio reads file descriptor 3 and
writes 4. Diagnostics go to stderr. Answers carry the request's `id`, and may come in another order when a command is involved.

Studio's environment is the supervisor's own, with `SKAI_SUPERVISED=1` added. That is how it knows that descriptors 3 and 4 are these pipes. Neither the worker nor a command is given it by the supervisor.

| Request | Answer |
|---|---|
| `{"id","op":"open","by"}`, only on stdin | `{"id","session","actor","log"}` |
| `{"id","op":"look","session","core","state"?,"follow"?}` | a view, with this `id` |
| `{"op":"installed","session","view"}` | none |
| `{"id","op":"act","session","delivery","core","by","scene":{"value","parts"},"made":{"value","parts"?}}` | `{"id","act": n,"done": any,"state": the state it made or null}`, or `{"id","act": n,"failed": why}`, or `{"id","act": n,"unresolved": m}` |
| `{"id","op":"stats"}` | `{"id","syncs","bytes","entries","crossings","open":[n…]}` |
| `{"id","op":"close"}`, only from Studio | `{"id","closed": true}`, at once: it is going, and waits for nothing |
| `{"op":"pong","ping"}`, only from Studio | none |
| anything it cannot do | `{"id","error": why}`, and nothing is recorded |

Studio is first told `{"session","actor","log"}`, and now and then `{"ping": number}`, which its *page* answers.

- **look**: `session` has to be one that this connection opened. The view is of the present state, or of `state`, which has to be one
  of this core's and cannot be followed.
- **act** is checked against the log and not against what is connected. `delivery` has to be a
  prepared view, of the `session` named, of this `core`, to the actor `by`, and its state has to be the one part of the scene. The
  value of the scene has the form above. `pending` names requests, none twice, and not this one. It says what else the actor had made and saw. Such a request may have been refused or never have arrived,
and that is no reason to lose this one; but one that is in the log has to be an act of the same actor and core. First of all, the connection
  has to be one for that actor: Studio's, or one that opened a session for it. So an act can be made from an older view, and a
  request that was saved can be sent again on a later connection just as it was, with the session it was made in. The outcome
  is told as an answer, and never as a view of an old state. The answer to an act is always told before any view, on the same connection, whose state has the act in it, if the act was asked for
  on this connection and is not a retry.
- A core that is in the log and no longer in the configuration can be looked at. An act for it is an error, unless it is a retry.
- An **error** is not a crossing: nothing was given to a function. The host is told.
- **A retry** is an act with an id already in the log. If everything else in the request is the same
  handles, session, delivery, actor and core, the answer is worked out from the log and nothing runs. If anything differs,
  it is an error. `unresolved` names a crossing that was started and has no output: still
  running, or interrupted. Once the command ends, the answer is the final one.
- `by` is 1 to 100 characters. An `id` is 1 to 200. A character is a Unicode code point.
- An answer is what the log says. `*` in `done` is not replaced: `act` says what it stands for.

**Limits.** A line is at most 4 MiB, either way for requests and for what a worker returns; views have no limit. Of a longer
one no more than that is kept in memory: it is read to its end and answered with an error, `id` being `null`. A line that is not JSON, or is nested more than 10,000 deep, is answered with `id` `null` too. Requests are taken one at a time from each connection, and those not taken wait
in its pipe. At most 64 acts of one actor wait for commands. While they do, one more request of this actor is answered with the error `busy`, and may be sent again. Someone who does not read what they are
told holds up nobody else: at most 64 answers wait for them, then no more is taken from them until they read. A view that was
not sent yet is not replaced; there is only ever one.

## The worker

All cores run in one other process, a worker, one at a time. It is the same program, has no other files, no environment and
no way to reach the log, and keeps compiled cores between runs. An action may use two seconds of it, added up over all its steps; what a command
takes does not count. It may use 256 MiB; this is sampled from outside, so it can be passed for a moment.

When either is passed, when it returns more than a line may hold, or when it ends, the worker is killed and what it said of
this step is thrown away. The step's output is `{"value": {"failed": why, "stopped": "time" | "memory" | "size" | "exit"}, "parts": []}`, which ends
the action, and the next step gets a new worker. This is an observation and not something the core made: a core cannot
make a handle with `stopped`, and `verify` does not expect it again.

## Studio

The supervisor starts Studio, and never the other way. Studio is not told where the log is.
Starting it is a started crossing, synced before the process is made. What came out is its exit: `{"value": {"exit": code}, "parts": []}`,
`{"value": {"signal": name}, "parts": []}`, or `{"value": {"unrun": why}, "parts": []}`. Nothing else is taken for an exit.

`R(watch, Studio, {"value": {"saw": what, "why": text}, "parts": []})`, with its `session`, records what was
observed of a running Studio. `what` is

- `disconnected`: its pipe ended or could not be written, or it exited. It is there once for every Studio that ran, and always before the exit;
- `silent`: it did not answer a ping within five seconds. It is also said on stderr. Nothing is done about it;
- `back`: it was silent, and something came from it again.

If it is disconnected or said `close`, and has not exited two seconds later, the supervisor kills it: `R(terminate, Studio, …)` with
the `session`, started, synced, then done, and the output `{"value": {"signalled": true}, "parts": []}` or `{"value": {"error": why}, "parts": []}`.
That is not its exit, which is recorded when it is observed.

If Studio said `close`, its exit is wanted, and the supervisor ends, with 0 if Studio exited with 0 and else with 1. If it exits without having said so it is
started again, with a new session, up to three times in the life of a supervisor. If it could not be run at all it is not tried again. After that the
supervisor says so on stderr and ends, with 1. Commands still running are waited for. With `-studio`, stdin is a connection like
before, and closing it ends nothing. Without it, closing stdin waits for running commands, then exits 0.
When it ends, reports not yet written are written.

When the supervisor dies its pipes end. Studio then saves what was not answered, says so, and closes.

## Interruption

Opening reads the log, and runs no function but `boot`. A last line without its newline was being
written: it is moved to `FILE.cut` and reported on stderr. Any other damage, and a `put` that does not follow the
state it should, is an error, and the file is left as it is. What was kept is synced before anything is answered.

A crossing about to be run, without an output, stays that way: a command, a Studio, or a `terminate`. Whether a command ran is unknown,
and nobody can say later. It is in `open`, nothing runs it again, and nothing is put for
it. Acting again is a new act.

`-crash-at N` kills the process at its Nth step (before and after each write, sync,
command, start and answer), and `-lose-unsynced` first cuts the file to what was synced.

## Reading a log

- `skai3 verify LOG` runs every crossing that can be run again, from what is in the log, cores in a worker with the same
  limits, and prints `{"n","recorded","again"}` for each that
  differs. It also checks that each crossing follows from what is before it, as this file says: the same act or answer in a
  step, the request that was asked, the state there was, the core and the decision that the configuration gives, a view that continues
  one that was installed, a report or an act that names a view that was prepared for it. It prints `{"n","broken": why}` for each that does not.
  If a core that came out before is now stopped by a limit, it prints `{"n","inconclusive": which}`.
  Then `{"checked","differ","broken","stopped","inconclusive","open":[n…]}`, `stopped` counting the outputs that say so. It exits 1 if any differ or are
  broken, else 2 if any are inconclusive, else 0. It changes nothing. It cannot tell if a log was rewritten as a whole, configuration
  included, if a page told the truth, if a step was really stopped, or if the end of the log is missing.
- `skai3 index LOG` prints, for each function and input, the occurrences and their outputs:
  `{"f","x","observed":[{"n","z"}]}`, `z` being `null` if none is known. It is worked out and never kept.
- A log of version 1 is not opened. The engine of version 1 reads it, and is in git: see [HISTORY.md](../HISTORY.md).

## The canvas

`canvas.star`. The supervisor does not know any of this. Place `#n` holds what act `n` put on
the paper, so its name leads to the gesture. `made` is one of

| `value` | `parts` | |
|---|---|---|
| `{"points":[[x,y],…],"color","size"}` | | a mark. At least two points, a color of `#` and 6 hex digits, a size above 0. It goes in `*` |
| `{"erase":[places]}` | what the actor saw in each | they become empty |
| `{"combine":[places],"as": any}` | what the actor saw in each | they become empty, and `*` gets `{"value":{"as","of":[places]},"parts":[what was there, one for each place]}` |
| `{"undo": n}` | | put back exactly what each place that act `n` changed held before it, and as whose |

Points are kept as sent, in the paper's own coordinates. `done` is one of

- `{"landed": "*"}`, `{"erased":[…]}`, `{"undone": n}`
- `{"lost": why}`: a place it named does not hold what it named, or is empty. For an undo, a place that
  act changed is not as that act left it: another handle, or the same left by another act. `lost/*` gets
  `{"value":{"lost": why,"by": the actor},"parts":[what the actor made, what is there now…]}`, the
  latter in the order named, without repeats or empty places. So the actor
  sees it in every later state until it undoes the losing act. Nobody else can remove it.
- `{"refused": why}`: it makes no sense, is empty, names a place twice, names a `lost/` place,
  has another number of parts than places, names a handle that the place did not hold in the scene, or undoes something that is not this actor's or changed nothing. Nothing is put.

**The rule for a race** is the whole of it: *a place must hold the same handle the actor
named.* The core asks `seen` first, and then `read`: it was there in the scene, and it is there now. (An undo also asks who left it so, or it could undo what somebody else did since.) Not when it changed, or how often. So a place that changed and changed back counts
as unchanged. What was not named does not matter.

`outbox.star` shows a second core: `{"send": any, "to": name}` asks for the command `name`
with `{"value": the sent value}`, then puts `{"value":{"sent", "answer"},"parts":[]}` in `*`, `answer` being the
value that came back, and is done with `{"sent": "*"}`, or with `{"refused": why}` if it was denied.

## Situations

In these the human and the AI both have a grant to edit the canvas, unless it says not.

1. Draw a stroke, close, open: the same place, handle and numbers, bit for bit.
2. Draw the same stroke twice from one scene: one handle, two places, and the core's two
   crossings have the same `f`, `x` and `z` and different `n`.
3. A human and an AI draw the same: one handle, and two places that lead to each.
4. Both are shown the same state. Both erase the same stroke. The second is lost, is told so, and finds it in its next view and after a restart.
5. The AI looks, fifty strokes are drawn, its erase of an older stroke lands. Its scene is
   still what it was.
6. Three strokes are combined with `as: {"letter":"h"}`, and that with another into a word. From the word
   every act and scene can be found.
7. Draw, draw, undo, undo, then undo both undos: everything is back and in its first order.
   The AI can undo none of it. After a restart, `mine` still says what there is to undo.
8. The AI sees A. The human erases A and undoes that. The AI's erase of A lands.
9. Same, but the human erases A and draws an equal stroke: a new place. The AI is lost.
10. A core dropped into `-cores` works, and has its own state.
11. A core that throws, loops, or puts a wrong index: nothing is put, and the log shows why.
12. A command runs once. A retry of its act, during, after, and after a restart, does not run it again.
13. A kill at every step, with and without losing what was not synced: every answered act is
    there, nothing is partly there, a retry gives the same answer.
14. A command without a grant is not run, and the core is told.
    A log with a changed byte in any line but a torn last one does not open.
15. A slow command holds up nobody else's act.
16. A stroke saves as much, within a tenth, on 10 and on 2,000 strokes, with one sync, also for a page that follows and keeps up.
17. A log whose recorded core output was altered, or whose step was told of another act, with checksums made right: `verify`
    reports it. Neither opening nor `verify` changes it.
18. State after random acts by three actors is the same after a restart, and the same as in a slow
    second version of these rules.
19. The AI erases A and undoes that. The human erases A. The AI undoes its erase again: lost.
20. A core reads a place, runs a command, and puts there. Meanwhile somebody else put there:
    its `put` has failed, and says so.
21. The AI has no grant and erases the human's stroke: the action fails, nothing is put, and the log has the decision. It draws, erases and
    undoes its own without any `authority` crossing.
22. The AI erases A with a grant. After a restart without it, the AI undoes that: A is back. Undoing the undo fails.
23. The human sees A only, B is drawn after. An act from that scene names B, with the right handle: refused.
24. A page follows, draws ten strokes and reports nothing: ten answers, ten syncs, one view. Then it reports: one view more, one
    sync more, with all ten strokes.
25. A view is installed and the report is lost. The next act names the view: accepted, and `verify` finds nothing.
26. An act names a view of another session, of another actor, one that was never prepared, or a scene with another state than the view's: an error, nothing recorded.
27. Three actors act at random and one page follows. After each view it has what a full look at that state has.
28. A core that doubles a list 22 times, one that uses all its steps many times over, and one that returns 5 MB: each is stopped or fails,
    the log says which core and why, and the next stroke lands.
29. Studio exits with 1: it is started again with a new session, and gets a full look. The fourth time, the supervisor ends with 1.
30. Studio closes its pipes and stays: disconnected, terminate, then its exit, in this order.
31. Studio stops reading. An AI's acts on stdin are answered as fast as before.
32. Studio does not answer pings: `silent` is recorded and it is left alone. It answers: `back`.
33. A request is sent, committed, and the answer is lost with the connection. The next session sends it again as it was: the same
    answer, and nothing twice. With another scene, session, delivery or payload: an error.
34. With checksums made right, change a decision of `authority`, take an edit out of the configuration, name another core source, bind
    a session to another actor, or name in an act a view of another state: `verify` reports each.
35. A mark with `[[null,1],[2,3]]` goes all the way to the core, which refuses it.

36. A core puts `[0, 0]`, or says that an act left a place so that did not: its `put` has failed.
37. An act for one core with a view of another: an error.
38. Studio says `close` and stays: it is killed after two seconds, and the supervisor ends.
39. Studio cannot be run: the supervisor ends with 1 at once, and the log says `unrun`.

## What survives

| It stops | After that |
|---|---|
| before the entry of an act is synced | the act never was. If the request survived, sending it again is the first time |
| after the sync, before the answer | the act is there. The same request gets its answer |
| after a view is synced, before it is sent or installed | the log says prepared, and nothing more. A new session gets a full look |
| after a page installed a view, before the report is written | the same. The report is lost, and an act that names the view brings it back |
| after a command or a Studio was started, before its output is synced | it stays open forever, and nothing runs it again |
| after `terminate` is synced | whether it was signalled is unknown |
