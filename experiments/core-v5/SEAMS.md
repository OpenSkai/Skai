# Seams in V5

Worst first. The supervisor grew from 1,365 lines of Go in V4 to 1,768, and the
runner shrank from 64 to 53. Composition is nearly all of `tree.go` (598), which
replaced `instance.go` (217). Gone: the request, call, answer, reply and instance
records, recovery replies, `base`, `accepted` and `interrupted` as replies,
remembered mounts, and UUIDs on nested calls.

## Needs a design decision

**1. "Sent" and "may have been sent" are the same record.** The commit is flushed,
then the call goes out. If a kill lands between them, the model was never asked,
but the journal cannot tell, so the answer is `interrupted`. The spec says a
flushed commit's start runs, so in this window V5 falls short: at most one call,
not exactly one. A start beyond the last flush was certainly not sent and does run
(`tree.go`, `resume`). *Choose:* accept the lost question, pay a fourth sync for a
"sent" record (which only narrows the window), or pass the start's key to the model
as an idempotency key and send again. Only the last one really fixes it.

**2. Two kinds of connection, and a child gets only one.** A top-level instance is
bound by `needs`. A child has an owner and no bindings, because `create` has no
`with`. So a conversation cannot ask Think. Its owner asks for it, keeps
`{conversation, id, width, height}` under the request's handle, and routes the
answer back (`programs/pencils/core.js`, `ask` and `answered`). Pencils is an
errand runner for something that belongs to `notes`. *Change:* let `create` take
`with`, naming the creator's own bindings. That stays acyclic.

**3. One handle for a whole request is too coarse.** Every change in a tree carries
the root's handle, and `start` in a result is that handle too. A core that starts
two things cannot tell which answer it has (`TestDeliveryWaitsForAWorkingCore`
gets two results with one `start`). The supervisor needs `handle#n` internally
(`supervisor.go`, `apply`). Think's `references` repeat a handle when a request
changed two viewed instances. *Change:* give each start a `ref` that comes back,
as calls have.

**4. Host dispatch to a program that leaves Skai is denied.** The spec never says
so outright. But a request may not wait for the outside, a lost request must run
again, and a model may not be asked twice. No answer to a direct `ask` fits all
three (`route`). The host needs a program in between, even to ask one question.

**5. A process per instance does not fit "a child per conversation".** A canvas with
ten conversations ran 12 Node processes using 644 MB. The first stroke took 190 ms,
later ones 6 ms. Processes are already disposable (`processes` in `supervisor.go`),
so one per top-level instance, or evicting idle ones, needs no new contract. It
would weaken isolation: one core's exit would restart its siblings.

**6. A poisoned result never goes away.** If the core throws on delivery, nothing is
recorded, and it is tried again on every open. That is right while a bug is being
fixed, and wrong forever after. If the core *replies* `failed`, the delivery is
spent and the answer is gone. The host hears nothing in either case. It needs an
event for failed deliveries.

## Where it went mushy

- **Holding is all or nothing too.** An acyclic graph does not prevent deadlock:
  two trees can take the same two instances in opposite orders. So a tree holds
  everything it could reach before it starts (`schedule`, `reach`). Two canvases
  bound to one stateful instance never run at the same time, even when neither
  uses it. A canvas also holds all its conversations for every stroke.
- **The supervisor reads one word of a program's reply.** `status: "failed"` undoes
  work (`call`). `denied` does not. A core that passes a refusal straight through
  keeps its other changes, so Pencils turns `denied` into `failed` (`result`).
  *Change:* make it an effect, `{fail: value}`.
- **A core's memory gets ahead of a request that is undone.** Its state may include
  work that no longer exists, so it is restored before its next use (`discard`).
  That costs a full replay: the stroke after an invalid one took 19 ms instead of 7
  with 1,550 strokes, and it grows with the canvas.
- **A new instance cannot set itself up.** Restore has no effects, so Pencils makes
  its `strokes` child on first use, in three operations. Before that,
  `p/strokes` does not exist and cannot be viewed.
- **A child's name is shared with needs and siblings.** A conversation cannot be
  called `strokes` or `think`. The cause is addressing children by bare name.
- **The host can go around an owner.** It may dispatch to `p/strokes` or `p/c`
  directly, so an owner cannot rely on any rule about its children.
- **Upgrades cover rules, not shape.** Bindings are fixed at creation, so a program
  that gains a need can never have it bound on an existing instance. Old change
  formats must be readable by every later core. `version` is still used for nothing
  but the producer name.
- **`changed` with `saved: false` is never followed up.** The host learns of a
  change, but not that a later flush made it safe.
- **Built-ins still take their own path** (`Program.Run`). They have no state, are
  never held, and are the only thing a `start` can reach. Starting a stateful
  program would mean two commits and a crash between them.

## Readings I chose

- `saved` means the reply's own commit is flushed. A `human` reply is therefore
  unsaved even over flushed changes, but a saved reply always comes back exactly.
- A root reply of `failed` commits with no changes, so its retry is exact. Denials
  and crashes leave no record, so their retries run again.
- `needs` binds only to top-level instances.
- `changed` includes children created at revision 0.
- `human` gives `revision` as the total over the view. For one instance that is its
  revision.
- `children` in a project file is a list in creation order, left out when empty.
  Each child is named by its local name.
- An interrupted question gets an answer note saying so. Otherwise the canvas would
  wait forever. Ids ending in `/answer` are refused for other notes.
- Notes only need the gap along one axis. A note that is hit takes the nearest free
  place, and notes not hit stay still. Studio pushes in chains instead.

## Concepts to remove

- **`counter`'s kind of unflushed commit.** Only it uses one. If every commit that
  changes something flushed, `flush`, `saved` and the host's `flush` could all go.
- **Mounting built-ins.** `think` is bound like an instance, but has no state, and
  leaves an empty project file. A need could name it directly.
- **Reply-only commits for reads.** Every `human` question is logged forever.
- **`read`.** A call can return what a caller needs, and nothing shipped uses it.
