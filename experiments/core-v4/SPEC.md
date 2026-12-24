# Skai V4: programs own their recovery points

This is the contract for the fourth experiment. Where it disagrees with
SKAI-STATE.md or SKAI-IMPLEMENTATION.md, this file wins. Earlier experiments
are in experiments/core-v1 for reference. Reuse ideas or code from them, but
do not modify them.

## What V4 must prove

1. **Reopen.** After a kill at any step, the project opens and is correct.
2. **No limbo.** Every request ends in a definite answer. Retrying never
   returns "pending" forever and never applies a change twice.
3. **Extension.** A new program is a new directory. No supervisor source
   changes, and no rebuild.
4. **Cost.** A saved stroke needs one journal sync.

## Terms

- **Program**: rules. A directory holding `program.json` and `core.js`.
- **Instance**: one program's state, created by mounting it under a name.
  Two names give two independent instances. The same name after a restart
  gives the same instance.
- **Change**: an opaque JSON value a program adds to its own state.
- **Revision**: how many changes an instance holds. An empty one is at 0.
- **Flush**: make everything logged so far durable. It is also the recovery
  point. There is no separate checkpoint.

The supervisor must not know what a stroke, a canvas or a counter is. Its
source contains no program names and no program operation names.

## Durability

One append-only, checksummed, single-writer journal outside the project.

- Records are appended in order without a sync.
- `flush` syncs the journal. It covers every earlier record, from every
  instance. There are no holes: recovered state is always a prefix of the log.
- Any program, or the host, may emit `flush`. The program decides when.
- The supervisor forces a flush before anything leaves Skai: before calling a
  model, and before writing a file in the project.
- A result that came from outside, such as a model answer, is flushed before
  it is delivered.
- Every reply to the host carries `saved`, computed by the supervisor. It is
  true only if everything the reply depends on has been flushed. A program
  cannot set it.
- A failed write or sync stops the supervisor. It never reports `saved` after.

### Opening after an interruption

- Records after the last flush may be missing, cut short or damaged. Drop from
  the first bad one onward and continue. Those were never reported as saved.
- Damage before the last completed flush is corruption. Refuse to open, say
  why, and leave the journal untouched.
- Never repeat a model call because of a restart.

### Retrying a request

A retry has the same `id` and the same content.

| What the journal shows | Answer to the retry |
|---|---|
| Nothing | Run it as new |
| Finished | The original result, including the original revision |
| Its change is recorded but its reply is not | A result with the original revision. Do not apply it again |
| Started, no change, nothing left Skai | Run it again |
| A model call was sent, no result | `{"status":"interrupted"}`, final. Asking again needs a new `id` |

The same `id` with different content is denied. A model call that is still
running in this process is not interrupted: its retry gets the same eventual
result.

### Project files

`<name>.skai.json` in the project is a copy for people and other tools:
`{"instance","program","revision","changes"}`, where `changes` holds the plain
change values in order. The journal is the truth.

- Write it on orderly close. Refresh it on open if it is missing or behind.
- Replace it atomically, using a synced temporary file and a rename.
- If it holds anything Skai did not write, leave it alone, still open from the
  journal, and return `"copy":"conflict"` in the mount result. Otherwise the
  mount result has `"copy":"ok"`.

## Programs

`program.json`:

```json
{"name":"counter","version":1,"operations":["add"],"needs":["storage"]}
```

`needs` lists the only programs an instance may reach. Anything else is denied.
Installing the directory is what grants it.

`core.js` is CommonJS and exports pure functions. No I/O, clock or randomness.

```js
module.exports = { initial() {}, step(state, event) { return { state, effects } } }
```

Events:

- `{kind:"restore", revision, changes}` arrives once, before anything else.
  Each change is `{handle, value}`, oldest first.
- `{kind:"request", op, handle, value}` is work to do.
- `{kind:"result", ref, value}` answers an earlier call.

Effects:

- `{call:{target, op, args}, ref}` asks for something. `ref` is any string the
  core picks, and comes back on the result.
- `{reply: value}` ends the current request. Exactly one per request.

