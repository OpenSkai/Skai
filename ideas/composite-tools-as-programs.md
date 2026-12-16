# Composite tools as programs

Decision · 2026-12-15 · Builds on [concurrent branches](concurrent-branches.md)

Reconstruction, verification, challenge and apply each run a pipeline of
model calls, builds, tests and evidence writes. Today each pipeline is one
`Execute`, with one intent and one outcome in the journal
([Studio tools](../system/runtime/executables/studio/runtime.go)). The
kernel sees "this tool may run," and nothing inside it.

## Status

**Not started** as of 2026-12-15. Each composite is still one `Execute`. The
decision logic it will call now lives in `system/`. It is pinned by
`TestPrototypeVectors`: 22 cases and 93 steps recorded from the prototype,
with 0 mismatches. The 5,470-case reconstruction baseline also passes.
Phase 6 must leave both unchanged.

Known issue: the reconstruction stager
(`system/runtime/reconstruction/native/studio.go`) still copies the
prototype module into system builds. The prototype's files are therefore
in the evidence fingerprint, and a prototype change would invalidate
evidence for system code. Stop staging it for the system module, and add
a test that a prototype change leaves a system candidate's fingerprint
unchanged.

## Why

- **A crash can't be resumed.** One unresolved intent covers the whole
  pipeline, so recovery can't tell which steps ran. A person checks the
  project and its evidence by hand, and a retry pays for every model call
  again.
- **The pipeline bypasses the kernel.** Its model calls and builds don't
  count against the per-kind caps. Its evidence writes take no exclusive
  write region and produce no stale-context notices. The authority checks
  never see which files it writes.
- **The journal can't show what happened inside,** such as what the
  challenger said or which test failed.

## Decision

Each composite becomes a program, run by the kernel like any other.

```text
reconstruct
  ├─ writer        frame · model
  ├─ challenger    frame · model
  ├─ judge         frame · model
  ├─ compile       exec
  ├─ test          exec
  └─ record        file write through a descriptor
```

- Every step is a journaled effect. A crash resumes at the last committed
  step, and finished model calls aren't repeated.
- Model calls and builds count against the caps. Evidence writes take write
  regions and produce stale-context notices.
- Independent steps run as async branches within the caps.
- The decision logic stays as pure Go functions the frames call: whether a
  verdict is valid, whether evidence matches the candidate, whether a
  review is stale. The golden vectors that prove those functions match the
  prototype keep proving it after the restructuring.

**The composite programs are built into the system,** pinned like the
built-in images, and not project nodes. They are the review machinery
that approves a project's changes. A project that could edit them could
weaken the reviews of its own changes. Changing one is a kernel-path
change, with the friction that implies under
[blast radius](blast-radius-before-approval.md).

A frame invokes a composite through a route like any other node. The
composite's own frames receive only the descriptors and capabilities its
program declares, attenuated from the caller as usual.

## Tests

- A crash after the challenger's outcome commits resumes at the judge
  without repeating the writer or the challenger.
- Five concurrent reconstructions stay within the `model` cap.
- An evidence write overlapping another live write region is refused at
  provisioning.
- The golden vectors for every evidence check pass unchanged.
- The journal shows each step's intent and outcome.
