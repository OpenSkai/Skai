# Skai implementation spec — one stroke through the supervisor and Pencils

The [state model](SKAI-STATE.md) defines the rules. This experiment tests whether Pencils can receive a handle, apply its own physics, persist one change through a mounted operation, and reopen the project without the supervisor streaming canvas state.

## Scope

Use one Go supervisor, one JavaScript Pencils instance, one mountable storage implementation, and one outstanding canvas write. Keep Think, Act, and Plan unchanged. The first mock tests the protocol across a real process boundary. Its placement and transport choices are provisional.

## Boot and composed reduction

Boot constructs the supervisor, installs the initial definitions and bindings, waits for the supervisor to take ownership, then exits. The supervisor remains alive. Register, Handle, Revision, Dispatch, and Process are private programs composing its runtime. Each core owns one state.

| Core | Responsibility |
|---|---|
| Supervisor | Coordinate private reductions, admission of emissions, and pending interactions |
| Register | Maintain searchable program definitions, versions, and supported operations |
| Handle | Maintain authoritative identities, types, immutable definitions, and output identities |
| Revision | Own revision history, parent links, creation frames, and the current pointer for each mutable handle |
| Dispatch | Route to core instances using scoped mounts and logical transports |
| Process | Track where each instance runs, who owns it, and whether it is starting, running, disconnected, or stopped |
| Pencils | Own the live canvas, walk active handles, and decide how objects interact |

The supervisor directly composes the deterministic steps of its private cores. Each step reads its own state and returns its next state and effects. The supervisor can use one step’s result as input to another within the same reduction. This requires no public call to Handle or Dispatch. A request for external work ends the pure computation. The result enters as a new emission when it arrives.

## Mock topology

```text
Supervisor → Dispatch → Transport → Pencils
```

Two different questions need answers at mount time.

| Question | Proposed answer for the mock |
|---|---|
| Where does Pencils run? | Process records a supervisor-owned JavaScript worker on the same machine. Its runtime starts the worker through private `exec`. |
| How does Dispatch reach it? | The caller’s scope maps the address to T7. The runtime connects T7 to the worker’s pipe. |

For Studio, Pencils already runs in a web view. Test attaching to that instance through [PencilCanvas.swift](studio/Sources/Studio/PencilCanvas.swift) instead of starting a second canvas. Process records Studio as the owner. For this mock, unmount detaches from a Studio-owned instance. Only a supervisor-owned worker can be stopped when the last binding closes. A transport failure alone does not establish process exit.

After mounting, the host scope contains this binding.

| Address | Transport |
|---|---|
| `canvas` | T7 |

After Pencils mounts storage, its own scope contains this binding.

| Address | Transport |
|---|---|
| `storage` | T8 |

T7 and T8 are logical references. The runtime owns live channels. On disconnect, keep the logical mount marked unavailable and invalidate the physical channel. Verify the peer on reconnect before binding a fresh channel. This keeps a failed connection distinct from an absent mount. Never restore a physical descriptor from a journal. The mock’s storage adapter exercises a mounted service without prescribing where filesystem, Git, or other services must run.

## Scope and public operations

1. The host uses `search` to discover Pencils and `mount` to request the name `canvas`. The supervisor checks grants and establishes the transport. Only publish routes after a successful handshake.
2. Pencils searches for storage and requests its own mount as `storage`. Grant access to one project file selected by the host. Discovery alone confers no access.
3. Every `dispatch` goes through the supervisor, including a request from Pencils to another operation in Pencils. Resolve addresses in the scope bound to the caller’s connection. Reject conflicting mount names. Apply the selected dispatch algorithm to unmatched paths.
4. An `unmount` removes the binding in the requesting scope. Other scopes retain their bindings. The definition remains searchable.

These are the only four public syscalls. The supervisor alone can invoke `exec`, register implementations, assign authoritative handles, and validate global types.

## Arrival is the first journal record

For every incoming emission, including requests, replies, and failures, follow this order.

