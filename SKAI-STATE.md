# Skai programs, state, frames, and revisions

The [first implementation spec](SKAI-IMPLEMENTATION.md) follows one stroke from a logged emission to a live canvas and a durable revision.

**A handle is the stable identity of a thing.** For a mutable object, `current` selects which revision is live. An emission handle names a fixed record of one emission. A request and its response share a UUID but have distinct emission handles.

| Concept | Responsibility |
|---|---|
| Handle | Gives something an addressable identity |
| Type | Describes a value and can depend on a specific input |
| Frame | Captures the handles available during an act of creation |
| Function | Operates on inputs in a frame to produce outputs |
| State | Owns a collection of things and the rules governing them |
| Physics | Physics is how a state responds to an interaction. |
| Emission | Input presented to a core |
| Effect | Work a core asks its runtime to perform |
| Core | Walks its own state and applies its physics to determine the next state and effects |
| Runtime | Carries out effects and returns resulting emissions |
| Program | A core, its state, and its runtime |
| Supervisor | Coordinates the private cores and enforces scope at dispatch |
| Mount | Makes a program or state addressable in a particular scope |
| Link | Establishes a relationship between handles |
| Revision | Captures a particular version of something |
| Provenance | Records the creation frame in the type of each output revision |

## The core and runtime loop

```text
core.step(state, emission) → (next state, effects)
runtime performs an effect → zero or more emissions
```

**A core is always deterministic.** Given the same core version, state, and emission, it produces the same proposed state and ordered effects. Time, random values, file contents, human input, and model output enter through recorded emissions. A core can update state without requesting work. An effect can produce zero or more emissions, which may arrive later.

Neither a human nor an LLM is a core. An AI program’s core can move from ready to waiting, request inference, and decide how to handle a response. Its runtime speaks to the model. During replay, the core receives the recorded response and the model stays idle.

## A core walks its own state

During reduction, a core can match strings, follow paths, resolve local handles, and search the state available to it. A lookup can return a match or a miss immediately. Neither requires a `traverse` effect. When the result depends on which match comes first, the core defines a stable traversal order.

For example, Pencils can find a stroke by handle and walk its ordered points in one reduction. If a reference points to a file whose contents are absent from the snapshot, the core can still resolve the reference locally. Reading the missing bytes requires an effect. The runtime returns them in a new emission.

## Arrival, identity, and delivery

**The supervisor’s first effect is to log what arrived.** Record each incoming emission in arrival order, including replies. Wait for durable acknowledgement before proceeding. A receipt proves arrival. Delivery, successful execution, and a committed revision are separate facts.

Each arrival has a journal position. Each delivered emission has a handle and a definition. The definition identifies the producer and its dependencies and carries an identity for the output. These let programs ask two independent questions.

| Comparison | Example |
|---|---|
| Same producer and input revisions? | Two runs of the same AI revision with the same input revisions can yield different code. |
| Same output? | Different inputs can produce identical code. |

Here, dependencies are the input revisions supplied to the producing operation. A creation frame can include other available handles. Runtime dependencies describe what the resulting object needs to work.

A program chooses which comparison matters for its physics. A build tool might compare output to skip work while a provenance view still shows two different origins. Matching either way does not merge handles, suppress an interaction, or change the live revision.

**Pencils owns the live canvas.** The supervisor delivers a handle. Pencils keeps the handles active in its state and defines how they interact, where objects land, and what to draw. It can retain a proposed change while storage works. When the result arrives, Pencils applies its own physics to that result. The supervisor never rebuilds and pushes the canvas to Pencils after each interaction.

For the first implementation every dispatch goes through the supervisor, even between operations in the same program. A core can still walk its own state and compose deterministic reductions without dispatching anything.

## The supervisor is the root program

Boot creates the supervisor and its initial bindings, hands over ownership, and exits. The supervisor keeps running. Its core coordinates topology and pending interactions. Its runtime is composed of five private programs, each with its own core, state, and runtime.

| Internal program | State it owns |
|---|---|
| Register | The directory of available programs, their versions, and the operations they provide |
| Dispatch | Each scope’s live mapping from mount prefix to logical transport |
| Handle | Authoritative identities, types, immutable definitions, dependencies, and output identities |
| Revision | Version history, ancestry, and the current pointer for each mutable handle |
| Process | Instance placement, ownership, lifecycle, and attachment to a host |

