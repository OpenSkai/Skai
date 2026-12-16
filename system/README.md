# Skyra system

This Go module implements the [runtime plan](../ideas/kernel-image-runtime.md).
The [decision log](../ideas/seam.md) covers the rough seams and integration
limits. It is a fresh start: nothing from the prototype is ported here, and
[Studio on the kernel](../ideas/studio-on-the-kernel.md) lists what was cut.
[Studio](../studio/README.md) uses this module for new conversations, the
editor and Plan actions. Its [desktop bridge](host/studio/bridge.go) turns
the desktop's toggles into an approval and drives one kernel run.
The bundled legacy worker handles earlier conversations.
Use a separate journal for every system run.

## Try a read-only run

Run these commands from this directory on macOS or Linux with Go 1.25.
The example grants a single file descriptor to the Act image.

```sh
go test -race ./...
go vet ./...
go build -o /tmp/skyra-system ./cmd/system
/tmp/skyra-system -program examples/read.json -digest
```

Review [the manifest](examples/read.json) and save the following JSON in a
private host directory outside the workspace. Replace both workspace paths
with the same absolute, canonical directory containing a UTF-8 report.txt.
Replace DIGEST with the printed digest of the reviewed program.

```json
{
  "Workspace": "/path/to/workspace",
  "Allowed": ["read"],
  "Human": {
    "Workspace": "/path/to/workspace",
    "Program": "DIGEST",
    "Grants": ["read"],
    "EntryInput": "done(tools.read(3).stdout)"
  }
}
```

```sh
/tmp/skyra-system -program examples/read.json -authority /private/host/authority.json -journal /private/host/run.log
/tmp/skyra-system -authority /private/host/authority.json -journal /private/host/run.log
```

The second invocation replays the pinned program. Act returns a JSON delta
with held values and the program's End. Replay performs no external work.
The active worker repeats safe operations and checks file witnesses. When
a decision is needed, other runnable branches continue. The CLI prints
the unresolved transactions to stderr. Rerun the recovery command with
`-resolve TX -choice keep`, `retry` or `abandon` for each decision. A retry
still enforces the original operation's preconditions.

Studio offers recovery for Think and write-enabled editors. For a saved
Plan challenge, reconstruction, verification, build or apply, use
`go run ./cmd/project resume DIRECTORY ID`. The ID is the journal filename
without `.jsonl` under the user's Skyra Studio Plan directory. Append
`TX CHOICE` for a human decision. Recovery checks the original workspace,
authority and built-in review digest.

## Host and image contract

Use [boot.Open](host/boot/boot.go) to embed a worker. Start accepts a run ID
and approved input. Send delivers a host event. Drive with a nil event resumes
runnable frames. A zero program on recovery loads the journal snapshot.

The built-in image references are `system/act`, `system/think` for one turn
and `system/conversation` for multiple turns. The latter expects a host-enabled
`user` endpoint with the node listed in Receivers, plus model and reply grants.
Pass `-claude-dir` with an absolute dedicated provider directory outside the
workspace to enable Claude. Send newline-delimited messages such as
`{"Endpoint":"user","Value":"Continue"}` on stdin. An empty value ends
the conversation. EOF leaves the worker suspended for recovery.

Custom [images](kernel/node/node.go) pin Starlark source with node.Pin and
define main(input). The image has declare, remember, fresh, state, evaluate,
exec, open, call, start, spawn, join, send, receive, exit, cd and notify. An ordinary
return completes the frame.

Set each route's `Mode` to `sync`, `async` or `both`. Use `call(node, input)`
to wait or `h = start(node, input)` followed by `join(h)`. A bare `join()`
collects children in invocation order. A successful `start` returns an integer.
On refusal, inspect `h.error` when `type(h) != "int"`. The caller can join a
running child and retry. The program's optional `Caps` object
sets `Model` and `Exec` independently. Both default to five. The authority
can lower each limit. A write grant lends the region until the child returns.
An overlapping sibling grant fails before provisioning.

### Descriptors

A binding names a file or a directory with rights from a closed vocabulary:
`read`, `list`, `write`, `edit` and `mkdir`. Rights on a directory apply to
everything beneath it. Every file operation names a descriptor and a path
relative to it, such as `tools.read(3, name)` or `tools.write(3, name, text)`.
An empty path names the bound resource itself. The kernel rejects absolute
paths and any `.` or `..` element, checks the right the operation needs and
records the resolved workspace path in the journal intent.