1. **Log arrival first.** Once framing identifies a complete emission, append the received message, bound source, and arrival sequence to the supervisor’s journal. Sync before dispatch. On sync failure stop processing. The journal’s own acknowledgement is internal bookkeeping, so logging does not recursively log itself.
2. **Establish identity.** Check the UUID and bound sender for retries and replies. Handle validates the producer and dependency revisions, reuses the handle on a verified retry, and binds a new emission to its definition. Record this decision independently of the request ID and arrival sequence.
3. **Resolve and authorize.** The supervisor composes the private reductions needed for the syscall. For dispatch, check the route and grants, then sync a delivery intent containing the handle definition, logical route, and authorized work before sending an authorized operation. Record a denial if the operation cannot proceed.
4. **Process results as they arrive.** Record the outcome of an interaction before reporting success. A receipt alone authorizes no write and proves no delivery. Each reply starts again at step 1.

Even delivery back to the origin passes through the supervisor. Inside a reducer, matching strings, inspecting an active handle, or walking an array is ordinary computation. It generates no message, journal entry, or traversal effect.

## Dispatch algorithms

**Prioritize dispatch speed when testing both candidates.** Keep the same application reducers and two-column mount tables. The supervisor derives the origin from the bound connection and can retain its transport reference with the emission. Callers cannot override that identity.

Both candidates log the arrival first. Handle preserves the original binding on an identified retry and assigns a handle to each new emission before delivery. Resolve correlated replies and retries before routing new work. Replies go to the recorded caller. Handle `search`, `mount`, and `unmount` directly in the supervisor. Reserve `dispatch` for the explicit wrapper in B. Check authority and sync the delivery intent before any send. Only the route selection below varies.

### A. Match a mount, otherwise return to origin

```text
route(origin, message):
    mount = longestSegmentPrefix(origin.scope, message.op)
    if mount is absent:
        return origin.transport, message.op
    return mount.transport, remainingPath(message.op, mount)
```

A Pencils emission of `storage/persist` reaches T8 as `persist`. An unmatched `stroke/create` returns to Pencils unchanged. Match whole path segments so `storage` cannot match `storage2`. A new mount can shadow an existing operation. Test that case explicitly, including the change in receiver when the mount is removed.

### B. Default to origin, explicitly dispatch across mounts

```text
route(origin, message):
    if message.op != "dispatch":
        return origin.transport, message.op
    mount = requireMount(origin.scope, message.args.target)
    return mount.transport, message.args.op
```

Ordinary emissions reuse the origin without searching the mount table. An explicit request names the mount and inner operation. This example illustrates the wrapper only. The storage trace also requires the target canvas and proposed content.

```json
{"id":"ca5d4fe8-155c-477d-8f83-ef20034d2a73","op":"dispatch","args":{"target":"storage","op":"persist","args":{"base":0}}}
```

Pass the inner arguments through to the operation. Reject a missing explicit mount. Measure the cost of encoding and decoding the wrapper alongside the benefit of skipping lookups.

For both candidates, reject denied or disconnected routes without falling back to the origin. A receiving core rejects an unknown operation once. It must never automatically re-emit it. Exercise self-directed emissions as one-way deliveries in the mock.

### Performance checks

1. Run Go benchmarks against identical logical workloads for both candidates. Include self-directed emissions, mounted calls, correlated replies, and a mixed trace from Pencils. Vary mount count, path depth, and hit rate. Record the workload mix with each result.
2. Measure route selection alone with predecoded messages. Report nanoseconds per operation, allocations per operation, and bytes allocated. Keep benchmarks for origin delivery and mounted delivery separate.
3. Measure end-to-end delivery with the same payloads, journal sync policy, and transport. Report throughput and median and p99 latency. Time framing, journal sync, handle assignment, routing, and transport separately.
4. Run correctness checks first. Compare repeated results on the same machine. Favor lower p99 latency on the representative workload and check throughput and allocations for regressions. If results are indistinguishable, prefer the simpler caller contract. Record the measurements before choosing.

## Wire experiment

Use one handle format for every supervisor-to-program delivery, including responses. The example below is the message that Pencils receives after the supervisor processes a pointer release.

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

