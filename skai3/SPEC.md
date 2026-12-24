# Skai 3

This is the whole contract. Words in *italics* are defined here.

## The model

```text
Handle     a value, and references to other handles. Static.
Function   Handle → Handle
Crossing   one time a function was given an input, and what came out: R(f, x, z)
Log        the crossings, in order. The only thing that is authoritative.
State      which handle each place holds, as the log left it.
```

A person, an AI, a core, a command on this machine and the supervisor's own operations are
all functions. Only some can be run again to the same result. A **core** can, and so can the
supervisor's `read`, `change`, `put` and `look`. An **actor**, a **command** and the
supervisor's `authority` cannot: we know only what was observed.

It is **wrong** if any of these turn out true:

1. Something about what was supplied, what acted or what came out cannot be told from the
   log alone.
2. State after a restart differs from state before it, or needs anything run again.
3. A new core needs a change to the supervisor, or the supervisor knows what a stroke is.
4. An action is partly published, or work is lost without a trace.
5. An actor loses though every place it named still holds what it named, or lands though one
   does not.
6. A command runs before its request is synced, or runs again for the same crossing.
7. What one stroke saves grows with the canvas or with history.

## Handles

`{"value": any JSON, "parts": [names]}`. Its name is `h/` and the SHA-256, in hex, of its
canonical JSON, which is RFC 8785: keys sorted by UTF-16 code units, numbers and strings
written as ECMAScript's `JSON.stringify` does. Numbers are finite binary64. Every part names
a handle recorded earlier. A handle has no owner and no history: equal handles are the same
handle, whoever made them.

| Handle | `value` | `parts` |
|---|---|---|
| an actor | `{"actor": name}` | |
| a core | `{"core": name, "source": its source text}` | |
| a command | `{"command": [program, arguments…], "name": name}` | |
| a supervisor operation | `{"supervisor": "look" \| "read" \| "change" \| "put" \| "authority"}` | |
| nothing | `null` | |
| a core's first state | `{"state": core name}` | |
| a later state | `{"act": n, "by": actor name, "put": {place: [was, now]}}` | the state before, then the contents |

`was` and `now` are indexes into that handle's own `parts`, or `null` for an empty place.
Looking like one of these gives a handle no power. Only the log says what acted.

## The log

A file: the line `skai3-log-v1`, then one line for each *entry*:
`<sha256 of body, hex> <body>`. The body is canonical JSON:

```text
{"seq": 1…, "synced": the last entry known to be synced when this was written,
 "handles": [handles not recorded before, parts first],
 "crossings": [crossings]}
```

A crossing is one of

```text
{"n", "f", "x", "z", "after"?, "id"?}   it was run and this came out
{"n", "f", "x", "after"}                it was started. Nothing is known to have come out
{"n", "of", "z"}                        what came out of the started crossing `of`
```

- `n` counts 1, 2, 3… over the whole log. It is the *occurrence*: two crossings with the
  same `f`, `x` and `z` have different `n`. A started crossing keeps its own `n`; the third
  form has an `n` only for its position.
- `after` is the crossing this one follows from. An act and a look have none.
- `id` is the request id, on acts only.
- Each output is written in full the first time its handle appears. After that its name
  is enough to find it in the same log. Handles have no name in the log: it is worked out.

An entry is all of one *action*, or all of it up to a command, or all of it after one. It
is written with one write, so it is there or it is not.

## A core

One file, `<name>.star`, in Starlark, defining `run(input)`. Its handle holds the source, and
it is run from there. It has no `load`, no clock, no files, no chance, and at most 10,000,000
Starlark steps. The input is

```text
x = {"value": "step", "parts": [memory, f, x, z]}
```

its own memory (*nothing* at first) and the crossing it is being told of. First that is the
act: `f` the actor, `x` the frame, `z` what the actor made. `run` gets this opened one level:
`{"value": "step", "parts": [{"handle", "value", "parts"}, …]}`, where the inner `parts` are names.
Nothing in it says what `n` or which request this is. It returns one of

```text
{"value": {"ask": name}, "parts": [memory, request]}           run this, and tell me
{"value": {"done": any, "put": {place: index or None}}, "parts": [contents]}   finished
```

