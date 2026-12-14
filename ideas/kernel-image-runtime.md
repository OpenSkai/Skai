# Kernel, image, runtime

2026-12-13 · Layers for the restructure after runtime 110

The kernel enforces, the image decides, the runtime acts.

| Layer | Holds | Today |
| --- | --- | --- |
| Kernel | Starlark interpreter, node, process, handle table, process interface, capability checks, `Driver`, journal | `79-runtime-images`, `experiment/node`, parts of `act` |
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

## Node and process

A node is the descriptor that gets spawned. A process is its running instance.

- **Node** is data: goal, directory, executables, image name, results. The
  kernel checks authority against it, and it can't enforce rules on a type it
  doesn't own. `node.Exec` and `node.Observation` go with it. They are the
  `Driver` contract between kernel and runtime.
- **Process** replaces `act.Session`. "Session" is overloaded: `drive/session.go`
  is the provider session, and experiment 85's "new session" means something
  else again. A process holds the Starlark globals that persist between
  programs, the eval loop, and the literal sites that decide which strings are
  authored and which are derived (experiment 81's context rule).
- **The handle table** comes out of `act.Frame`. Frame holds more than handles,
  so split it rather than rename it:

| Frame field | Becomes |
| --- | --- |
| `Held`, `Next`, `Tools` | The handle table |
| `WorkingDirectory` | The process's working directory |
| `Author` | The process's credentials: who may create rather than derive |
| `Returned` | The process's exit value |
| `Selection` | Split. `RuntimeVersion` belongs to the process. `Focus` and `NativeGo` are conversion settings and move to the runtime |

`Selection` can't move whole. The kernel's `SetVersion`, `SetNativeGo` and
`SetFocus` write into it, so moving it would make the kernel depend on the
runtime.

The kernel doesn't depend on the runtime. Today `experiment/node` imports
`manual` and `readonly/spec`. In `kernel/node`, the kernel knows executables by
name and grant only. Manuals and specs stay in the runtime.

## The process interface

Images call the process interface. These are Skyra's system calls. They exist
today as primitives `Boot` installs in every image: `declare`, `remember`,
`fresh`, `state`, `evaluate`. Name them as one interface.

`ask` is installed today too, but it sends data to the provider, so it touches
the world. It becomes a capability, held by images that talk to a model, not a
primitive every image gets.

- **Versioned.** An image pins the version it was built against, and replay
  checks it.
- **A trust boundary.** Every method is kernel surface. Keep the set small, and
  adding one takes the heavy path.
- **The node contract made concrete.** The kernel defines what a node is. An
  image implements the node contract (take what was received, run, return an
  answer or an `End`) by calling the process interface, the way a binary
  implements `main` and makes system calls.

Images reach it through Starlark builtins the kernel installs. It is not a Go
interface that images implement.

## The library and capabilities

Anything that touches the world is a capability. Anything that doesn't is
base. `find`, `inspect`, `hold` and paging only work on held values and carry
no authority.

The library should not own capabilities. Who owns the capability list is
open (see open questions). `act.Doc(frame)` and `tools.help()` build the
`tools.*` surface from the granted tools today.

`act/` splits three ways:

| Goes to | Files |
| --- | --- |
| Kernel | `session.go` (as process), `handle.go`, and `Frame`, `Caller`, `End`, `Refusal` from `lib.go` |
| Base library, owner open | `find.go`, `inspect.go`, `pages.go` |
| Runtime conversion | `draft.go`, `decision.go`, `revision.go`, `selection.go`, probably `discovery.go` |

## Think and the Human are peers

Think reads. The Human writes. Think proposes. The Human approves.

- Think stays read-only and can read the global capability catalog.
- The Human holds everything effectful.
- Nothing effectful happens on Think's authority.

Tree commits, implementation commits, behavior revisions and pending approvals
already work this way. The Human column in ⌘O is the owner's grant, and
pending approvals is the approval UI.

Delegation doesn't fit yet. Experiment 85 lets a Think parent delegate a write
to an Act child directly. How that works under this rule is open.

Tree attenuation was set aside. To let Think delegate a write, Think would have
to hold `write`, owning authority it never uses. Every parent would carry the
union of its descendants' needs, which cuts against the ownership boundaries.
With two peers and one owner, nothing escalates without passing through the
Human.

Kept out of the kernel:

- Scheduling and supervision: child order, retry, skip, fail upward. That is
  policy, so it belongs in the image.
- The project tree: intents, source, evidence. That is data for runtime
  tools.

## Who reads and writes state

| State | Owner | Access |
| --- | --- | --- |
| Process: globals, handle table, credentials | Kernel | Image only through the process interface |
| Journal: turns, calls, intents before effects | Kernel | Every effect passes through `Driver.Exec`, so only the kernel can guarantee the record comes first |
| World: files, `.skyra/project.json` | Runtime | Kernel authorizes and records each call, never performs the write |

Today Studio saves the journal, and only after a turn completes. That is how
write-ahead was lost (see [durability](durability-was-lost-during-experiments.md)).
`trace.go` `Record` is already in the kernel package, so the move is half done.

If the image touches state only through the process interface, and the kernel
journals every effect, the image's state is a function of the journal. Replay,
image swaps and durability become one mechanism.

## Friction follows the layer

A change under `kernel/` takes the heavy path. A change under `image/` is an
image swap, gated by replay. A change under `runtime/` is a tool change. See
[blast radius](blast-radius-before-approval.md).

## Open questions

1. **Who owns the capability list?** Not the library. The image, the node and
   the grant each have a claim today: a node carries `executables`, an image
   knows what it can use, and the grant says what's allowed. Decide the owner
   first. What list a node carries follows from it.
2. **Where the base library lives.** If the kernel installs it from `image/`,
   the kernel depends on the image layer. This is the same question as 1:
   whoever owns the capability list likely owns how a library is assembled.
3. **Delegation under "Think proposes, the Human approves".** Today Think
   delegates a write to an Act child directly (experiment 85). Either that
   becomes a proposal the Human's authority carries out, or it needs another
   rule.

## Later

- Experiment 80's loader rules: a child's executables a subset of its parent's,
  and its directory inside its parent's. Left in the loader for now.
- Authority across multi-level trees, once Act trees spawn their own children
  in real use. The ocap options are tree attenuation, which needs parents to
  hold what they pass, or a powerbox, where authority comes from the owner and
  a child beyond its parent's usable set needs approval.
- Static and dynamic subdirectories (needs a rebuild against swappable while
  running) were too clean for now. Revisit after the runtime eats itself.
