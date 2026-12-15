# Decisions in the system runtime

These decisions apply to [kernel, image, runtime](kernel-image-runtime.md) in
[system](../system/README.md). Runtime 110 and its Studio conversations keep
their existing paths.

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

**Invocation and tool access are separate.** The first matching route selects
call or spawn, exact input or explicit AnyInput, and waiting behavior. A route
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
different branches. The supplied shell executes handlers serially, so a slow
provider delays another runnable branch. FIFO scheduling and the recorded
event order keep replay deterministic. See the [delayed response test](../system/kernel/run/run_test.go).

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

**One new log per run.** Version 1 uses locked, newline-delimited JSON with a
pinned program in the start record. Each record includes the event and a
digest of the proposed state. An intent also includes the authorized work.
Full snapshots on every event would duplicate the growing transcript.
Replay recomputes transitions and compares records. The journal contains
sensitive input, observations and provider metadata. It needs private host
storage and a retention policy. It is neither encrypted nor tamper-proof.

**An unknown outcome stays unknown.** A failed commit stops the worker.
A torn last line or replay mismatch stops restoration. A durable intent with
no outcome blocks dispatch, even when the crash might have preceded the
operation. After inspecting the external result, the host supplies an
observation through Shell.Reconcile. This can require human intervention.
It avoids silently repeating a write, notification or provider request.
The CLI leaves reconciliation to the embedding host.

**Sessions are host resources.** Model requests use Exec. A committed ID,
working directory, system prompt, model and effort must match for resume.
Changed settings or a reconciled uncertain request start a fresh session with
committed exchanges. Only deltas go to a resumed CLI. The simulated CLI tests
exercise stdin, arguments and directory. They make no claim about live
provider availability, cache hits or cost.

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
