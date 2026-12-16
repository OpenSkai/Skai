# Decisions in the system runtime

These decisions apply to [kernel, image, runtime](kernel-image-runtime.md) in
[system](../system/README.md). Runtime 110 and its Studio conversations keep
their existing paths.

## Fresh start

**Skyra 2 is a fresh start.** `system/` does not port prototype code, and
nothing in it translates between a second tool dialect and the kernel. Studio
is written against the kernel's requests, descriptors and pinned images. A
feature with no clean kernel home is cut and listed, then rebuilt on the
kernel when it's needed. Earlier conversations run on the bundled legacy
worker, never through `system/`. See [Studio on the kernel](studio-on-the-kernel.md).

## Authority and invocation

**Approval lives with the host.** Putting a grant in the editable manifest
would let a project approve its own changes. The host supplies a separate
[Authority](../system/kernel/capabilities/policy.go). The CLI takes it from
a trusted file outside the workspace. The host must protect that file and the
journal. A digest checks identity. It cannot authenticate a reviewer.

I chose an exact initial input, canonical workspace, allowed operations and a
digest of the whole resolved program. This pins node revisions, image sources,
interface versions, descriptors, routes, intents and limits together. It also
means an unrelated program change needs fresh approval. A host may reuse the
same approval for identical inputs. There is no one-use token store. Recovery
requires the same authority. A changed workspace limit stops the worker.

Confirmed 2026-12-15: a program is defined in full and approved before it
runs, so the approval covers the digest of the whole program. Any change
to the program needs fresh approval.

**Invocation and tool access are separate.** The first matching route selects
call or spawn, exact input or explicit AnyInput, and a sync, async or both mode. A route
can authorize a more privileged child. The child takes its own approved
bindings. A reusable route cannot change the destination attached to fd 3.
AnyInput deliberately permits arbitrary data, including program text for Act.
Use exact inputs for privileged calls unless that flexibility is intended.
No syntax or path-pattern policy is inferred from a string.

**Paths are exact.** Process tables count logical resources by workspace path.
The runtime opens each component relative to a directory descriptor and
rejects symlinks, including links inside the workspace. This loses convenient
aliases. It keeps a scoped descriptor from being redirected by a link. A
successful cd changes the working directory after a recorded directory check.
Existing descriptors keep their original paths. These are Unix filesystem
semantics. Independent writers can still race an edit between read and rename.
Use a host workspace with exclusive mutation for reviewed replacements.

## Scheduling, memory and lifetime

**One durable transition at a time.** The core can track several outstanding
transactions and accepts their observations in completion order. It retains a
proposal until its commit succeeds. This avoids merging snapshots from
different branches. The shell dispatches acknowledged effects concurrently
under per-kind caps. Only its owner commits events. See the
[branch tests](../system/kernel/run/branches_test.go).

**Private evaluator per invocation.** Shared mutable Starlark globals would
make saved closures and tool aliases depend on other branches. A frame
rebuilds its own REPL from the pinned source and its request transcript.
Think retains globals across messages within that frame. Processes share
neither descriptors nor provider sessions. Frame and process counts are
lifetime budgets. Steps bounds scheduler ticks and each interpreter replay.
Bytes bounds individual values and text operations. Messages bounds queued
messages. These limits do not cap total Go heap or journal size. Full replay
and copying logical state trade throughput for simplicity. Long conversations
need checkpointing and a separate host memory limit.

**Drain descendants on return.** A returning frame releases its bindings.
Its ancestor link remains until descendants finish. A synchronous caller gets
the child's value or error. Join collects all direct child outcomes in
invocation order, including errors. Exit stops that process and keeps live
spawned processes attached until they finish. An explicit run cancellation
releases resources. Unresolved external work must be reconciled first.
Stopping a worker with a context leaves committed work recoverable.

**Named queues belong to the program.** Each endpoint declares sender and
receiver node IDs and whether a host may inject messages. The oldest eligible
waiter gets the next message. Strings carry data only. A blocked run persists
until an allowed message or cancellation arrives. There is no implicit
timeout or deadlock detector.

## Journal and provider sessions

