# Skai V5: composed programs, one commit per request

V5 starts from the V4 code. This file is the whole contract. Where it is
silent, V4's spec (`git show experiment/skai-core-v4:experiments/core-v4/SPEC.md`)
still applies. Where they differ, this one wins.

## What V5 must prove

V4 handled flat programs. Pencils is not flat: a canvas holds strokes and
several conversations, conversations appear while it runs, one action can
change more than one of them, and people keep drawing while Think works.

1. **Composition.** A program is built from other programs' instances, some
   created at runtime.
2. **All or nothing.** One request may change several instances. Either all of
   it happened or none of it did, after any kill.
3. **No blocking.** Drawing continues while a question about the same canvas is
   being answered.
4. **Physics has a home.** Layout rules live in one core, and changing those
   rules never moves things already placed.
5. **V4's guarantees hold**, still with one sync per saved request and no
   program names in the supervisor.

## One request, one commit

A request to an instance may call other instances, which may call others. All
of that is one tree. While it runs, every change is provisional. When the root
replies, the supervisor writes a single journal record, the **commit**, with
every change in the tree, the work to start next, and the exact reply.

- The commit is the only record that changes instance state.
- If any core in the tree throws, exits, never replies or replies twice, the
  request ends `failed` and nothing in the tree is recorded. A core may also
  reply `failed` normally. Then its caller decides what to do, but the changes
  of the core that replied `failed`, and those below it, are discarded.
- Instances touched by a tree are held until it ends, so no other request sees
  provisional state. The connections between instances must not allow a deadlock.
- An instance may be called several times in a tree and may record several
  changes. Later calls see earlier provisional changes.

### Flush

A reply may ask for it: `{reply: value, flush: true}`. If the root reply does,
the commit is synced before the reply is sent. A `flush: true` from a core lower
in the tree makes the whole commit flush. The host's own `flush` remains. The
V4 `flush` call inside a request is gone.

### Retry

| What the journal shows | Answer |
|---|---|
| A commit | The original reply, exactly: same handle, value and definition |
| No commit | Run it again |

There is no recovery vocabulary for requests. `accepted` and `interrupted` are
never invented by the supervisor as the reply to one.

`search`, `mount`, `unmount` and `flush` are about this process's connection.
They always run when asked, and are not remembered by `id`. Creating an
instance is recorded.

## Work that leaves Skai

A request never waits for the outside world, and no core can call a program
that leaves Skai directly. Instead, any effect list may include

`{start: {target, op, args}, then: op}`

- The start is recorded in the commit. If the request does not commit, it never
  runs. After the commit is flushed, the supervisor runs it. A commit with a
  start in it always flushes.
- The result arrives at the instance that asked, as an ordinary new request to
  its operation `then`, with value `{"start": <handle>, "result": <value>}`.
  `start` is the handle of the request that asked. Anyone else sending that
  operation is denied. `program.json` lists such operations under `internal`.
- Results are flushed before they are delivered. Delivery happens exactly once
  across restarts: a result with no commit is delivered again on open.
- A start sent before a kill, with no result, is delivered on open as
  `{"status":"interrupted"}`. It is never sent again. A kill between the flush
  and the call looks the same in the journal, so that question is reported as
  interrupted although it was never asked. At most once, not exactly once.
- The host cannot dispatch to a program that leaves Skai. If the reply were lost,
  "run it again" would repeat the call. A program has to start it.

## Connecting programs

`program.json`:

```json
{"name":"pencils","version":1,"operations":["stroke"],"internal":["answered"],
 "needs":{"think":"think"},"creates":["strokes","notes"]}
```

- `needs` maps a local name to a program. The host binds each to an existing
  instance at mount: `mount {"name","program","with":{"think":"think"}}`. The
  binding is fixed when the instance is created. A later mount may omit `with`,
  and is denied if it gives a different one. A missing or wrong binding is
  denied.