The application submits `id`, `op`, and operation-specific `args`. The supervisor derives the source from the bound connection and validates referenced dependencies. Handle constructs the authoritative definition. Validate references on submission. Require a definition on delivery and reject conflicting definitions for an immutable emission handle. A path conveys no authority by itself.

| Field | Meaning in the mock |
|---|---|
| `id` | Request UUID echoed by every response, including errors |
| `op` | On mounted delivery, the remaining path. On self-delivery, the original operation |
| `args.handle` | Supervisor-issued path identifying this emission |
| `args.definition.producer` | Stable path of the producing operation with its revision |
| `args.definition.dependencies` | Ordered list of exact input revisions, preserving duplicates |
| `args.definition.output` | Stable path for the output value within this project |
| `args.value` | Inline JSON value needed by the receiving core |

Use UTF-8 JSON lines over pipes for the mock, diagnostics on stderr, and one object per web view message for Studio. Negotiate protocol version and size limits at connection setup. Keep sync and async behavior in the individual operation contract. The supervisor understands this outer framing. If a value later needs a delimiter or chunking, the communicating programs define and interpret it inside their protocol. The first mock sends both definition and value inline.

### Request and reply correlation

`dispatch` remains a syscall. The delivery examples show the operation after routing. The two candidates differ in how callers request mounted delivery. The requesting runtime supplies a fresh UUID before submission. A deterministic core can refer to a pending interaction through its recorded inputs without generating randomness.

For the first mock, replies echo the operation as delivered to the receiver. Both routing algorithms deliver `stroke/create` to Pencils. This is a successful reply delivered to the original input adapter after the stroke is committed.

```json
{
  "id": "ce4d3654-357d-4c86-8f52-001fbca3c8c1",
  "op": "stroke/create",
  "args": {
    "handle": "handles/45",
    "definition": {
      "producer": "pencils/stroke/create@1",
      "dependencies": ["handles/42@1", "handles/44@1"],
      "output": "outputs/12"
    },
    "value": {"status": "committed", "revision": 1}
  }
}
```

1. When recording delivery intent, bind the UUID to the caller, expected responder, original request, and delivered operation. Preserve the binding for recovery. The UUID alone grants no authority.
2. After logging an arrival, consult the pending interaction as part of establishing identity. A matching response from the expected peer goes back to the stored caller. Never dispatch it to the original operation again.
3. Treat a repeat from the original caller as a potential retry. Reject conflicting uses of a known UUID. Suppress duplicate terminal replies from the responder. A caller retry may receive the saved outcome again without applying the change again. The mock assumes distinct caller and responder instances for request/reply interactions.
4. Pencils uses a fresh UUID for its nested storage request. The storage reply echoes that UUID. Pencils retains the outer UUID for its response to the input adapter.

### Two independent comparisons

For the mock, compare the producer revision and ordered dependency paths for the same origin. Compare output paths for the same value. Handle reuses an output path for structurally equal JSON values within the project. Ignore object key order and preserve array order. Compare numeric values as finite binary64 numbers to support fractional canvas coordinates. Use safe integers for revision numbers. Persist the mapping for recovery. Keep application-specific equality inside the receiving program.

| Producer and dependencies | Output | Example |
|---|---|---|
| Same | Same | Repeated computation yielding the same value |
| Same | Different | A model returns a different answer to the same inputs |
| Different | Same | Two gestures produce identical strokes |
| Different | Different | A new gesture draws a different stroke |

Give separate gestures distinct emission handles even when their geometry matches. Preserve the original handle for an identified retry. Neither comparison alone identifies a retry. Content revisions remain attached to the stable canvas handle.

## One stroke

