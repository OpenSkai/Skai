# Directory descriptors and the Studio projection

Decision · 2026-12-15 · Supersedes the Studio authority sections of [seam](seam.md)

The system's authority model is the source of truth. Studio is a projection
of it: it displays and edits the same program, approval and journal the
[system CLI](../system/cmd/system/main.go) uses, and holds no authority of
its own.

## Status

**Implemented** as of 2026-12-15 in `34a997b` (descriptors and logical `open`)
and `da082ce` (Studio projection). The open questions are settled under
[Decided](#decided).

- Not yet built: exclusive write regions and stale context, which are in
  [concurrent branches](concurrent-branches.md).
- Known issue: a kernel image's `state()` reports the frame's current
  descriptors. If that output reaches a request and `open` later changes
  the descriptors, a rebuild fails with a replay mismatch where the live
  path doesn't. See [linear-cost runs](linear-cost-runs.md#status).
- `act`'s legacy selection path (`selection_legacy.go`) was kept. It still
  runs whenever `LocalInspection` is false. Decide whether to delete it.

## Why

The Studio cutover went around the [descriptor model](kernel-image-runtime.md#authority-and-frame-descriptors).

- Studio binds fd 3 to the whole workspace with a parallel set of rights,
  `studio.write`, `studio.cd` and so on
  ([bridge](../system/host/studio/bridge.go)). The kernel checks only that
  fd 3 has the right. The path travels inside an opaque request value that
  the Studio runtime adapter resolves, so the kernel and journal never see
  which file an operation touches.
- Studio approves itself. The bridge builds the Human approval from the same
  operation list it generated, so the grants always equal what was allowed.
  A second approval system, the prototype's Human grant list, sits beside it.
- The CLI model has no way to acquire a descriptor after a frame starts.
  Every binding is fixed at entry, as in the [read example](../system/examples/read.json).
  That suits a node that updates one report. It can't support a Think frame
  that explores a workspace, which is why Studio went around it.

## Directory descriptors

A binding can name a directory. Its rights apply to everything beneath it.

```text
Frame A   fd 3 → src/      read
          fd 4 → reports/  read + write
```

**Open derives a descriptor.** `open(fd, path, rights)` returns a new
frame-local descriptor for `path` beneath the directory bound to `fd`.
The core checks that the path is relative and stays within the directory,
and that the requested rights are a subset of the parent descriptor's.
This is the Capsicum and WASI model, and the runtime already resolves each
component with `openat` and `O_NOFOLLOW`.

**Every file operation names a descriptor and a relative path.** The core
resolves both to a workspace path, checks the right for the operation, and
puts the resolved path in the intent. The journal and Studio see exactly
which file each operation touches. The `studio.*` rights and the opaque
request value go away.

**Rights are a closed vocabulary.** For example: `read`, `list`, `write`,
`edit`, `mkdir`. Composite runtime tools, such as reconstruction,
verification and project queries, declare the descriptor rights they need,
plus any non-file capability such as Native Go. They don't get their own
right names.

**Open is a logical operation.** It changes only the frame's descriptor
table, so replay derives it without touching the disk. Existence and
symlink checks happen when an operation uses the descriptor.

**Directories bound the working directory.** `cd` succeeds only into a
directory beneath a descriptor the frame holds with `list` or `read`.

**Attenuation follows the existing rules.** A child receives only the
bindings its route grants, each a subset of what the caller may pass.
Returning releases a frame's derived descriptors. A descriptor number copied
from another frame grants nothing.

Think holds a read-only directory descriptor and does not receive `write`,
as in [kernel, image, runtime](kernel-image-runtime.md#think-and-the-human-are-peers).
Writes happen in Act frames whose directory descriptors carry write rights
the Human approved.

## Studio as a projection

**One loader and one approval.** Studio produces a program and an approval
in the same formats the CLI reads, and starts the worker through the same
path. The approval lives in Studio's host state directory, outside the
workspace. The bridge stops synthesizing approvals, and the prototype's
Human grant list is removed.

**The Human controls edit the approval.** Turning on a right in the UI
writes a new approval for the program digest. As in the proposal, changing
the approval requires fresh approval before the new definition runs.

**The display is derived.** Studio shows paths by resolving descriptor and
path pairs from the journal. Editor recipes, held path origins, pending
drafts and inspector references keep their path presentation, mapped to and
from descriptors at the projection boundary.

## Decided

These were open questions. Decided 2026-12-15 while implementing.

1. **Vocabulary.** The rights are `read`, `list`, `write`, `edit` and `mkdir`,
   nothing else. Studio's per-command toggles map onto them: `cat`, `head`,
   `tail`, `grep`, `wc` and `file` need `read`; `ls`, `stat` and `du` need
   `list`; `pwd` needs none. Composite tools declare rights on the descriptor
   whose root they name, plus non-file capabilities, in the kernel's
   [operation table](../system/kernel/capabilities/policy.go). Project queries
   need `read` and `list`. Generation adds `model`. Verification and builds add
   `native_go`. Plan mutations need all five rights, and decide and apply add
   `native_go`. Why: a closed table can be checked by the core and shown in an
   approval. The composites write evidence under `.skyra` and `build` as their
   own output, which the frame can't direct. [Composite tools as
   programs](composite-tools-as-programs.md) replaces those writes with
   descriptor writes.
2. **One workspace directory, attenuated per node.** Studio binds fd 3 to the
   workspace root. A tree node binds its own directory beneath its parent's,
   with the rights its commands need. Why: one root keeps every journal path
   relative to the same workspace. A descriptor per node would be the same
   binding written twice. Attenuation already expresses the narrower scope.
3. **A live run keeps its approval.** A Human toggle while a run is live
   changes only what the projection displays, and the next run's approval.
   The worker never rewrites `approval.json`, and
   [WriteApproved](../system/host/boot/boot.go) refuses to replace one, so
   the change takes effect only in a new run that the Human starts. Resuming a
   conversation whose Human column changed fails with a request for a new
   conversation. Why: changing authority mid-run would make replay depend on
   when a toggle arrived. A new run makes the fresh approval explicit.