- `creates` lists programs whose instances this one may create at any time.
  `{call: {op: "create", args: {name, program}}, ref}` makes a **child**, owned
  by the caller, starting at revision 0. The result is `{"status":"created"}`.
  Creation is provisional like any change. Names are local to the owner.
- `call.target` is `self`, a bound name or a child's name. `self` takes the op
  `persist` with `{change}`, and gives `{"revision"}`. There is no `base`: the
  supervisor already guarantees order.
- `{call: {target, op: "read"}, ref}` on a child or `self` gives
  `{"revision","changes"}`, changes as `{handle, value}`.
- A child's name to the host is `owner/child`. The host may dispatch to and view
  a child only while its owner is mounted. Children are never mounted alone.
- The restore event gains `children`: the names and programs the instance owns.

## Views

`view` moves out of the program's args. It sits beside `target`, in the host's
`dispatch` and in a core's `start` and `call`. Its value is a list of instance
names. From a core, names are local, and only `self` and children are allowed.
A program receives

`"view":[{"name","program","revision","changes":[{"handle","value"}]}]`

fixed when the request arrives, or for a `start`, when it commits. Any program
may be given a view: cores get it as `event.view`.

- `think`, `ask`, args `{"text"}`: `{"status":"ok","text","revisions","references"}`
  where `revisions` maps name to revision, and `references` lists all handles.
- `human`, `eval`: `count()` totals changes over the view. `value($n)` numbers
  them in view order.

## Telling the host

After a commit that changed instances under a mounted one, the supervisor sends
`{"op":"changed","name":<top-level name>,"revisions":{name: revision},"saved":bool}`
with no `id`, after the reply if there is one. This is how the host learns that
an answer arrived.

## Programs to ship

**`strokes`**: `add` with a mark, validated as in V4, gives `{"status":"ok","revision"}`.

**`notes`**: one conversation's paper, and the home of its physics. A note has
an id, text, width, height, x, y and pinned. The caller measures text.

- `add {id, text, width, height, near?, x?, y?}`. `near` is a note id, and `x`,
  `y` are then offsets from it. Otherwise they are positions, defaulting to 0.
- `move {id, x, y}`, `pin {id, pinned}`.
- Each gives `{"status":"ok","moved":{id: {x, y}}}`, every note whose position
  changed, including the subject of the request.
- After each request no two notes overlap, with a 16 unit gap on both axes.
  Pinned notes never move because of others. The subject lands as close to where
  it was asked to be as pinned notes allow, and others give way. The result is
  deterministic. studio/Pencils/spatial.js shows the real rules; a simpler rule
  that meets these is fine.
- **Changes store outcomes, not inputs**: the resulting positions, never "note 3
  was dropped here". Restoring must not run the physics.

**`pencils`**: owns one `strokes` child called `strokes`, and one `notes` child
per conversation.

- `stroke` with a mark: saves it, replies `{"status":"committed","revision"}`.
- `open {conversation}`: creates that conversation. Opening twice succeeds and
  changes nothing.
- `note {conversation, …}`, `move {conversation, …}`, `pin {conversation, …}`:
  pass through to the conversation, and are saved.
- `strike {conversation, id, mark}`: draws the mark and pins the note, together.
- `ask {conversation, id, text, width, height}`: adds the question as a note and
  starts Think with a view of the strokes and that conversation. Replies
  `{"status":"asked"}` at once. When the answer arrives, it is added near the
  question with id `<id>/answer`, height and width as the question's.

**`counter`** stays, using `add` without flush and `save` with it.

## Upgrades

An instance records its program's name, not its version. After `core.js`
changes, reopening uses the new rules on the recorded changes. Nothing already
placed moves. Only new requests follow the new rules.

## Not in V5

Studio, WebKit, real models, V4 journals, cancelling, budgets, journal
compaction, deleting instances, moving a child to another owner, limits on a
core that never returns, and enforcing purity.

**A known limit:** a journal cut back exactly to an earlier flush looks like a
valid shorter one. V5 reports the newer project file as a conflict and opens.
Project files are written for top-level instances, and hold their children
under `"children"` in the same format.