**An emission must become a handle before dispatch.** After logging, the supervisor reducer uses the caller’s bound identity, invokes Handle, selects the receiving core through Dispatch, checks authority, then permits delivery. It composes these private reductions directly. Each child reducer returns its own next state and requested effects. The supervisor coordinates the combined decision. No public dispatch is needed to create the first handle or resolve the first route.

The supervisor establishes authoritative handles and validates their types using its view of the tree. Each application defines equality for its own purposes. Local equality never grants additional access or rewrites another program’s identities.

## Four public syscalls

| Syscall | What the caller can do |
|---|---|
| `search` | Discover visible registered programs, including ones outside the current scope |
| `mount` | Request a local binding to a program or state |
| `unmount` | Remove a binding from the caller’s scope |
| `dispatch` | Route a handle to a core, which interprets the operation |

For example, Pencils can search for Git, mount it as `git`, request `status` through that mount, then unmount it. Search grants no access. The supervisor may reuse a running instance or privately invoke `exec` during mount. Unmounting removes the route while the registration remains discoverable. Other scopes can keep their bindings.

Registration, process control, authoritative handle creation, and type assignment are private. A registered program can exist without running. A running program can be outside a caller’s scope.

## Universal handle protocol

**The definition is always available to the receiving core. The value may need to be materialized.** For now, every delivery includes both the definition and the value inline. This example delivers a stroke gesture to Pencils.

```json
{
  "id": "ce4d3654-357d-4c86-8f52-001fbca3c8c1",
  "op": "stroke/create",
  "args": {
    "handle": "handles/42",
    "definition": {
      "producer": "input/pointer/release@1",
      "dependencies": ["pointer/gesture/17@1"],
      "output": "outputs/9"
    },
    "value": {"color": "#2159b3", "size": 4, "points": [[10,20],[10.1,20],[12.5,21],[15,24.25]]}
  }
}
```

`id` is the request UUID. Every response echoes it, including failures. `op` is the logical operation address. This delivery shows the operation after resolving the host’s `canvas` mount. The supervisor uses the pending request and bound sender to return a response to the caller. A new nested request has its own UUID. Sync and async choices stay with each operation.

