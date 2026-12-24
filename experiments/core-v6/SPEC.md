# Skai V6: small cores in one process

This file is the whole contract. SKAI-CANVAS.md explains why. V5, in
experiments/core-v5, is for reference and must not change.

## The one idea under test

A canvas is built from small cores: `mark → char → word → canvas`. They run in
**one process**, together with a part of the supervisor that lives there. How a
handle was made is its type.

It is **wrong** if any of these turn out true:

1. The supervisor is bigger than V5's for the same features.
2. Adding a new kind of thing means changing the supervisor or another core.
3. A hand-drawn word cannot be followed back to the pen gestures that made it.
4. A kill at any step loses or doubles something.

One rule guides every choice: if something can be defined in terms of something
else, do that instead of adding it.

## Handles

```json
{"handle":"h/<sha256>",
 "definition":{"producer":"char@1","dependencies":["h/…","h/…"]},
 "value":{}}
```

- A handle **is** the hash of its definition and value, as canonical JSON (sorted
  keys, no spaces, `-0` written as `0`). Nobody assigns handles. Anyone can check
  one.
- So the same thing made the same way is the same handle, however often it is
  made. A typed `h` exists once.
- `producer` is the core and the application's version. `dependencies` is the
  ordered list of what it was made from, repeats included.
- `value` holds only what that core added. It does not repeat its dependencies.
- Handles never change and are never deleted.

An arriving request becomes a handle too, with producer `input@1`, value
`{"id","op","args"}`, and the acting observer's current handle as its dependency
if there is one. Its `id` is unique, so two identical gestures are two inputs.

## Cores

An application is a directory: `app.json` is `{"name","version","root"}`, and
every `cores/<name>.js` is a core. There is no other list of them. Files a core
needs, such as an alphabet, sit beside it and are loaded once.

```js
module.exports = {
  *make(state, event) { … return { value, parts, hold } },
  add(state, made) { … return state },   // holders only
}
```

- `make` decides. `event` is `{op, args, parts, input}`: `parts` are handles given
  by whoever asked, `input` is the request's handle. It may
  `yield {core, op, args, parts}` to have another core in this application make
  something, and gets back `{handle, definition, value}`. It may
  `yield {read: handle}` for the same thing about an existing handle.
- It returns the `value` it added and the `parts` it used. They become the
  handle's value and dependencies. `hold` is optional: the handles the observer is
  left holding.
- `return {refuse: "reason"}` or a throw ends the whole request. Nothing in it is
  recorded, and no state changes.
- Both functions are pure: no I/O, clock, randomness, or changing their inputs.

### Holders

A core with `add` is a holder. It has a name and a current revision. Each revision
is an ordinary handle whose first dependency is the revision before it, added by
the supervisor, and whose value is only the change. A holder's state is `add` over
its revisions from the first to the current one, both live and after a restart.
There is no second way to build it.

Only the application's `root` is made into a holder instance, under its own core's
name. Observers are the other holders, below.

### Observers

An observer is a holder supplied by the supervisor. Its state is what it holds, and
its revision's value is `{"holds":[…]}` with those handles as dependencies. Every
request names one with `by`, `"human"` if left out, and it exists from its first
use. When a request ends with `hold`, the observer gets a new revision. The host
can also move one directly with `hold`.

Time, mass, distance and layout are **not** in V6. What they need is in the
handles: what refers to what, and which observer's path each input is on.

## The canvas application

| Core | Value | Made from |
|---|---|---|
| `mark` | `{"path":[[x,y],…]}` | the input, when drawn by hand; nothing, when part of an alphabet |
| `char` | `{"letter","at":[place,…]}` | its marks, one place each |
| `word` | `{"text","at":[place,…]}` | its chars, one place each |
| `canvas` | one change, below | the thing placed and the input |

- A `mark` has at least one point, all finite numbers. The first point is always
  `[0,0]`: a path given elsewhere is shifted, and the canvas puts the mark where it
  was drawn. One point is a dot.
