# Kernel, image, runtime

Proposed architecture after runtime 110 · Revised 2026-12-15

Links into `controller/` point at the prototype, deleted in `a217d5f`.
Read them with `git show c10f617:<path>`.

The program defines how nodes coordinate. The image directs a single turn.
The kernel decides which transitions are allowed. Its shell carries out
those decisions through the journal, runtime and host.

## Functional core and imperative shell

The kernel has two parts. The **functional core** decides what may happen and
what happens next. The **imperative shell** drives the loop, supplies facts,
persists transitions and dispatches authorized work.

| Component | Responsibility |
| --- | --- |
| Program | Declare routing, waiting, resource limits and access policy. |
| Image | Direct local evaluation, context construction and retry requests within those limits. |
| Kernel core | Interpret program policy, check authority, schedule frames and compute the next run state and effects. |
| Kernel shell | Receive events, persist the journal, dispatch effects and return observations. |
| Runtime | Interpret executable requests and perform authorized workspace operations. |
| Host | Boot and supervise workers, connect providers and deliver updates to Studio. |

The [original tree machine](../controller/apprentice/typesys-prototype/tree/step.go#L473)
already separates decisions from execution. Keep that shape in `system/`.

```text
Step(program, run, event) → (nextRun, effects)
```

The run is data. The shell owns the loop. Given the same pinned program,
run state and event, the core produces the same result. It never consults a
live clock, filesystem, provider or journal. The shell presents external
facts as events. The core decides how to act on them.

### Effect and response

```text
core  →  Effect(state, input)     →  shell
core  ←  Response(state, output)  ←  shell
```

Each effect carries the state needed to interpret its input. For example,
a file operation can carry the frame's authorized directory and descriptor
binding. The runtime interprets the operation in that context. The shell
returns the corresponding state and a typed outcome, including failures.

Use a run ID, transaction ID and phase to match a response to a pending
operation. Reject duplicate or out-of-order responses. Only expose the relevant view of state to each handler. The core
checks that the response matches the pending phase and applies the outcome
to the current run. A delayed response must never restore an older snapshot
over another branch's progress or supply new authority.

| Input | Handler | Output |
| --- | --- | --- |
| `Commit` | Shell journal | Durable acknowledgement or failure |
| `Execute` | Runtime executable or provider adapter | Observation or error |
| `Deliver` | Host endpoint | Delivery receipt or failure |

A message between frames in the same run can be a pure update to a queue.
Delivery to Studio crosses the shell boundary. A progress notification uses
`Deliver` and retains its validation, turn limit and receipt behavior. Its
text stays out of model context. The existing `Driver.Notify` callback can
serve as a host adapter during migration.

## Transition from runtime 110

**Start a new journal format in `system/`.** Studio conversations recorded
by runtime 110 or earlier stay with the old runtime. Keep those files intact
and separate from new runs. The new runtime does not need the historical
image registry, legacy journal readers or adapters for old `ask` calls.
Replay and recovery still apply to runs created in `system/`.

Use the current behavior and tests to identify which operations to carry
forward. Register those operations directly in `system/runtime/executables/`
instead of reproducing the nested [experiment wrappers](../controller/apprentice/typesys-prototype/experiment/studio/main.go#L267).
Those wrappers implement live behavior, including approval and evidence
checks. Verify those checks independently of historical replay.

## Program and run

**A program is a tree of project nodes. A run is one execution of that
program, with one or more processes.** The run pins the program revision,
owns the resources allocated under its policy and coordinates execution.
Each invocation of a node creates a frame. Two calls to the same node create
two frames, each with its own inputs, execution state and grants.

### How the run makes decisions

The core interprets the program against the [run state](../system/kernel/run/README.md).
The run tracks processes, runnable and waiting frames, pending messages,
outstanding effects and the conditions that allow each frame to resume.
Scheduling is part of `Step`.

For a message, the core identifies the sender from the active frame or
a trusted endpoint. It checks the route, invocation rights and resource
limits before deciding whether to deliver to an existing frame, create a
frame, start a process or reject the request. The same transition can
suspend the sender or wake a receiver.

The program specifies whether the caller waits **per invocation relationship**.
The same node can be called synchronously from one place and asynchronously
from another. The image requests work. The core applies the program's rules
and chooses which runnable frames advance.

### Cactus stacks

Each process has a cactus stack. Each path from the root to a running frame
is an ordinary call stack. Concurrent paths share their ancestor frames.
The program tree describes the available nodes. The cactus stack shows which
invocations are live in this process.

```text
Run 12 · Program revision 7
├── Process 1 · private memory and handles
│   └── Research                 waiting for both branches
│       ├── Inspect source       waiting for Read files
│       │   └── Read files       runnable
│       └── Inspect history      runnable
└── Process 2 · private memory and handles
    └── Verify                   waiting for a summary
```

Research starts both branches asynchronously, then waits for both results.
Inspect source calls Read files synchronously. While that call is in progress,
the run can advance Inspect history. When both branches finish, the run
resumes Research. Research sends the summary to Verify through an authorized
endpoint. The run wakes Verify and Research can continue.

A shared ancestor stays alive while a branch needs it. Sharing ancestry
does not grant access to the ancestor's handles or credentials.

### Memory and resource lifetime

The program defines policy for memory lifetime, access and resource limits.
The run owns allocations under that policy and gives the kernel a scope for
accounting, cancellation, journaling and recovery. Each process receives an
isolated memory environment and a private resource table. Policy governs which
values each frame can access, including values held by its callers.

When a run ends, the kernel releases its temporary resources. Which data can
outlive a run, how memory is provisioned and what isolation the host enforces
remain open. The diagram shows logical boundaries. It does not assume one
OS worker per process.

### Stack and communication

Starting a run creates the first process with an entry frame. The invocation
mode controls waiting independently of the choice of memory boundary.

| Operation | Synchronous | Asynchronous |
| --- | --- | --- |
| `Call(nodeID, inputs)` | Add a child frame and suspend its caller. | Add a branch to the same cactus stack. The caller remains runnable. |
| `Spawn(nodeID, inputs)` | Start an isolated process and wait for its exit. | Start an isolated process and let the caller continue. |

- `Return(value)` completes a frame. The run delivers its result and resumes
  any caller whose wait condition is now satisfied.
- `Exit(value)` terminates a process and reports its exit value to the run.
- `Send(endpoint, value)` submits a message for routing. Sending a message
  does not itself return from the frame.
- `Receive(endpoint)` takes a message from an authorized endpoint. If none
  is available, the run can suspend the receiver until delivery.

A spawned process has its own entry frame and resource table. Sending a
descriptor number as message data transfers no rights.

[Experiment 79](../controller/apprentice/typesys-prototype/experiment/79-runtime-images/README.md)
suspends evaluation on the Go call stack.
[Experiment 80](../controller/apprentice/typesys-prototype/experiment/80-plan-from-spec/loader.go)
recurses through children and collects their answers before booting the
parent. In the proposed system the image requests operations during a turn.
The run applies program policy to those requests and coordinates the frames.

## Node and frame

### The project node

The [living tree](../controller/apprentice/typesys-prototype/experiment/86-living-tree/project.go)
already stores node identity, parent, name, directory, intent and implementation
references in `.skyra/project.json`. Add an **image reference** and **declared
capabilities** to runnable nodes. A node can still describe part of the project
without being runnable.

[`system/kernel/node`](../system/kernel/node/README.md) defines the metadata
the kernel needs to identify a revision, resolve its image and check authority.
Runtime tools manage source, intent text, implementations, evidence and the
manifest on disk. The kernel can check a node without importing the tools
that edit it.

### What happens to the execution node

The [current execution node](../controller/apprentice/typesys-prototype/experiment/node/node.go)
has five fields. Four describe the work. Only `Results` exists solely during execution.

| Current field | Project node | Invocation frame |
| --- | --- | --- |
| `Goal` | Intent reference | Resolved intent and invocation inputs |
| `Image` | Image reference | Loaded image and pinned digest |
| `Directory` | Initial workspace-relative directory | Resolved working directory, which can change with `cd` |
| `Executables` | Declared capabilities | Effective grants and bound tools |
| `Results` | None | Results returned by callees |

### Entering a frame

The entry frame, `Call` and `Spawn` follow the same authorization rules.
The kernel resolves the node in the run's pinned program revision, checks
the image digest and verifies permission to invoke it with the supplied
inputs. Human approval must cover the requested capabilities and scope.

### Authority and frame descriptors

| Level | Authority |
| --- | --- |
| Human | Approves a revision, its capabilities and scope. |
| Program | Declares node requirements and constraints on invocations. |
| Run | Carries the approved bounds for this execution. |
| Process | Establishes an isolation boundary and holds resources within the run's bounds. |
| Frame | Holds effective credentials, working directory and the descriptors available to this invocation. |

Use the existing handle mechanism for descriptors. A descriptor is a
frame-local name for a resource held by the process, with rights for that
binding. The shell owns live OS handles and provider connections. The core
tracks logical identities and permissions that can be reconstructed on replay.

```text
Frame A   fd 3 → report, read
Frame B   fd 3 → report, read + write
Frame C   fd 3 → unbound
```

The core resolves the descriptor against the issuing frame, then checks
the operation and scope. A number copied from another frame grants nothing.
A child receives only explicitly authorized bindings. A caller can be
allowed to invoke a more privileged child without receiving the child's
descriptors. Returning releases that frame's bindings. Other live bindings
to the same resource remain valid.

### Migrating process state

[`system/kernel/process`](../system/kernel/process/README.md) manages the
interpreter for a process. Preserve experiment 81's literal-site checks
for authored and derived strings. How concurrent branches share Starlark
globals and evaluation state remains open. The provider session stays in
the host.

Split `act.Frame` by responsibility.

| Frame field | Becomes |
| --- | --- |
| `Held`, `Next`, `Tools` | Process resource table with frame-local descriptor bindings |
| `WorkingDirectory` | The frame's working directory |
| `Author` | The frame's effective credentials determine who may create rather than derive |
| `Returned` | The frame's return value |
| `Selection` | Split. `RuntimeVersion` belongs to the process. `Focus` and `NativeGo` are conversion settings and move to the runtime |

`Selection` can't move whole. The kernel's `SetVersion`, `SetNativeGo` and
`SetFocus` write into it, so moving it would make the kernel depend on the
runtime.

The kernel defines the effect and response contract. Today `experiment/node`
imports `manual` and `readonly/spec`. Runtime tools supply manuals and
specifications in the proposed layout.

## The process interface

Images call the process interface. These are Skyra's system calls. They exist
today as primitives `Boot` installs in every image: `declare`, `remember`,
`fresh`, `state`, `evaluate`. Name them as one interface.

The kernel installs the interface as Starlark builtins. The image calls them
to read inputs, run programs and return an answer or an `End`. Each image pins
the interface version it expects, and replay checks that version. Adding a
builtin changes the kernel trust boundary.

### Model inference through Exec

**Remove `Driver.Ask` from the target kernel interface.** Runtime 110 installs
`ask(delta)` in every trusted image. In `system/`, a node declares model access
and the core checks the active frame's grant. It emits an `Execute` request
through the same transaction protocol as other external operations. The
shell dispatches it through `Exec`. The [host provider adapter](../system/host/provider/README.md)
owns the session and translates the structured input into a provider call.

Preserve the [incremental conversation behavior from experiment 78](../controller/apprentice/typesys-prototype/experiment/78-think/README.md)
when moving [Studio](../controller/apprentice/typesys-prototype/experiment/studio/main.go)
to the new path.

- Keep the system prompt and model settings stable. Send only the new input
  through stdin, including any pending review decisions or wake event.
- On restart, restore the [Claude session](../controller/apprentice/typesys-prototype/drive/session.go)
  with its committed ID, original working directory and matching system prompt.
  If the prompt changed or an interrupted turn left the session uncertain,
  start a fresh session with the committed conversation context.
- Replay exchanges recorded by `system/` without contacting the provider.

**Migration check.** A temporary runtime 110 prototype used the real Claude
adapter with a simulated CLI. The original and `Exec` paths produced identical
arguments, working directories and stdin for the initial request, a tool
observation and a follow-up after restart. The test verified request equivalence.
It did not measure live cache hits or cost. A session ID alone cannot guarantee
a [prompt cache hit](https://platform.claude.com/docs/en/build-with-claude/prompt-caching).

## The library and capabilities

The project node declares what it needs. The Human authorizes a revision.
The kernel checks each operation against the active frame's grants within
the limits of the program, run and process.

| Question | Answer |
| --- | --- |
| What can the process discover? | The catalog describes available operations. Discovery grants no authority. |
| What does this node request? | Its declared capabilities and scope. |
| What may this run use? | The kernel installs only grants covered by Human approval and current workspace limits. |
| What appears in `tools.*`? | The active frame's bound tools. Today `act.Doc(frame)` and `tools.help()` describe them. |

The base library operates on held values. `find`, `inspect`, `hold` and paging
require no additional authority.

`act/` splits three ways:

| Goes to | Files |
| --- | --- |
| Kernel | `session.go` (as process), `handle.go`, and `Frame`, `Caller`, `End`, `Refusal` from `lib.go` |
| Base library, owner open | `find.go`, `inspect.go`, `pages.go` |
| Runtime conversion | `draft.go`, `decision.go`, `revision.go`, `selection.go`, probably `discovery.go` |

## Think and the Human are peers

Think can read the workspace, consult the catalog and propose changes.
The Human controls write authority. Studio's Human column in ⌘O sets the
workspace limit, and pending approvals provide a place to review proposals.

A change to `.skyra/project.json` can request new authority. Only Human
approval can grant it. Approval must cover the node revision, resolved image
digest, capabilities and scope. Changing any of those requires fresh approval
before the new definition can run.

For example, Think could request that an Act node update a report. The kernel
must check whether Think may invoke that node with those inputs. If approved,
the Act frame receives its own scoped write grant. Think never receives
`write`. Approval to update one report must not let a caller substitute an
arbitrary destination.

Experiment 85 allows direct delegation under the Human grant. The proposed
model separates permission to invoke a node from permission to perform its
operations. The rules for reusable approvals remain open.

## Who reads and writes state

The core owns logical transitions. The shell owns durable storage and live
resources. Runtime tools persist the project manifest and change workspace
files. Editing the manifest cannot modify the pinned program of a live run.

### Journal transaction

Studio currently saves completed turns. A crash after a write can leave
no record of the call. The [durability note](durability-was-lost-during-experiments.md)
describes the failure. In `system/`, the core starts a transaction by emitting
the proposed state and the work it intends to authorize. The shell writes
that record and returns a response to the core.

For example, a frame requests a write through a descriptor. Each row is a
separate interaction between the core and shell for the same transaction.

| Phase | Core emits | Shell returns | Core reaction |
| --- | --- | --- | --- |
| Record intent | `Effect(pending, Commit(intent))` | `Response(pending, Committed)` | Authorize dispatch only after durable acknowledgement. |
| Perform operation | `Effect(ready, Execute(write))` | `Response(ready, observation)` | Compute the resulting state, including any operation error. |
| Record outcome | `Effect(result, Commit(outcome))` | `Response(result, Committed)` | Publish the result and resume eligible frames. |

The labels `pending`, `ready` and `result` represent phases of the same
transaction. The intent includes the proposed transition and authorized operation. The
outcome records the observation and resulting transition. A journal
acknowledgement advances the pending phase directly, so acknowledging a
commit does not itself require another commit. A purely internal transition
can record its state and finish on acknowledgement without external dispatch.

If the intent write fails, withhold the operation. If the operation may have
run but its outcome is missing, keep it unresolved and reconcile before any
retry. A failed outcome commit must never cause a second execution by itself.

### Recovery and replay

Reconstruct suspended interpreter execution by replaying the pinned program
and images with recorded inputs, observations and message order. The shell
records external events and any scheduling inputs that cannot be derived from
run state. Rebuild each branch up to its suspension point without repeating
live effects. The Go call stack is temporary. Stop restoration on a replay mismatch.

### Acceptance checks

- Repeating a step with the same inputs produces the same state and effects.
- A missing intent acknowledgement prevents dispatch. A duplicate
  acknowledgement cannot dispatch a second write.
- A crash after a write but before its outcome is durable leaves an
  unresolved intent. Recovery must not repeat the write blindly.
- Two branches can both use descriptor 3. A write granted to one branch
  must still fail in the read-only branch.
- Replaying an interrupted branch reconstructs its suspension point without
  contacting a provider, sending a notification or writing a file.

## Friction follows the layer

A change under `kernel/` takes the heavy path. A change under `image/` is an
image swap, gated by replay. A change under `runtime/` is a tool change. See
[blast radius](blast-radius-before-approval.md).

## Open questions

1. **Approval and invocation.** Where do we store trusted approvals separately
   from editable project data? Which callers and input constraints can an
   approval cover, and when must the Human review an individual run?
2. **Catalog and base library.** Who assembles the catalog from runtime
   specifications? Where do pure helpers live so the kernel can bind tools
   without importing runtime or image packages?
3. **Migration.** How should existing project nodes acquire image references
   and capability declarations? How should Studio start a conversation before
   a workspace has a runnable node?
4. **Memory policy.** Which globals and evaluation state can branches
   share? How are budgets enforced, and
   which values, if any, survive process exit or run completion?
5. **Branch lifetime.** What happens when a parent returns before its async
   children finish? How do cancellation and errors propagate across a join?
6. **Communication and completion.** Who creates endpoints? Can messages
   transfer handles? How should a run handle blocked receivers, failures or
   processes still running when the initial process exits?

## Later

Experiment 80's loader restricts each child's executable list and directory
to its parent's. Keep those checks in the current loader. Before replacing it,
define how invocation permissions and directory scope compose across multiple
levels of approved nodes.