A part is the name of something in its input, at either level, or a new
`{"value", "parts"}`. `put` may be left out. Numbers that are whole arrive as integers.

A core that throws, runs too long, or returns anything else has made
`{"value": {"failed": why}, "parts": []}`. That ends the action, and nothing is put.

## An action

```text
1. R(actor, frame, made)                     the act, with its request id
2. R(core, step[nothing, 1's f, x, z], out)  after 1
3. if out asks:  R(g, …, answer)  after 2,  then R(core, step[memory, g, x, z], out)  after 3, and so on
4. if out is done and puts something:  R(put, …, the next state)  after the last step
```

| Asked | The crossing | Its output |
|---|---|---|
| `read`, request `{"value": {"read": [places]}}` | `R(read, {"value":"now","parts":[state now, request]}, …)` | `{"value": {place: index or null}, "parts": [contents]}` |
| `change`, request `{"value": {"change": n}}` | `R(change, {"value":"now","parts":[state now, request]}, …)` | the state that act `n` of this core made, or *nothing* |
| a command the actor was granted | started, synced, run, then what came out | `{"value": {"exit": code, "output": JSON if stdout is JSON, else text}, "parts": []}`, or `{"value":{"failed": why},"parts":[]}` if it could not be run |
| anything else, or a request that makes no sense | `R(authority, {"value": {"actor", "asked"}, "parts": [request]}, …)` | `{"value": {"denied": why}, "parts": []}` |

`put` is `R(put, {"value": {"act": n, "by": actor}, "parts": [state now, out]}, next state)`.
In the name of a place, `*` stands for the act's `n`. The next state is the only way anything
changes. A core has its own places, and no core sees another's.

After 100 asks the action ends as if the core had failed.

Everything up to `done` is one entry with one sync, however many crossings it has. An act
is not answered before that sync. For a command, the entry that starts it is synced first,
then the command runs without holding anything else up, and what came out begins a second
entry. In between other actions happen, and `state now` may have changed: what the core
read before is only known to have been true then.

## The host

`skai3 -log FILE [-cores DIR] [-grants FILE]`. JSON lines on stdin and stdout, diagnostics
on stderr. Answers carry the request's `id`, and may come in another order when a command is
involved. `-cores` adds to the built-in cores, and replaces those with the same name.
Closing stdin waits for running commands, then exits 0. A log can have one supervisor.

| Request | Answer |
|---|---|
| `{"id","op":"look","by","core","state"?}` | `{"id","state","places":[[place, handle]…],"handles":{name: {"value","parts"}}}` |
| `{"id","op":"act","by","core","frame","made":{"value","parts"?}}` | `{"id","act": n,"done": any,"state": the state it made or null}`, or `{"id","act": n,"failed": why}`, or `{"id","act": n,"unresolved": m}` |
| `{"id","op":"stats"}` | `{"id","syncs","bytes","entries","crossings","open":[n…]}` |
| anything it cannot do | `{"id","error": why}`, and nothing is recorded |

- **look** shows an actor a state, the present one if `state` is left out, and records
  `R(look, {"value":{"to": actor},"parts":[state]}, state)`. It is not synced by itself.
  `places` leaves out empty ones, and is in the order the places were first ever filled;
  within one put, in canonical key order. `handles` has the contents and everything under them.
- **act** needs a frame that this actor was shown: by a look, or as the `state` of its own
  earlier act. Many acts can be made from one frame.
- **A retry** is an act with an id already in the log. If actor, core, frame and what was
  made are the same, the answer is worked out from the log and nothing runs. If they differ,
  it is an error. `unresolved` names a crossing that was started and has no output: still
  running, or interrupted. Once the command ends, the answer is the final one.
- `by` and place names are any text of 1 to 100 characters. An `id` is 1 to 200.

**Authority.** `-grants` is a JSON list of `{"actor","name","command":[…]}`. A command gets
the request's canonical JSON on stdin. It is run directly, not by a shell. The supervisor
decides, and a core only learns of it from the answer.

## Interruption

Opening reads the log, and runs no function. A bad tail that nothing proves was synced is
cut off and reported on stderr. Damage before an entry known to be synced is an error, and
the file is left as it is. What was kept is synced before anything is answered.