Use the mark format from [Pencils pointer handling](studio/Pencils/pencil.js#L563) and [layer rendering](studio/Pencils/layers.js#L45). Capture `color` and `size` at pointer down. Preserve canvas coordinates after the existing pan and zoom transform, including the initial pair of points spaced 0.1 units apart that makes a tap visible. Keep sample order and fractional precision.

The mock treats pointer movement as preview input. Submit the completed mark once on pointer up. Discard a canceled preview. Pan, session resizing, and losing capture after release must never submit a stroke.

1. The host input adapter submits a pointer release to the mounted canvas. A uses `canvas/stroke/create`. B uses `dispatch` with target `canvas` and inner operation `stroke/create`. A drag preview stays in the renderer. The supervisor logs the emission, establishes its handle, and delivers the handle to Pencils.
2. Pencils reads the ordered points, color, and size from the inline value and retains the stroke handle. It needs no separate lookup for this gesture.
3. The canvas core requires a supported color, a finite positive size, and at least two ordered pairs of finite coordinates. Append the stroke to the proposed canvas in drawing order. Retain that proposal and its request UUID. Reject invalid strokes without writing content.
4. Pencils requests `persist` through the supervisor using the `storage` mount. The request identifies the canvas, expected base revision, and proposed content. The supervisor logs this arrival too. Storage prepares the file change and performs the authorized write under the write-ahead rules below.
5. The storage outcome returns through the supervisor as another emission. The supervisor delivers the result handle, definition, and value. Pencils matches the result to its pending change. On success it advances the live canvas and renders. On confirmed failure it preserves the prior committed revision. An uncertain outcome keeps the write pending and blocks new edits. Pencils returns a terminal result to the input adapter using the outer UUID only after success or failure is established.

**Why keep the proposal in Pencils?** Pencils already holds the proposed points and brush settings. The result only needs to establish which write succeeded or failed. Sending every object back after each write would give the supervisor a second copy of the live canvas to maintain. Pencils decides how a result changes its state.

## Revision behavior

Use one stable canvas handle starting with an empty R0. One completed, successfully persisted stroke adds one canvas revision. Neither pointer samples nor the individual request and reply handles create canvas revisions.

1. Before authorizing persistence, Revision checks the expected base against `current`. Handle identifies the immutable proposed canvas contents. Revision prepares the next entry with its parent, content handle, creation frame, and write ID. Include that proposal in the durable intent. Leave `current` unchanged.
2. On confirmed storage success, record the revision and pointer change in the durable outcome before publishing success to Pencils. The same write ID can finalize at most once. A confirmed failure leaves history unchanged. Keep an uncertain write pending until reconciled.
3. On restart reconstruct Revision’s index from durable decisions. Check the saved canvas against the selected content handle before resuming edits. Storage holds content and recovery evidence. Revision owns the authoritative selection.

## Durability and recovery

Keep a single-writer journal in the host’s application support directory outside the project. Keep diagnostics separate. Follow the locking and sync behavior of [file.go](system/kernel/journal/file.go) and the durable acknowledgement pattern in [shell.go](system/kernel/shell/shell.go). Use a separate versioned format so existing run journals stay readable.

### Write-ahead rules for the mock

Use three record kinds. An interaction can span multiple arrivals. Sync each record before proceeding. A journal failure stops the run. Recovery trusts only complete durable records.

1. **Arrival** records the exact input and its bound source before reduction.
2. **Intent** records the authorized delivery before sending it. For a storage request, include the write ID, logical target, expected base revision, and proposed content. This records what the supervisor authorized. Storage determines the actual prior file contents and replacement bytes.
3. **Outcome** records completion, failure, or denial before acknowledging it. A denial needs no delivery intent. A reply enters as a new arrival and can establish the outcome for an earlier request.

Keep delivery intent distinct from file mutation. Safe automatic file recovery requires a durable record of the write ID, prior contents or absence, and exact replacement bytes before any mutation. Until the [journal ownership question](#open-questions) is resolved, test these recovery cases with supplied evidence and stop on uncertainty in the live path.

Use one writer for `canvas.skai.json`. Include the write ID, proposed revision number, content handle, active handles, their definitions, and the values needed to reopen the canvas. Verify the base, write a temporary sibling, sync it, rename it into place, and sync the directory before reporting success. Keep prior revisions recoverable from storage history. A Skai content revision and a Git commit remain independent.

Correlate a retry by stable originating instance and request UUID. Verify the original operation and input match. Reject changed input under the same key. Record the new arrival. Check the whole history of the original request. Return a durable result if present, including denials. If delivery was authorized but the result is uncertain, report pending while reconciling. A reconnect must reestablish the original instance binding before using that history.

| Last reliable evidence | Recovery decision |
|---|---|
| Original request arrival without any intent or outcome | Delivery could not have started. Mark interrupted and allow an explicit retry after checking authority again. |
| Delivery intent without outcome or reliable mutation evidence | Treat execution as unknown. Do not automatically resend. |
| Durable file evidence and exact expected prior file or expected absence | After checking exclusive ownership and grants, resume the recorded replacement with its original write ID. |
| Durable file evidence and exact replacement already present | Confirm durability and record success without writing another revision. |
| Durable file evidence and unexpected file | Stop and report a conflict. |
| Durable outcome but lost reply | Return the recorded outcome on a matching retry. |
| Broken transport | Process verifies the instance before Dispatch resumes delivery. Keep the registration. |
| Incomplete journal tail, corrupt record, or incompatible version | Stop and report a recovery error. |

On reopen, Pencils requests `read` through its `storage` mount and rebuilds its own live state from the returned handle and saved content. The supervisor may recover its own metadata. It does not replay gestures into Pencils or push historical canvas snapshots. Test deterministic replay separately by feeding recorded inputs to isolated reducers with external effects disabled.

## Implementation order and acceptance checks

1. **Boot and mounting.** Verify the supervisor survives boot exit. Verify discovery and confirm only a live mount permits delivery to the mounted program. Test each candidate’s behavior before mount and after unmount. Reject public attempts to invoke private operations.
2. **Composed reducers.** Verify repeatable decisions from identical inputs. Trace receipt sync before handle assignment and delivery. A denied request still has a receipt. A failed sync prevents delivery. Test a same-program dispatch and a purely internal lookup separately.
3. **Transport.** Run the same Pencils reducer over a headless pipe and the Studio bridge. Change the physical connection without changing the logical address. Verify every delivery includes the definition and value. Test nested UUIDs, error replies, wrong senders, and duplicate replies across a reconnect. Disconnecting an attached Studio instance must leave it running.
4. **Canvas.** Exercise all four origin and output combinations. Draw a tap and a multi-point stroke under pan and zoom. Verify exact point order, fractional coordinates, color, size, and draw order after reopening. Cancel a stroke and verify no revision. Reject stale writes and unexpected replies.
5. **Revision.** From R0, submit identical strokes as separate gestures. Expect distinct stroke handles, equal output identities, and R1 then R2 on the same canvas. R1 retains one stroke and R2 retains both. Verify a retry leaves R2 current. In an isolated Revision reducer test, select R1 and resolve R2 again without creating R3.
6. **Recovery.** Interrupt before and after each journal sync, file rename, and acknowledgement. Reopen from storage, retry a lost reply without duplicating the write, and verify a recorded arrival never counts as a completed write. Run existing kernel, runtime, and Studio smoke tests.

## Open questions

**Resolve before implementing automatic file recovery.** The supervisor must log delivery before storage receives the request. Only storage can verify the old file and prepare exact replacement bytes. Who records that evidence before the file changes?

- **Storage-owned record (recommended).** Storage syncs its own write intent and reports the result using the supervisor’s write ID. Recovery consults both records.
- **Single supervisor journal.** Storage prepares the replacement, sends the evidence to the supervisor, and waits for durable acknowledgement before applying it. This adds a round trip.

**Routing and protocol decisions**

- Which algorithm wins the [performance checks](#performance-checks)? For A, should a removed mount allow fallback to the sender or reserve its former prefix?
- How does a submitting program convey exact dependency revisions to Handle without allowing it to assert an unauthorized producer or reference?
- How should recovery complete an outer gesture if storage committed but Pencils stopped before returning the outer response?
- How should a program distinguish a reply from a retry when it dispatches to itself?
- How should larger or private values travel when embedding all contents is impractical?
- How should Process coordinate in-flight work when the last binding disappears?
- Which additional operations can prove that a retry is safe?