`open(fd, path, rights)` derives a frame-local descriptor beneath `fd` with a
subset of its rights and returns the new number. It touches no disk and replay
derives the same number. `cd` succeeds only beneath a descriptor the frame
holds with `read` or `list`. A number passed to another frame grants nothing
there, and returning releases every descriptor the frame held.

A derive-only frame must supply paths and values from held values. An
approved create grant permits authored strings. The [runtime catalog](runtime/executables/runtime.go)
lists each operation with the rights it needs. [list.json](examples/list.json)
binds the workspace directory instead of one file. Approve its program with
`Grants` and `Allowed` set to `["list", "read"]` and an entry input such as:

```python
for name in tools.ls(3).stdout.lines():
    if name.text == "report.txt":
        done(tools.head(3, name).stdout)
```

### Studio and Plan

Studio is a projection of this model. The [bridge](host/studio/bridge.go)
writes a program and an approval in the same formats as `-manifest` and
`-authority` to its host state directory and loads them through
[boot.Approved](host/boot/boot.go). The desktop's Human and Think columns
toggle commands, and each maps onto one descriptor right when the approval
is written. An approval is never replaced, so changing what Think holds
needs a new conversation. Think runs the `system/conversation` image with
the workspace bound read-only. The editor runs `system/act` once, or a
REPL image across several programs, with the Human's rights. A supervised
worker locks its journal only while it drives, so a replacement can replay
it between turns.

Plan actions run through [cmd/project](cmd/project/main.go), one kernel run
per button press. The [Plan service](runtime/executables/plan/plan.go) reads
and saves the project. The reconstruction loop (`plan.challenge`,
`plan.reconstruct`, `plan.verify`, `plan.build` and `plan.apply`) runs as
[built-in programs](kernel/run/pipeline.go). The kernel journals each model
call, private check and publication as a separate step. The writer and
challenger are model steps that supply data only; trusted Go validates the
reply and chooses where output goes. Package and behavior tests run in
independent private directories after compilation. An interrupted binary
publication requires review.

Each built-in names the root of its descriptor and declares its rights and
non-file capabilities such as `native_go` in the
[operation table](kernel/capabilities/policy.go). The separate
`publish_evidence`, `publish_challenge` and `publish_runtime` grants let each
built-in bind only its own output file under `.skyra/conversion`,
`.skyra/challenges` or `build/runtimes`. Runtime builds target this module's
Studio worker.

## Kernel

The [functional core](../ideas/kernel-image-runtime.md#functional-core-and-imperative-shell)
computes the next run state and effects from a pinned program, the current
run and an event. The imperative shell drives the loop, writes the journal,
dispatches authorized work and returns responses. Each process has a cactus
stack of node invocations.

A run's cost grows with the work done ([linear-cost runs](../ideas/linear-cost-runs.md)).
Each frame's image runs in its own goroutine and blocks at each request. The
machine keeps these live evaluators in a cache keyed by frame and history
position; a miss, as after recovery, rebuilds one from the pinned source and
the frame's history. The cache never changes a step's result. Run state keeps
each frame's history length and running hash, not the exchanges, and a step
copies only the frames and processes it writes. Each record's `StateDigest`
is `H(previous digest, event, state change)`, so replay checks the chain
record by record. Journal format 5 pins the executable catalog. Earlier
system journals need their original runtime. There is no in-place migration.

- [Run](kernel/run/README.md)
- [Node](kernel/node/README.md)
- [Process](kernel/process/README.md)
- [Handles](kernel/handles/README.md)
- [Capabilities](kernel/capabilities/README.md)
- [Journal](kernel/journal/README.md)

## Image

Direct evaluation and context construction within a turn. The core applies
the program’s coordination and resource policies.

- [Think](image/think/README.md)
- [Act](image/act/README.md)

## Runtime

Carry out authorized operations and collect evidence.

- [Executables](runtime/executables/README.md)
- [Conversion](runtime/conversion/README.md)
- [Reconstruction](runtime/reconstruction/README.md)

## Host

Start and supervise workers and connect them to providers.

- [Supervisor](host/supervisor/README.md)
- [Provider](host/provider/README.md)
- [Boot](host/boot/README.md)