**One new log per run.** Format 5 uses locked, newline-delimited JSON with a
pinned program in the start record. Each record includes the event and a
digest of the proposed state. An intent also includes the authorized work.
Full snapshots on every event would duplicate the growing transcript.
Replay recomputes transitions and compares records. The journal contains
sensitive input, observations and provider metadata. It needs private host
storage and a retention policy. It is neither encrypted nor tamper-proof.

**Recovery belongs to the active worker.** Failed commits stop the worker.
Replay checks the log before recovery touches the workspace. The shell
repeats safe work and consults [witnesses](witnesses.md) for file operations.
A human decision blocks only the affected frame and its waiting ancestors.

**Sessions are host resources.** Model requests use Exec. A committed ID,
working directory, system prompt, model and effort must match for resume.
Changed settings or a reconciled uncertain request start a fresh session with
committed exchanges. Only deltas go to a resumed CLI. The simulated CLI tests
exercise stdin, arguments and directory. They make no claim about live
provider availability, cache hits or cost.

**The model sees what it can reference.** Decided 2026-12-16. A delta lists
each newly held value with its number and its source: intent, a tool call,
the program, or the sender the image named, such as `user`. The source is
recorded next to the value, never written into it, so tools, files and
replay get the bare value. After the values come any new names and the
program's end; `state()` lists every name again. Facts fixed for the frame,
its entry descriptors and caps, go once into the image's system prompt
beside the intent. A descriptor from `open` is already held by the program
that asked for it. The working directory is left out: file operations
resolve through descriptors, so it matters only to `cd`, and `tools.pwd()`
holds it on request. The runtime keeps the whole frame either way. The [Claude provider](../system/host/provider/render.go)
renders the delta as `<held n from call>` elements whose attributes come from
the runtime, so content cannot pose as a message. Another provider renders
its own way. This changed what images send, so the image interface is 2 and
runs pinned to 1 need their original runtime.

## Images, tools and migration

**Explicit opt-in.** Existing descriptive nodes stay descriptive. A runnable
node supplies a revision, directory, image and capability declarations.
The loader resolves built-in images or accepts pinned source. There is no
automatic bootstrap grant for a workspace lacking an entry node. The
[example](../system/examples/read.json) shows the minimum read grant.
The system command is a separate host entry point. Studio 110 has not been
rewired to it. Worker handoff validates replay and rolls back through a
factory. OS process supervision and desktop packaging remain host work.

**Library ownership.** Pure held-value helpers and literal-site checks live
with the interpreter. Runtime specifications supply the catalog. The kernel
binds tools from frame grants. File operations use descriptors and bounded
text. The command dialect omits legacy flags and recursive directory du.
The Think prompt describes the new interface. It is stable within a session
and differs from the runtime 110 prompt. Use a read-only Think grant and
explicit routes to reviewed Act nodes.

**Conversion and evidence.** Reconstruction retains the 5,470 baseline cases,
source and intent probes, advisory predictions, variation and package test
checks. A trusted review binds evidence to the staged inputs and candidate.
The apply executable checks the current file and proposed bytes again.
Generation, independent challenge, isolated compilation, package tests and
review storage are explicit host interfaces. The standalone CLI supplies no
review service and refuses apply. The full Studio proposal UI, batch commit
history, native build service and experiment-specific tool wrappers have
not been ported. Granting direct edit separately would permit changes outside
this review path. Reserve it for nodes approved for that authority.

## Studio cutover · 2026-12-15

This section supersedes the earlier migration status for the desktop app.
The standalone system CLI still has its own smaller tool contract.

### Which worker owns a conversation

I chose two readers over an irreversible import. New Think sessions use
protocol 2 and the [system worker](../system/cmd/studio/main.go). The History
picker combines two directories under `~/Library/Application Support/Skyra Studio`.
Entries under `Think/<UUID>` use the bundled protocol 1 worker and supervisor
in `MacOS/Legacy`. Entries under `System/<UUID>` use a small history.json
header and a run.jsonl journal. Continued legacy conversations stay on their
original format. New session always selects system. This costs an extra pair
of executables in the bundle and avoids translating old image state.

The [process supervisor](../system/cmd/supervisor/main.go) holds a conversation
lease across turns. It snapshots an executable before launching it. The
journal is locked during a turn or restore, then closed so an idle worker
and a candidate can validate the same log in sequence. A replacement must
greet the supervisor with the correct protocol and reproduce the committed
state digest before it gets a live turn. Failed handoffs leave the old
worker active. Rollback replays the latest journal with the previous binary.
A user-selected worker still runs as the user and must be trusted.

