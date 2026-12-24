# Seams in V4

## The three that matter

**1. A saved reply is not itself saved.** The core flushes, then replies, so the
reply record always lands after the sync it reports. Power loss can keep a stroke
and lose its reply. The host was told `committed`; the retry says
`{"status":"accepted","revision":n}` from `supervisor/recover@1`, with a new
handle and without fields like the counter's `total` (`supervisor.go`, `Receive`;
`keeps` in `cmd/skai/main_test.go`). The spec allows this, because the supervisor
cannot speak a program's vocabulary, but `saved` really means "the change is safe",
not "this answer is safe". Requests that called a model
are the exception: `finish` flushes their reply before sending it. One sync per
stroke cannot do the same with the current protocol. *Change:* let a reply ask for the flush, `{reply, flush: true}`. The
supervisor logs change and reply, syncs once, then sends. That gives the original
answer on every retry, one fewer round trip, and no recovery vocabulary.

**2. A mount lives in a process, its request id lives in the journal.** Replaying
a finished `mount` after a restart would say "mounted" when nothing is. So a
retried mount quietly mounts again (`supervisor.go`, `remount`), and a rerun
`unmount` succeeds with nothing mounted (`unmount(args, again)`). These are the
only operation-specific retry rules. *Change:* keep connection-scoped operations
(`search`, `mount`, `unmount`) out of the journal and its retry table, or make
mounts durable. Only instance creation needs recording.

**3. `needs` promises program-to-program calls that have no meaning yet.** A
program has no state; an instance does. A core can name `think`, which is
stateless, but naming a directory program does not say which instance. V4 denies
it (`instance.go`, `call`), so **only `storage` and the built-ins are reachable
from a core**. Nested calls also outgrow the retry table, see below. *Change:*
bind needs to instances at mount: `mount {name, program, with: {notes: "n1"}}`.

## Where the spec was ambiguous

- **When is a flush "completed"?** One sync per stroke leaves no room to log
  completion. A flush record precedes its sync, and every record carries the last
  completed flush (`journal.go`, `hasFlushPast`). An intact flush record after
  damage counts as proof. If a power cut persisted the flush record but damaged
  something before it in the same unfinished sync, V4 refuses to open although
  nothing saved was lost. Damage to the final flush record alone is dropped as a
  tail. A file cut short inside flushed data, with nothing after the cut, cannot
  be detected at all.
- **"Its change is recorded" and "a model call was sent" can both be true** for a
  core that does both. The change wins, since that answer is the truer one.
- **A model answer is recorded but the outer reply is not.** There is no row for
  it. V4 reruns the core and feeds it the recorded answer by position. If the core
  asks something different this time, it gets `interrupted` and no call is made
  (`invoke`).
- **What a reply depends on.** With a view: exactly the viewed changes, as the
  spec says. So a `human` reply can be `saved` while its own request is not, and a
  retry after power loss may see a newer view. Otherwise: the request, plus
  everything in the instance, since a core's state can reflect all of it. This
  makes `search`, `mount` and denials `saved: false` until something flushes.
- **References and dependencies** are plain handles, without V2's `@1`.
- **Denials are final**, even if the target is mounted later. A line that never
  parsed as a request, or reuses an id, is denied without being recorded.
- **`usable id`** means a UUID string.
- **Mounting a mounted name again** with the same program succeeds. Names that
  differ only by case are denied: they would share a project file on macOS.
- **Copies of stateless built-ins.** The spec gives them no special case, so
  mounting `think` as `t` leaves an empty `t.skai.json`.
- **"Anything Skai did not write"** is judged by bytes. Reformatting the file is a
  conflict. Deleting the last change by hand and fixing the count is not noticed.
- **A failed project file write** also stops the supervisor, so a read-only
  project does not open if a copy needs refreshing.
- **Opening always costs one sync.** Records read back after a kill may exist only
  in the page cache, and calling them saved without a sync would be a guess.
- **`syncs` counts the journal only**, not project files or directories.
- **Malformed programs** are reported on stderr and skipped. The register is read
  once, at start.

## Where the abstraction resisted

- **The supervisor reads one field of a program's args.** `view` belongs to
  `human` and `think`, yet the supervisor must fix it when the request arrives, so
  it looks for `view` in the args of any native program (`admit`, `start`).
  *Change:* make `view` a sibling of `target` in `dispatch`. Then cores could have
  views too.
- **Built-ins share the register but not the path.** They have no state, core or
  process, so `Program.Run` splits `runNative` from `runCore`. Being an instance
  buys them only a name and a queue, which also means two questions to one `think`
  mount run one after the other.
- **`LeavesSkai` can only be true for built-ins.** `program.json` has no field for
  it, and a pure core could not use one.
- **An instance's revision has two owners.** The journal owns it, and each core
  keeps its own to send as `base`. With one request at a time it cannot differ
  unless the core has a bug. Dropping `base` would lose nothing in V4.
- **A core must be thrown away after any failure.** It may hold a pending change
  that was or was not recorded. V4 kills the process and restores from the journal
  on the next request (`runCore`). Simple, but it costs a Node start.
- **The end of a request is not the reply.** A core may reply with calls still
  outstanding, so the reply is held until they settle (`converse`). Otherwise a
  second reply could land in the next request.
- **UUIDs on nested calls do nothing.** Messages alternate strictly, so `ref`
  would do. The runner assigns them because the spec says so.
- **Purity is trusted, not enforced.** `core.js` can `require('fs')`. `needs`
  limits what the supervisor will do for a program, not what the program can do.
- **One lock covers sync.** Every instance waits out every other's flush
  (`supervisor.go`, `mu`). Group commit would be the first performance change.
- **The journal only grows**, including every reply, and all of it is read on open.
  "Flush is the recovery point" bounds loss, not recovery time.