The handle identifies the emission. Its definition describes the origin and output identity. The sibling `value` carries the contents. Neither the handle nor its definition serves as a return address. The [wire experiment](SKAI-IMPLEMENTATION.md#wire-experiment) shows a request and its reply.

If a program later splits a large value, its own protocol defines the delimiter and how to assemble the value. The supervisor processes complete messages without interpreting the application’s delimiter.

## Routing and execution

```text
Supervisor → Dispatch → Transport → Pencils
```

**Dispatch speed is a priority.** The supervisor routes to a core. The core interprets its own operation path. A mount such as `canvas` needs one route regardless of how many operations Pencils supports.

Compare two [dispatch algorithms](SKAI-IMPLEMENTATION.md#dispatch-algorithms) during implementation. One checks for a mounted prefix and returns unmatched emissions to their origin. The other targets the origin by default and looks up a mount only for an explicit dispatch. Both send replies to the recorded requester. In the mock, self-directed emissions are one-way. Both preserve supervisor logging, handle assignment, and permission checks.

Dispatch selects a logical transport. The runtime binds that transport to a live pipe, socket, or bridge. A reconnect can replace that binding. Process tracks where the Pencils instance runs and who owns it. Its runtime starts or attaches to the instance under supervisor authority. See the [mock topology](SKAI-IMPLEMENTATION.md#mock-topology).

## Programs can run other programs

**What is an effect to one core can become an emission to another.** The supervisor mediates each dispatch. A child can take many turns through its own loop before returning a result. This requires no single transaction spanning both programs.

For example, Pencils requests a function from an isolated AI program.

1. The Pencils core selects a frame of handles. Its runtime requests a mount if the AI program is outside scope.
2. The supervisor checks permissions and privately starts or connects the AI instance as needed. Pencils dispatches the generation request through the supervisor.
3. The AI core requests inference and tool calls through its runtime. Each incoming result is logged and given an identity before dispatch.
4. The supervisor delivers the resulting function handle to Pencils. Pencils decides how to incorporate it into its live state.

Running a program advances its state. Mounting that state makes it addressable. A human could inspect the AI program’s exposed state while it runs, or revisit a saved revision after it stops.

Recursion gives us computation. Mounting gives us access. Handles give us identity. Provenance gives us history.

## One creation model for humans, AI, and executables

A mount makes a state addressable. A frame narrows the context to the handles available for a particular action. For provenance, capture the frame as a snapshot with each handle’s revision fixed. The frame tells us what was available. It makes no claim about which inputs influenced a decision.

The proposal is to express provenance as a dependent type. In this sketch, `P` describes the kind of output, and `P frame` describes an output created in that specific frame.

```text
Frame  : Type
P      : Frame → Type
create : (frame : Frame) → P frame
```

The type belongs to the **revision**. A handle keeps its identity even when the next revision comes from a different frame. Persist the frame snapshot with the revision so the type still refers to the original context after other handles advance.

| Action | Handles in the frame | Output revision |
|---|---|---|
| A human draws a stroke in Pencils | Canvas, brush, pointer input, reference sketch | Updated canvas |
| An isolated AI node writes a function | Canvas, specification, source file | Function |
| A compiler builds the program | Source files, build configuration, libraries | Executable |

Each output can enter the next frame. Following the recorded input revisions lets us trace the executable back through the code to the human’s drawing. Where the operation itself has a handle, include its revision in the frame too. That lets us identify which compiler produced a build.

## The Revision core

Handle establishes identity. Revision records how a mutable object changes. The supervisor composes both reducers privately. Applications receive the resulting handles through the existing protocol.

```text
Canvas H12
  R1 → H103  [stroke A]
  R2 → H187  [stroke A, stroke B]  ← current
```

H103 and H187 identify immutable canvas contents. Revision owns the mapping from H12 and a revision number to those contents. It records the parent revision and the creation frame for each write. Selecting R1 again preserves R2. The journal tracks execution and recovery. Git history is independent of both.

## What happens on a write?

Each successful application content write commits a new revision to disk. Logging an arrival or selecting an existing revision leaves content history unchanged. The human and the AI use the same write path. Neither needs a separate save or commit step. A commit here belongs to Skai and is independent of Git.

**Committed** means a revision has been recorded. **Current** means the handle resolves to that revision when someone asks for the live version.

The proposed default is to advance `current` on each successful write. Keeping the pointer explicit lets us return to an earlier revision without erasing later work.

## Rewriting a function

An isolated AI node receives handles A, B, and C and writes function F. A second run receives A, C, and D and rewrites F. A drawing in Pencils links to F throughout.

| Action | Revisions on disk | F.current | What the drawing sees |
|---|---|---|---|
| Create F | 1 | 1 | Original function |
| Rewrite F | 1, 2 | 2 | Rewritten function |
| Select revision 1 again | 1, 2 | 1 | Original function |

The drawing keeps the same link. Selecting an existing revision changes the live pointer without rewriting the function. Skai should persist that selection so reopening the project restores the same live revision.

Using `A@1` to mean revision 1 of handle A, the two output types could look like this.

```text
frame₁ = { AI@1, A@1, B@1, C@1 }
frame₂ = { AI@1, A@1, C@2, D@1 }

F@1 : FunctionRevision frame₁
F@2 : FunctionRevision frame₂
```

B remains in the provenance of F@1. Only F@2 has D in its frame. Each frame also preserves the version of C available at the time.

Track dependencies separately. A handwritten note can guide the AI without being required to run the function. If the rewrite removes a dependency on B, that link belongs to revision 1 alone.

## Mounting independent states

Pencils can mount canvas, code, and execution states together. Each owns its own rules and storage. A canvas note can explain F, and a visualization can follow a running instance of F. Stopping execution should leave the note, function, and visualization configuration intact.

## Open questions

**Routing.** Which [dispatch algorithm](SKAI-IMPLEMENTATION.md#dispatch-algorithms) should we choose after benchmarking? With implicit routing, should an address that used to reach a mount become an operation on the sender after unmount?

**Persistence.** Which component records the evidence needed to recover an interrupted file write? See the [implementation questions](SKAI-IMPLEMENTATION.md#open-questions) for the conflict and options.

**Links.** Can we derive `creates` from the recorded frame and output, or do we need an explicit creation link? What should a `depends on` link capture beyond frame membership? A visualization following F is one case to test.

**Identity and equality.** How should programs compare complex outputs beyond the first JSON example? When does an operation revise an existing object rather than create another one?

**Write granularity.** The mock commits one canvas revision per completed stroke. Should longer strokes also have recoverable in-progress samples, and how should other states define a content write?