### Interpreter and tool compatibility

The first system images used integer file operands. Changing Studio to that
dialect would have invalidated the editor recipes, held path origins, pending
drafts and inspector references. I added a deterministic
[interpreter interface](../system/kernel/run/run.go) and a
[Studio implementation](../system/host/studio/interpreter.go). It uses the
existing Act value and REPL library, saved function literal checks, selective
context and Studio prompt. Each unanswered request unwinds the synchronous
library callback with a private suspension token. Replay matches requests
and supplies committed observations. Other panics propagate. This keeps
the Go stack disposable but rebuilds prior turns on every suspension.

Studio binds a workspace directory at fd 3 with explicit per-operation
rights. The directory adapter resolves held operands inside that root.
This is wider than the CLI's exact file grants and preserves Studio's
folder picker contract. Think rejects write, edit and mkdir even when Human
has enabled them. A missing Human list fails closed. The trusted desktop
request pins the workspace, goal, grants, image and first input. An editable
project cannot grant a running frame new rights. Focus, Native Go, worker
version and decision events enter the transcript at turn boundaries.

The [Studio tool adapter](../system/runtime/executables/studio/runtime.go)
uses the local project and reconstruction libraries. The prototype vectors
guard the evidence checks.

### Native Go and human review

Plan uses a separate [project command](../system/cmd/project/main.go). Each
button action authorizes one operation, directory, revision and input. The
Think tool table has no Plan decision or apply entry point. The command
reuses the project library's checked decisions, batch fingerprints, stale
review rejection and reverification. Reviews stay in the existing project
format. The host records the requested action and result outside the project.
The temporary CLI conversion interfaces remain available to other embedders.
Studio uses its full native review service instead.

Verification and builds from Think require the turn's Native Go switch.
Writer, challenger and judge get separate provider directories and no Think
session. The [review programs](composite-tools-as-programs.md) commit model,
check and publication outcomes separately. Batch proposal decisions and
reverification still use outer transactions.

The [stager](../system/runtime/reconstruction/native/studio.go) skips the
prototype for standalone system builds. The build checks the candidate file
is a dependency of the system worker and targets cmd/studio. Older
standalone prototype checkouts retain their own build target. Native tests
run in a private copy with the user's OS permissions. The directory is
not a security sandbox. Enable Native Go only for trusted workspaces.

### YAML, storage and interrupted work

The [tree adapter](../system/host/studio/tree.go) keeps the strict YAML
parser, parent grant subset check, workspace limit and directory containment.
It builds synchronous call edges, opens each directory beneath its actual
parent and passes child answers in declaration order. Preopening all roots
detects scope failures before model calls. It also means a child cannot
depend on a previous sibling creating its directory. The planner saves a
validated proposal. Execution needs the separate reviewed Run tree action.

Status updates stream immediately. Tool events, references and final replies
are projected from committed exchanges at the turn checkpoint. During
restore the host can refresh current review decisions for display. Replay
performs no model calls, workspace writes or notification deliveries.
An accepted review wakes Think through a recorded event without adding
a user message. A recorded provider failure ends that turn and clears its
session binding. An active resume can repeat an interrupted
model request in a fresh session using committed exchanges. Studio warns
about the extra usage and asks for a decision on uncertain mutations.

Plan mutations, write-enabled editors and tree runs retain host journals
under `Plan`, `Editors` and `Trees`. Successful read-only Plan queries and
clean read-only editor sessions discard their temporary logs. Journals
and review records can contain sensitive source, prompts and output. They
are private local files without encryption or automatic expiry. Workspaces
containing the host state directory are rejected to keep that state outside
project authority.

### Checks for this cutover

The bundled offline smoke run exercised Human variable reuse and writes,
Plan import, proposal approval, stale evidence, reverification, combined
intent and source changes, acceptance wake, replay, runtime switch and
rollback. The Go tests also exercise child attenuation, interrupted intents,
grant mismatches and replay after removing a source file. Separate synthetic
legacy and system conversations using the same UUID reopened independently.
Provider tests used simulated Claude commands. Live service availability,
cache behavior and production-sized journal performance remain unmeasured.
