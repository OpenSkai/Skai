# Kernel, image, runtime

2026-12-13 · Layers for the restructure after runtime 110

The kernel enforces, the image decides, the runtime acts.

| Layer | Holds | Today |
| --- | --- | --- |
| Kernel | Starlark interpreter, capability checks, `Driver`, node, session state, journal | `79-runtime-images`, `experiment/node` |
| Image | Lifecycle and policy: turns, retries, limits, context rules | `think.star`, `act.star` and the image versions in 81 to 110 |
| Runtime | Executables, where effects happen | `readonly`, `85-first-writes`, conversion tools |

This is mechanism separated from policy, as in capability microkernels
(KeyKOS, seL4) and in Erlang's VM, OTP behaviours and ports.

"Image" rather than "core". The code already says image (`images.Boot`,
`ImageSHA256`, replay on the original image), and "core" reads as the most
trusted layer, which is the kernel. Unlike a Smalltalk image, ours holds the
program, not the running state.

A host sits above the three: Studio, the supervisor, the boot CLI and the
Claude driver. The supervisor swaps kernels, so it can't live inside one.

## The kernel knows the execution tree's authority

Experiment 80's rules are security invariants:

- A child's executables are a subset of its parent's.
- A child's directory stays inside its parent's.
- Results reach the parent only by being returned.

Today they live in 80's loader. The kernel's `Boot` checks a node only
against the allowed list, so another loader could skip them. Move them in.

The tree also gives revocation a path. Experiment 84 already removes a Human
grant from Think. With the tree in the kernel, revoking from a parent reaches
every descendant. seL4 keeps a capability derivation tree for the same reason.

Kept out of the kernel:

- Scheduling and supervision: child order, retry, skip, fail upward. That is
  policy, so it belongs in the image.
- The project tree: intents, source, evidence. That is data for runtime
  tools.

## Node lives in the kernel, images implement it

Node is two things today.

- **The descriptor** is data: goal, directory, executables, image name,
  results. The kernel checks authority against it, and it can't enforce rules
  on a type it doesn't own. `node.Exec` and `node.Observation` go with it.
  They are the `Driver` contract between kernel and runtime, Skyra's system
  call interface.
- **The contract** is behavior: take what was received, run, return an answer
  or an `End`. The kernel defines it and every image implements it, the way
  an OS defines a process entry point and every binary implements `main`.
  The image says how a node runs. The kernel says what a node is and what it
  may touch.

Not in the runtime. The runtime is what a node calls, and the kernel shouldn't
depend on the layer it polices.

That dependency exists today: `experiment/node` imports `manual` and
`readonly/spec`. When it moves to `kernel/node`, the kernel knows executables
by name and grant only. Manuals and specs stay in the runtime.

## Who reads and writes state

| State | Owner | Access |
| --- | --- | --- |
| Session: held values, handles, globals, authority tree | Kernel | Image only through primitives: `declare`, `remember`, `state`, `fresh` |
| Journal: turns, calls, intents before effects | Kernel | Every effect passes through `Driver.Exec`, so only the kernel can guarantee the record comes first |
| World: files, `.skyra/project.json` | Runtime | Kernel authorizes and records each call, never performs the write |

Today Studio saves the journal, and only after a turn completes. That is how
write-ahead was lost (see [durability](durability-was-lost-during-experiments.md)).
`trace.go` `Record` is already in the kernel package, so the move is half done.

If the image touches state only through kernel primitives, and the kernel
journals every effect, the image's state is a function of the journal. Replay,
image swaps and durability become one mechanism.

## Friction follows the layer

A change under `kernel/` takes the heavy path. A change under `image/` is an
image swap, gated by replay. A change under `runtime/` is a tool change. See
[blast radius](blast-radius-before-approval.md).

## Later

Static and dynamic subdirectories (needs a rebuild against swappable while
running) were too clean for now. Revisit after the runtime eats itself.