A started crossing without an output stays that way. Whether its command ran is unknown,
and nobody can say later. It is in `open`, nothing runs it again, and nothing is put for
it. Acting again is a new act.

`-crash-at N` kills the process at its Nth step (before and after each write, sync,
command and answer), and `-lose-unsynced` first cuts the file to what was synced.

## Reading a log

- `skai3 verify LOG` runs every core and every `read`, `change`, `put` and `look` crossing
  again, from what is in the log, and prints `{"n","recorded","again"}` for each that
  differs, then `{"checked","differ","open"}`. It exits 1 if any differ. It changes nothing.
- `skai3 index LOG` prints, for each function and input, the occurrences and their outputs:
  `{"f","x","observed":[{"n","z"}]}`, `z` being `null` if none is known. It is worked out and never kept.

## The canvas

`canvas.star`. The supervisor does not know any of this. A place `n` holds what act `n` put on
the paper, so its name leads to the gesture. `made` is one of

| `value` | `parts` | |
|---|---|---|
| `{"points":[[x,y],…],"color","size"}` | | a mark. At least two points, a color of `#` and 6 hex digits, a size above 0. It goes in `*` |
| `{"erase":[places]}` | what the actor saw in each | they become empty |
| `{"combine":[places],"as": any}` | what the actor saw in each | they become empty, and `*` gets `{"value":{"as","of":[places]},"parts":[what was there]}` |
| `{"undo": n}` | | put back exactly what each place that act `n` changed held before it |

Points are kept as sent, in the paper's own coordinates. `done` is one of

- `{"landed": place}`, `{"erased":[…]}`, `{"undone": n}`
- `{"lost": why}`: a place it named does not hold what it named. For an undo, a place that
  act changed does not hold what the act left there. `lost/*` gets
  `{"value":{"lost": why},"parts":[what the actor made, what is there now…]}`, so the actor
  sees it in every later state until it undoes the losing act. Nobody else can remove it.
- `{"refused": why}`: it makes no sense, is empty, names a place twice, names a `lost/` place,
  or undoes something that is not this actor's or changed nothing. Nothing is put.

**The rule for a race** is the whole of it: *a place must hold the same handle the actor
named.* Not when it changed, or how often. So a place that changed and changed back counts
as unchanged. What was not named does not matter.

`outbox.star` shows a second core: `{"send": any, "to": name}` asks for the command `name`
with `{"value": the sent value}`, then puts `{"value":{"sent", "answer"},"parts":[]}` in `*`
and is done with `{"sent": place}`, or is done with `{"refused"}` if it was denied.

## Situations

1. Draw a stroke, close, open: the same place, handle and numbers, bit for bit.
2. Draw the same stroke twice from one frame: one handle, two places, and the core's two
   crossings have the same `f`, `x` and `z` and different `n`.
3. A human and an AI draw the same: one handle, and two places that lead to each.
4. Both are shown the same state: the same frame handle. Both erase the same stroke. The
   second is lost, is told so, and finds it in its next look and after a restart.
5. The AI looks, fifty strokes are drawn, its erase of an older stroke lands. Its frame is
   still what it was.
6. Three strokes are combined with `as: {"letter":"h"}`, and that with another into a word. From the word
   every act and frame can be found.
7. Draw, draw, undo, undo, then undo both undos: everything is back and in its first order.
   The AI can undo none of it.
8. The AI sees A. The human erases A and undoes that. The AI's erase of A lands.
9. Same, but the human erases A and draws an equal stroke: a new place. The AI is lost.
10. A core dropped into `-cores` works, and has its own state.
11. A core that throws, loops, or puts a wrong index: nothing is put, and the log shows why.
12. A command runs once. A retry of its act, during, after, and after a restart, does not run it again.
13. A kill at every step, with and without losing what was not synced: every answered act is
    there, nothing is partly there, a retry gives the same answer.
14. A command without a grant is not run, and the core is told.
15. A slow command holds up nobody else's act.
16. A stroke saves as much, within a tenth, on 10 and on 2,000 strokes, with one sync.
17. A log whose recorded core output was altered, with its checksum made right: `verify`
    reports it, and opening does not change it.
18. State after random acts by three actors is the same after a restart, and the same as in a slow
    second version of these rules.