- A `char` is one letter. Without parts it uses its alphabet: start from
  `studio/Pencils/letters.js`, and refuse letters it does not have. With parts it is
  made from those marks. `args.at` says where they sit.
- A `word` is one or more letters without whitespace, which is undefined for now
  and refused. Its chars sit side by side without overlapping. With parts it is
  made from those chars.
- Neither brush, color, size nor conversation appears anywhere.

### Places

`{"from":<item or null>,"dx","dy","scale"}`. `dx` is right, `dy` is down, in CSS
pixels at 100% zoom. `null` is the holder's own center. In a char or word, `from`
is always left out. `scale` applies to the inside of the placed thing only, and is
above 0. The position of something inside a placed thing is the thing's position
plus `scale` times its place inside.

### Canvas operations

An **item** is one placing of one thing. Its name is the handle of the canvas
revision that placed it, so one thing can be placed many times. The canvas's state
is `{"items":[{"item","thing","from","dx","dy","scale"}]}`, in placing order.

- `place {core, args, items?, place?}` has `core` make something and places it.
  The canvas does not know which cores exist. A `place` left out means the center,
  scale 1.
- With `items`, those items' things are the parts, and they leave the canvas in the
  same change. `args.at` is filled in with where each sat, measured from the first,
  and the new item takes the first one's place. Nothing on the canvas moves.
- `move {item, place}`. Anything placed from it goes along, because their places are
  relative. A `from` that would form a loop is refused.
- `remove {item}`. Anything placed from it is attached to what it was placed from,
  and does not move.

The observer is left holding the thing placed or moved. Every canvas change is
flushed.

## The two halves of the supervisor

**Outside**, in Go: the host connection, the journal, and one process per mounted
application. It knows handles, pointers and commits. It knows nothing about cores.

**Inside** the process, in JavaScript: for each request it makes the input handle,
runs cores, turns what they return into handles, and collects them. If a core fails,
it drops what it collected.

Each request is one message in and one **commit** out: the new handles, which
holders now point where, and the reply. The outside half checks it before recording:

- every handle is the hash of its content
- every dependency is already recorded, or comes earlier in this commit
- a moved pointer names a handle in this commit whose first dependency is the
  revision that was current, except for `undo`

A commit that fails is refused and the process is replaced. The commit is one journal
record. `flush`, `saved`, damage and reopening work as in the V4 and V5 specs, and a
retry returns the exact original reply. A handle already recorded is not written
again.

## Host interface

`go build -o <bin> ./cmd/skai` in experiments/core-v6. Go standard library and Node.

```text
skai -journal FILE -apps DIR [-crash-at N] [-lose-unflushed] [-stats FILE]
```

JSON lines, as in V4. Requests are `{"id": UUID, "op", "args", "by"?}`. Replies are
`{"id","op","saved","value"}`. Refusals have the value `{"status":"failed","error"}`,
are not recorded, and run again if retried.

| `op` | `args` | `value` |
|---|---|---|
| `mount` | `{name, app}` | `{"status":"mounted"}`. The name keeps its state across restarts and always belongs to the same app |
| `dispatch` | `{target, op, args}` | `{"status":"ok","handle"}`: the root's new revision |
| `hold` | `{target, handles}` | `{"status":"ok","handle"}`: the observer's new revision |
| `undo` | `{target}` | `{"status":"ok","handle"}`: the root goes back to its previous revision, or `null` before the first. The next change continues from there |
| `read` | `{target, handle}` | `{"handle","definition","value"}` |
| `state` | `{target, name?}` | `{"handle","state"}` of a holder, the root if left out |
| `flush` | `{}` | `{"status":"flushed"}` |

`dispatch`, `hold` and `undo` are recorded and remembered by `id`. The rest are not.

The test controls are V4's. Step points sit before and after every journal append,
journal sync, message to or from a process, and reply to the host. Processes exit
when the supervisor dies.

## Not in V6

Studio, project files, Think and other outside work, applications calling each
other, whitespace, brush, dividers, physics, enforcing purity, compaction, and V5
journals.
