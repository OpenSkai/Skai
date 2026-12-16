# Composite tools as programs

Decision · 2026-12-15 · Builds on [concurrent branches](concurrent-branches.md)

The kernel schedules the model calls, checks and evidence writes behind
[Studio tools](../system/runtime/executables/studio/runtime.go). Each
step has its own durable intent and outcome.

## Status

The [built-in runner](../system/kernel/run/pipeline.go) handles single-node
reconstruction, challenge, verification, build and apply, including the draft
variants. Each invocation gets a frame. The existing writer, challenger and
judge remain separately requested operations. Independent package and
behavior checks fork into child frames and join in declaration order.

[Recorded steps](../system/runtime/steps/steps.go) let a worker rebuild a
private staging directory and reuse committed outcomes. Changed inputs fail
the continuation. A final runtime build and binary publication share one
step, so an interrupted publication requires human review. Batch proposal
decisions and reverification still run as outer operations.

The standalone system module no longer stages the prototype. The
[fingerprint test](../system/runtime/reconstruction/native/studio_test.go)
checks independence. The prototype vectors and 5,470-input baseline remain
in the test suite alongside [recovery and cap tests](../system/kernel/run/composite_test.go).

## Why

A single intent for the entire tool hid completed model calls, failed tests
and partially published evidence. Recording each effect lets recovery reuse
completed work and lets the scheduler enforce the same caps and exclusive
write regions across native tools and ordinary frames.

## Decision

The system supplies the program behind each operation. For example, a
single-node verification runs the following steps.

```text
verify
  ├─ list and compile
  ├─ fork
  │    ├─ package tests
  │    └─ behavior comparison
  ├─ join results in declaration order
  └─ record evidence through a scoped descriptor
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
program declares, attenuated from the caller as usual. The caller must
hold the relevant publication grants. Each built-in can bind an exact file
only in its declared output region.

| Grant | Output region |
| --- | --- |
| `publish_evidence` | `.skyra/conversion/` |
| `publish_challenge` | `.skyra/challenges/` |
| `publish_runtime` | `build/runtimes/` |

Studio ties review publication to the existing `cat` and `ls` grants. Think
retains read-only workspace access. Applying a source edit also requires
the caller's edit descriptor for that path.

## Tests

- A crash after the challenger's outcome commits resumes at the judge
  without repeating the writer or the challenger.
- Five concurrent reconstructions stay within the `model` cap.
- An evidence write overlapping another live write region is refused at
  provisioning.
- The golden vectors for every evidence check pass unchanged.
- The journal shows each step's intent and outcome.