Each instance handles one request at a time. A shared runner loads the core and
assigns UUIDs. A core that throws, or replies twice or never, fails that
request with `{"status":"failed","error"}` and must not take down the
supervisor or other instances. A change it had already recorded stays recorded.

Calls every core can make:

| Call | Result value |
|---|---|
| target `storage`, op `persist`, args `{base, change}` | `{"status":"accepted","revision"}`, or `{"status":"failed","error"}` if `base` is not the current revision |
| no target, op `flush` | `{"status":"flushed"}` |

`storage` always means the calling instance's own state. An instance cannot
name another instance's. One request may record at most one change. A recorded
change keeps the handle of the request that caused it.

## Built-in programs

`human` and `think` are registered by the executable through the same table as
the directories. The supervisor gives them no special case beyond a general
"this work leaves Skai" property that programs declare.

Both accept an optional `view`, the name of an instance the host has mounted.
The supervisor captures that instance's revision and changes when the request
arrives, and the reply depends on exactly those handles, even if the instance
changes meanwhile. Other instances keep working while Think waits.

- `think`, op `ask`, `{"text","view"}` gives
  `{"status":"ok","text","revision","references"}`. Use a local fixture whose
  `text` contains the question. No network, no real model, no API keys.
- `human`, op `eval`, `{"text":"count()","view"}` gives
  `{"status":"ok","revision","result"}`, the number of changes. `value($n)`
  gives the nth change value, counted from 1.

## Programs to ship

- `programs/pencils`, op `stroke/create`. Validation as in experiments/core-v1
  `pencils.js`. Persists the mark, flushes, then replies
  `{"status":"committed","revision"}`.
- `programs/counter`, op `add` with `{"by": integer}` replies
  `{"status":"accepted","revision","total"}` without flushing. Op `save`
  flushes and replies `{"status":"flushed","total"}`.

## Host interface

Build with `go build -o <bin> ./cmd/skai` in experiments/core-v4. Go standard
library and Node only.

```text
skai -project DIR -journal FILE -programs DIR [-think-delay 0s] [-crash-at N] [-lose-unflushed] [-stats FILE]
```

Stdin and stdout are JSON lines. Diagnostics go to stderr. Closing stdin is an
orderly close: finish work in flight, then exit 0. Refusing to open exits
non-zero and prints no replies.

Requests are `{"id": UUID, "op", "args"}`:

- `search` gives `{"programs":[{"name","version","operations"}]}`
- `mount` `{"name","program"}` gives `{"status":"mounted","revision","copy"}`
- `unmount` `{"name"}` gives `{"status":"unmounted"}`. The state remains.
- `flush` gives `{"status":"flushed"}`
- `dispatch` `{"target","op","args"}` reaches a mounted instance

This is explicit routing, called B in the earlier spec. Do not build A. A
missing target, an unknown operation or a refused request gives
`{"status":"denied","error"}`. The host mounts again after each start.

Replies are:

```json
{"id":"…","op":"…","saved":true,"args":{"handle":"…","definition":{"producer":"…","dependencies":[],"output":"…"},"value":{}}}
```

`op` echoes the request's `op`. For a dispatch that is `dispatch`. Replies may
arrive out of order, so callers match on `id`. Bad input lines get a denied
reply when they carry a usable `id`, and are otherwise reported on stderr.

Handles keep V2's meaning: every request and reply has its own handle; equal
values share an output identity; only the supervisor assigns either.

### Test controls

- `-crash-at N`: SIGKILL the supervisor itself at the Nth step, counted from
  process start. Step points sit immediately before and after every journal
  append, journal sync, project file rename, message to or from a program, and
  reply to the host. With N past the end, the run finishes normally.
- `-lose-unflushed`: when `-crash-at` fires, first cut the journal back to its
  last completed sync, as a power loss could.
- `-stats FILE`: at orderly close write
  `{"syncs","flushed_bytes","steps"}` as JSON. `syncs` and `steps` count this
  process. `flushed_bytes` is the journal's length at its last completed sync.

Program processes must exit when the supervisor dies.

## Not in V4

Studio, WebKit, real models, V1 to V3 journal migration, cancelling work,
budgets, importing a project without its journal, and limits on a core that
never returns.
