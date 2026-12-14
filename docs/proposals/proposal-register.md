# Proposals: every change the new design asks for

Date: 2026-09-30  
Status: **partly implemented** on branch `design-room-implimentation`
(2026-09-30). Collects what [24](24-the-room.md),
25, [26](26-agents-and-facets.md),
30 (section F, added 2026-10-01) and
[improvements](https://github.com/skyraOS/skyra/blob/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs/improvements.md) items 1, 2, 8 and 9 change, in the code
and in every other document under `next/`.

Each `next/` document has a `<name>-proposal.md` here saying what it needs:
code changes where the document owns them, and edits to the document where
the new design supersedes it. This page is the complete list, each change
once, with an id the per-document proposals refer to.

New implementation proposals:

- [57 — Act creation and returns](57-act-creation-and-returns-proposal.md):
  optional `create` alongside `input` in `perform_effect`; separate
  `act_return_delegate` and `act_return_root`, with creation allowed only
  on the root return boundary. Preserves observation passing and specifies
  destination checks, replay requirements, and latency measurements.
  Proposed (2026-11-05).
- [58 — The type and transition machine](58-type-and-transition-machine-proposal.md):
  split from 57. `sense` admits an instruction against the emitter's scope
  table; a base type is the binary and the shape (keys, recursively) of the
  request or response; one current refinement per base holds branches,
  CEL assumptions the model writes; `distinguish` selects, `trust` runs,
  `null` calls the model through `startle`, and a conflict is reconciled
  with the older branch keeping the overlap. Every transition counts
  against a transition bound, and every ask within one against a
  refinement bound. Tools are observations; an instruction's first
  position runs a tool, returns, or delegates to a child frame holding
  strictly fewer tool types, so frames nest no deeper than the root's
  tools. Stateless steps over one root on disk.
  Proposed (2026-11-06).
- [59 — Deciding by tally](59-tally-proposal.md): replaces 58's *older
  keeps the overlap*. Each committed chain is one voter, selecting at most
  one branch; the core counts the votes by canonical instruction, finest
  grouping first (exact, then stdout, then exit or tool, never across
  form), and an instruction wins when its lead clears a margin set by one
  inhibition constant. No winner startles. Commit stops narrowing, so no
  dissenting vote is deleted; `distinguish` is the tally at inhibition 0.
  Proposed (2026-11-07); built (2026-11-09).
- [60 — Effect classes](60-effect-classes-proposal.md): answers 59's
  open questions 2 and 3. Every contract carries an effect class set at
  registration (`none`, `read`, `write`, `external`, `irreversible`;
  unknown is `irreversible`). The class of the instruction about to run
  caps `ι`, raises the floor, and sets a quorum of independent voters,
  counted by `(model, focus)` source, so resampling cannot make a habit
  and a lone first commit cannot run a destructive tool. Voters whose
  lineage the tool's integrity allowlist (53) refuses abstain.
  Proposed (2026-11-07); stale (2026-11-09): written against 58's
  contracts, which 61 replaces.
- [61 — Definition and instantiation](61-static-and-dynamic-proposal.md):
  replaces 58's data model with six pairs, a definition and its
  instantiation each: interface and observation, implementation and
  decision, reference and location, scope and frame, program and
  process, call graph and tree. A definition never holds a value, and
  locations point from instantiation to definition only. Memory is a
  key-value store of what has been seen: a frame's scope and arrivals, in
  order, as a trie path; live state (eliminations, introductions) never
  enters the key. Every decision invokes or returns; boot, exposed to
  the root, is Act. Kinds are relative: delegate and act by k, a leaf by
  position. Draft (2026-11-09).
- [62 — Amendment to 61: citation, and equivalence that is learned](62-citation-and-learned-equivalence-proposal.md):
  answers 61's open question 6. Every introduction cites the eliminations
  it was derived from; a cited span is code and the citation is compiled
  into the guard, so a goal never seen startles. Spans are runs of words,
  matched by text. An introduction becomes a memory entry, keyed by what
  it cites and what it is introduced for. `classes` leaves the program:
  alternatives at one position are held interchangeable on what memory
  holds, gated by a new constant, `span`, and refuted by trial as before.
  Draft (2026-11-10).
- [63 — Amendment to 61 and 62: evidence counts where it was cast](63-evidence-and-replay-proposal.md):
  settles 62's open questions 4, 7 and 8. Quorum counts the votes cast on
  the values, not the implementations at the key; a chain is committed
  only if it selects what it was written for. A template pins the
  literal it was authored with, and the shared entry only proposes.
  Every operator cites, and an act on a tool not `readOnly` reads its
  goal closed: every word cited or passed. A refutation is an event in
  the log. `span` counts an antichain of keys agreeing link for link, off
  unless set. The copy check searches. Draft (2026-11-10); sections 2, 4
  and 6 superseded by 64.
- [64 — Two primitives: dependence assumed, removed by trial](64-dependence-and-trial-proposal.md):
  replaces the guard. The model writes only eliminations and
  introductions, never a condition; a predicate is an elimination the
  system computes. Every unit starts depending on everything its frame
  has seen, and each dependency is equal, among or free: it moves only
  when the same unit is derived again where it read something else, and
  is free at `span` distinct values. A trial ask varies what the model is
  shown and is never run. What a unit's operator brings back is expected
  the same way: for a delegation, an output contract the parent holds
  and the child never sees, only falsified. Expectation met or surprised,
  against a return held or refuted, is the system's signal; credit
  follows what a return used. `k` has a base of 1 and is widened only by
  sightings. Every reuse rule of 61 to 63 is one removed dependency. Thresholds are set per effect: for an act on a tool not
  `readOnly`, only a passed part goes free. Draft (2026-11-10).
- [65 — Amendment to 64: every introduction is from an elimination](65-eliminate-before-introduce-proposal.md):
  fixes the terms as natural deduction's: introduction, elimination,
  *E eliminates V*, *I is introduced from E* (its premise), composition;
  the methods are `introduce` and `eliminate`, an address is not an
  elimination, and "cut" is retired. Every clause goes, CEL with it. A
  step is a substitution: each elimination reads a part of what the
  frame received and owns the one introduction put in its place. The
  syntax is one value received, n eliminations, two introductions or
  more composed into one; within a frame `from` is a bijection, so a
  trial can isolate. The data is recorded as presented, many to many,
  and the frame is its projection: the child's one value is the parent's
  hypothesis, tested at the child and corroborated by its return. A step
  votes where its literal and held substitutions read the same text
  again, passed parts free and every word not read equal. Memory is one
  store through the S of root, frame and leaf: only frames must
  eliminate. A key's prefix is where (the OS), who (one binary, the
  model's for a frame, provisioned by the administrator) and role; what
  is the request or argv, literally, at root and leaf, and the types
  received at a frame. Sharing between binaries is policy, never data.
  A value is a binding (frame, level); a variable (identity, level) is
  the column of its sightings. A decision passes three policies, each
  set at boot and changed by a log event: identity stable, history
  stable, the steps agree.
  The model reads *cut* and *assert*, mapped once to eliminate and
  introduce, under seven checked rules; live runs on ls, cat, wc and
  date show the goal rules end tautological premises.
  Draft (2026-11-10).
- [66 — Amendment to 64: expectation is the system's](66-expectation-is-the-systems-proposal.md):
  the model does not write `expect`, and there is no second ask. The
  system predicts each hop of the S from the log: which eliminations
  follow an introduction, which introduction follows an elimination
  (65's reverse index), what a call returns. A prediction is fixed and
  logged before its act, never shown to what it predicts, and never
  selects a step. The signal is the reward prediction error: a return
  missed and held is better than expected and moves the prediction
  toward it; credit runs down from the person's verdict. 65's identity
  stability is how well predictions are met. A return is one unit; a
  part's importance is learned from history: reach toward the root, then
  spread within the program, then condensation by containment, never
  length. Draft (2026-11-10).
- [67 — Amendment to 65: substitute first, assert after giving up](67-substitute-then-assert-proposal.md):
  there are no holes. A frame first may only substitute, `$n := ADDRESS`,
  one line, every var one part of a var it sees, joins only in what it
  sends; it ends `done` or `give-up`. Tools carry their full descriptions,
  so flags are substituted. Give-up
  is an outcome of the system's return contract, a transition of the
  program; the model is never told it opens creation. A new phase 2 frame,
  holding phase 1's lines without the give-up, adds `assert`: a value no
  var holds, with no reason cited, everything the frame holds being its
  reason. `failed` exists only past the give-up boundary and needs
  evidence. Abstraction is learned after creations, not declared before.
  Draft (2026-11-15).
- [33 — Conversation workflows through interpreter procedures](33-procedure-adapter-extraction-proposal.md):
  list, load, create, send, close, delete and refresh enter through the
  interpreter; Codex exports the underlying operations. Includes the code
  migration, workflow-control additions and state/custody boundaries.
  A conversation is its enclosing invocation; Boundary strand reads rebuild
  its state from retained root-invocation/accepted-leaf-set checkpoints,
  without a separate conversation database.
  The user adapter retains that checkpoint and calls the Boundary syscall;
  interpreter procedures compose future work, not state reconstruction.
  Caching is deferred.
  Proposed (2026-10-03).
- [34 — Actor constellations](https://github.com/skyraOS/skyra/blob/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs/next/proposal/34-actor-constellations-proposal.md): actors
  drawn as constellations of their input contracts; application actions
  select interpreter procedures and reconstructed state matches the app's
  full snapshot input. Aligned with 33. Proposed (2026-10-03).
- [38 — Think](38-think-procedure-proposal.md): the first continuation
  procedure. A `think` star the user selects; a narrowing attaches read-only
  tools to that invocation only; a fresh Codex thread whose whole prompt is
  the header. Proposed (2026-10-06).
- [47 — One sandbox path for Codex and Claude](47-one-provider-sandbox-proposal.md):
  one deny-default profile, render and prepare for every model provider; the
  Boundary reaches both through the same lines, and what differs is a pinned
  descriptor. Includes the hand-run Claude experiment. Proposed (2026-10-23).
- [49 — Long-lived processes behind adapters](49-services-behind-adapters-proposal.md):
  every exec is stateless; an actor declares what it needs to run when it is
  registered, and that is its profile; a long-lived process is a service
  behind an adapter, and work that takes several steps is a procedure that
  keeps the state. Residents leave core and runtime. Proposed (2026-10-27).
- [50 — Write policies](50-write-policies-proposal.md): the kernel is not
  in the loop while a procedure runs; a procedure writes to a region the
  kernel assigns, and the kernel checks and applies it at commit points; the
  procedure picks sync, batched or at-seal to trade speed against
  durability. Proposed (2026-10-27).
- [51 — Conventions the kernel still knows](51-kernel-conventions-proposal.md):
  the kernel serves capabilities, never roles. Procedure bundles, the agent
  fields and the agent-context syscall are Skyra conventions living in core
  and runtime; candidates to move out. To look at (2026-10-28).
- [52 — The kernel provisions; skyra-spawn controls; the apprentice means](52-kernel-provisions-apprentice-spawns-proposal.md):
  Linux first. The kernel starts `skyra-spawn` and leaves. `skyra-spawn` is
  system-level control: channels, forks, Landlock, exec, waiting and break
  reports. The apprentice holds one socket to it and works only with the
  meaning of messages. The protocol is versioned contracts on `skyra-spawn`
  (`plan/1`, `result/1`), naming binaries by hash. Draft (2026-10-29).
- [53 — Capabilities, information flow, and need-to-know](53-capabilities-and-information-flow-proposal.md):
  one state with views per position. Capabilities say what a position may
  do; information flow says where a value may go (confidentiality, an
  allowlist on the source) and what may enter a node (integrity, an
  allowlist on the sink), over the leaves of the observation's lineage.
  Opt-in, fail closed, no release privileges. Need-to-know (focus) is the
  apprentice's and decides a model step's lineage. Draft (2026-11-03).
- [54 — One tool per model](54-one-tool-per-model-experiment-proposal.md):
  a model may act only when its focus holds at most one tool; otherwise
  it delegates subsets of its tools with named observations, or returns.
  Zero-tool leaves write content, one-tool leaves act, interior nodes are
  pure control. An experiment
  in two settings (interior nodes see contents, or only presentations), with
  measures read from the records. Experiment (2026-11-03).
- [55 — One tool trees: the invariant](55-one-tool-trees-invariant-proposal.md):
  54's functional core in Lean. A contract is a binary and its input shape;
  an observation is typed by its contract and its own output shape. `observe`
  is the one way to an observation: an effect has no members, a computation
  has members, and only a delegate makes one. Two kinds of node: given the
  apprentice, a child's contract and what its delegate passed, the
  apprentice's contracts not counted, decide: refused (its own binary is in
  its reach, or nothing was passed), an act node (one contract), or a
  delegate (two or more); the root's kind is given. An act node acts
  through `perform_effect(<contract>, <observation>)`, a generic that takes
  on the contract passed to it; nothing comes from nowhere, so what it
  dispatches is an observation in scope, passed or made through
  `create_input`. The kind decides which of the apprentice's
  contracts are loaded, and how a delegate describes the child: an act
  child by `create_act`, a delegate child by `create_delegation`. An agent passes only what
  is in its scope, on invoke or return. Two edges mint the two base types:
  `create_invoke` an input base type, a hash of the contract and the return
  base types passed; `create_return` a return base type, a hash of the input
  base type it answers and the shape back. A refinement type is a return
  base type and its one guard. Novelty is apart from validity, one per edge:
  `do` down, `see` up. Draft (2026-11-03).
- [56 — The tree machine](56-tree-machine-proposal.md): 55's decisions
  driven through a tree, in 52's shape: the kernel provisions the apprentice
  and gets out of the way, and the apprentice runs the loop. A pure
  `Step(Tree, Event) → (Tree, []Effect)` holds the whole tree, in the
  kernel's cycle, `Read* Commit? Execute*`: the core hashes and verifies
  everything it reads, guards are write-once records and the store their
  fold, and an agent's turn or an act node's `perform_effect` is a node of an
  `instruction/1`; one call per turn, carrying an array of instructions. An interim
  shell on today's kernel answers the same effects until 52 exists, with
  replay on every resume. Draft (2026-11-03).

  **For trees with one target, the machine is proved** (2026-11-04): steps
  1 to 5 are built, and on real Claude (`skyra tree`) act and delegate
  trees return what came back, every node's Claude session loads exactly
  its node's instructions, checked live after every tree, and the kernel's
  replay of every run is byte-identical. With 56's items 18 to 20 settled
  (a bound on a node's turns, the kind rule in the delegate prompt, a
  child's fault shown to its parent as state), trees with more than one
  target run too: a delegate root holding `find` and `read` delegated
  each, alone, to an act child and composed their returns. Remember is not
  in the experiment yet: every return keeps its default guard (open items
  14 and 15).

## The design in one paragraph

Authority is derived from state plus proposal at every step. A Boundary is an
agent's execution context: authority only, identified by its authority, the
invoke that created it and its input contract, committed durably and handed
over as a hash the child looks up. Every call shares its caller's Boundary
unless the caller narrows (through the room's `system.narrow` facet) or calls
another agent (whose Boundary it runs under). The room is the root Boundary,
whose Boundary is the registry table. Returns address the slot; unaddressed
output is a leaf fault; faults carry their observation and climb to whoever
can grant. A surface is identity plus contracts. Facets group an agent's
contracts; reach holds facets.

## The complete list

### A. States: returns address the slot (improvements 1, 2)

| Id | Change | Where | Status |
|---|---|---|---|
| A1 | `interpret` derives return from the slot: `to` equal to the emitter's frame id is a return; a name in reach is an invoke; anything else is a boundary fault | `core/machine/machine.go:285–322` | **Built**. `d49ce18` |
| A2 | Unaddressed output is a `leaf` fault carrying the output, not a string return | `machine.go:292`, `core/record/record.go` (new kind `Leaf`) | **Built**. `d49ce18` |
| A3 | Drop the `"reply"` reservation | `runtime/registry/registry.go:56` | **Built**. `d49ce18` |
| A4 | Tell every target its slot: `SKYRA_FRAME=<frame id>` in the environment (continuations already see `frame` on stdin) | `machine.go:569` (`runOf`) | **Built**. `d49ce18` |
| A5 | Every emitter of `"reply"` addresses its slot instead | `targets/read/main.go:65`, `codex/io/main.go:50`, `codex/resident/main.go:391`, `codex/adapter/main.go:234` (legacy), `runtime/instance/instance.go:380`, `hosts/web/main.go:314` (uses the parked instance's frame), `hosts/web/calls.go:220` | **Built**. `d49ce18`. Also `echo`, `agent`, `user`, which returned unaddressed text |
| A6 | Faults carry their observation: the bytes that did not fit, the address outside the Boundary, what a program printed; the continuation's `StepView` exposes it | `record.FaultInfo`, `machine.go:627` (`StepView`), `machine.go:635` | **Built**. `d49ce18`. The observation is the fault record's `payload`, shown as the step's `value` |
| A7 | Codex's native attempt is returned as an observation (a typed `refusal` in the resident's output contract), not `native.<type>` addressed to trigger a fault | `codex/resident/main.go:367`, `codex/resident/contract.json`, `codex/adapter/main.go:292`, `hosts/web/calls.go`, `hosts/web/calls_test.go` | **Built**. `d49ce18`. The field is `refused` |
| A8 | The fake Codex's `"tool": "reply"` bypass probe becomes a probe of naming `reply` (now a boundary fault) and of guessing a slot | `codex/fake/main.go:133` | **Built**. `d49ce18`. The probe still names `reply`: now an unoffered tool, interrupted and returned as `refused` |
| A9 | Tests: `TestInterpret`, replay, `read_test`, `resume_test`, `lineage_test` | `*_test.go` | **Built**. `d49ce18`, plus a resident test for the refusal |

### B. The Boundary: durable, derived, shared (24)

| Id | Change | Where | Status |
|---|---|---|---|
| B1 | The `Boundary` struct holds authority only (reach, grants). `Stamp`, `Frame` and `Resume` move out | `core/boundary/boundary.go:126` | **In part**. `a275748`. Authority is on the Boundary; `Stamp`, `Frame` and `Resume` are still in the struct |
| B2 | Boundary id = hash(authority, the invoke that created it, its input contract) | `boundary`, `record` | **In part**. `dad1bf0`. The id is the hash of the Boundary's encoding; the (authority, invoke, contract) form waits for E |
| B3 | A Boundary is committed durably at creation, and that commit is the release | `runtime/tree` (`boundaries/`), `machine.handoff` (`:413`) | **Built**. `dad1bf0`. `.skyra/boundaries/` |
| B4 | The child is handed the Boundary's hash; its first act is a lookup, and it re-derives what it found | `machine.accept` (`:330`), `instance` `SendBoundary` (`instance.go:177`), `handshake` | **Built**. `dad1bf0`. `accept` refuses a Boundary its commit does not derive |
| B5 | The stack lives with the Boundary in durable state; steps read it and write write-once entries. The `Resume` copy goes | `machine.gather`/`claim` (`:509`, `:532`), `instance.gather` (`instance.go:242`), `Depth()` | Not built. The Boundary is committed with its stack, but the `Resume` copy still travels and `gather`/`claim` still read it |
| B6 | Every call shares its caller's Boundary; a Boundary is created only by a narrowing, a registration, or a call into another agent | `machine.Narrow` (`:456`) | **Built**. `a275748`. Narrowing and references in `8ba6f4c`; registration and calls into another agent are not built |
| B7 | The Seatbelt profile is rendered per Boundary, plus the exclusions: the floor, and `process-exec` of the running program only. Exec can never be registered | `boundary.Render` (`:157`), `resident.go:21` | **Built**. `a275748`. Exec is no longer expressible as a grant; OS test for exec denial |
| B8 | The room: the derivation's root. Genesis is its creation, authored by the operator and carrying a nonce | `runtime/boot/boot.go:47` | **Built**. `dad1bf0`. Author `operator`, a 16-byte nonce |
| B9 | Crash recovery by reading state: a record no derivation accepted is an orphan; an accepted step with no successor runs again; effects are at least once | `boot`, `webhost` (retires the `533d98d` rule) | Not built. The webhost's sibling rule stays until item 8 defines an accepted record |
| B10 | Resume re-derives the instance from the tree; the host holds a hash, not authority (closes 20's finding 1) | `skyra/main.go:107`, `runtime/park` | **Built**. `dad1bf0`. Refuses work that is not parked, a wrong frame count, and a second resume. Closes 20's finding 1 |
| B11 | Replay checks that every mark is backed by a record (improvements 8, direction 1); after that, frame fds can become hashes | `runtime/replay` | Not built. Improvements item 8, direction 1 |

### C. The surface: identity plus contracts (25)

| Id | Change | Where | Status |
|---|---|---|---|
| C1 | Delete `Surface.Reach`, `Authority` and `Delegate`; they are the Boundary's | `boundary.go:85`, `registry.go:73,116,148,151`, `machine.Narrow`, the `"reach"` line in four `contract.json` files | **Built**. `a275748`. Contracts say `"continuation": true`; every registry grant joins the room's one authority |
| C2 | Delete `Leaf()`; the stdin format (continuation or bare payload) becomes an explicit property of the surface. **Superseded by [27](27-a-boundary-is-a-process.md):** one envelope for every worker, so the `continuation` flag goes | `boundary.go:111`, `machine.go:359` | **Built**. `a275748`. `Surface.Continuation`, declared in the contract |
| C3 | Delete `Surface.Args`. **Corrected:** not unused; the launcher passes the real app-server's `--disable` flags through it, so it moves with C4 | `boundary.go`, `registry.go:70,79,148`, `instance.go:361`, `appserver.go:178` | Deferred. Moves with C4 |
| C4 | Later: move the resident and network fields off the surface; network grants to the Boundary, keep-alive to control flow (a loop operator) | `boundary.go:92–100`, `instance.startResident`, `runtime/custody` | Not built. Needs the loop operator |

### D. Agents and facets (26)

| Id | Change | Where | Status |
|---|---|---|---|
| D1 | The room's public facets `system.narrow` and `system.register`, implemented by the runtime and unregisterable; an admin facet in the human's reach | `machine`, `registry` | **In part**. `8ba6f4c`. `system.narrow` built. `system.register` needs a tool's bytes in the tree (improvements item 6); the admin facet needs faults that climb to the human |
| D2 | Narrowing is two steps: `system.narrow` returns a reference, then the caller invokes it | `machine.interpret`, `Narrow` | **Built**. `8ba6f4c`. Demo scenario: the agent narrows echo, then calls it |
| D3 | Reach becomes a c-list: references carried by a return are recorded by the room and added to the receiver's reach | `machine`, `record` | **In part**. `8ba6f4c`. Only for `system.narrow`: the reference is a name, `system.ref.<n>` (F1; it was the invoke's stamp), recorded in the waiting caller's `Boundary.Refs`. Returns do not yet carry references in general |
| D4 | Registration presents facets; the registrant gets them back as references | `registry` | Not built. Needs the facet declaration format |
| D5 | A call to another agent's facet runs under that agent's Boundary | `machine.Narrow` | Not built. Needs agents with Boundaries of their own (registration) |
| D6 | Codex as the first agent with facets (creator: start/exchange/inspect/stop; public: the turn), replacing `ResourceOwnerDepth` | `codex/resident`, `registry-codex.json` | Not built. Needs D4 and C4 |

### E. Identity (improvements 9)

| Id | Change | Where | Status |
|---|---|---|---|
| E1 | One written canonical encoding for records and declarations | `core/record`, `core/contract` | Not built. The encoding's open questions come first: a written canonical encoding, migrate or version |
| E2 | Domain-separated hashes: type, content, record, frame, Boundary | `record.Stamp` | Not built. The encoding's open questions come first: a written canonical encoding, migrate or version |
| E3 | Two hashes per step: content id and stamp | `record`, `replay` | Not built. The encoding's open questions come first: a written canonical encoding, migrate or version |
| E4 | Ids as the path of handoffs, segmented by frame; the storage layout follows | `runtime/tree` | Not built. The encoding's open questions come first: a written canonical encoding, migrate or version |
| E5 | Types and principals as records; the runtime derives a record's type | `registry`, `record` | Not built. The encoding's open questions come first: a written canonical encoding, migrate or version |
| E6 | The recipient on return and fault records (improvements decision 5, 2b) | `record`, `machine.faulted` | Not built. The encoding's open questions come first: a written canonical encoding, migrate or version |
| E7 | A version for the rules, or a one-time migration of existing `.skyra` trees | `replay` | Not built. The encoding's open questions come first: a written canonical encoding, migrate or version |

### F. Types by origin, and routes (30)

The implementation plan, with the decisions to confirm first, is
30-types-by-origin-routes-proposal.

| Id | Change | Where | Status |
|---|---|---|---|
| F1 | Audit where hashes reach a model or an external actor. The invariant: hashes go to workers, never to models | `machine.runOf`, `Continuation`, `StepView`, `targets/agent`, `codex/adapter`, `codex/resident`, `hosts/web` | Built (`12cf4f6`). One leak fixed: references are `system.ref.<n>`. Two exceptions accepted, recorded in 30 |
| F2 | `Shape`, `Content`, `Diff` and `Present` over decoded JSON: two hashes per node, a pinned injective encoding | `core/contract/shape.go` | Built (`4f7db10`) |
| F3 | The type of a return, `H(actor identity, contract, shape)`, derived on demand, never stored in a record | `core/contract`, `core/machine` | Built (`f496bbd`) |
| F4 | The Starlark route runner, its own module, under an empty Boundary; no `while`, no recursion, a step cap; the `skyra` package | `targets/route` (new module), `core/machine/room.go` | Built (`3b1932a`). `if` only (decision 7); the runner imports `core/contract` |
| F5 | Routes declared at registration, per binding, for deterministic parents | `runtime/registry`, `boundary.Surface.Routes` | Built (`82515e1`) |
| F6 | Routing at discharge: interrupt, send or fault, at gather; a send is an invoke under the parent's Boundary | `core/machine` (`gather`, a `RunRoute` effect) | Built (`5256b2c`). "Wake" is named interrupt (kinds `novelty`, `route`, `depth`); no `RunRoute` effect: `LookupRoute`, then `Run` |
| F7 | The novelty interrupt (`novel` and a presentation in `StepView`) and the room's `system.route` facet | `core/machine`, `room.go`, `targets/agent` | Built (`5b1d0f3`) |
| F8 | The log as the test suite: a rewritten route runs against its recorded cases; flips are declared | `core/machine`, `runtime/tree` | Built (`5b1d0f3`), inside `system.route` |
| F9 | The declared `"output"` contract becomes optional, then goes | `contract.json` files, `registry`, `interpret`, `boundary.Surface` | Built (`00db79a`, `2d974a0`, `8cce174`): `Surface.Output` is gone |
| F10 | **A route never runs with more authority than it was written with.** Store the author's authority in `RouteEntry` at `system.route`; at lookup, run a route only if the current Boundary's authority and reach are within the author's, else the return is novel. Today routes are keyed by `boundary.Identity(surface)`, so a route written under a narrowed Boundary, or under a prompt injection, fires silently in every later frame of that surface, including broader Boundaries | `core/machine/write.go` (`RouteEntry`, `recorded`), `route.go` (`lookedUp`), `runtime/instance` (`lookupRoute`), `runtime/tree` | Not built. Review finding, 2026-10-01 |
| F11 | Replay re-runs each route: the runner over the stored input, and the decision compared. Also check the run's `previous` and `targets` against the frame. Today replay re-derives the decision from the runner's stored output only, and 30 says replay runs it again | `runtime/replay` (`routed`) | Not built. Review finding, 2026-10-01 |
| F12 | `system.route`'s `accept` names flipped cases by their runner input's hash, not by index: indexes come from a directory listing and shift when another frame records a run between the refusal and the retry | `core/machine/write.go` (`FlipView`, `recorded`), `routeIn` | Not built. Review finding, 2026-10-01 |
| F13 | Replay checks `route-table/` against the `system.route` records that wrote it, so a route lookup (novel or a hit) is verifiable. With E | `runtime/replay`, `runtime/tree` | Not built. Review finding, 2026-10-01 |
| F14 | Say which invariant holds: frame ids reach the Codex app-server (an external actor) in JSON-RPC ids, an accepted exception. Either the rule is "never to a model", and 30 says so, or the exception is fixed with 29's actor state | `docs/next/30-types-by-origin-routes.md`, `codex/adapter`, `codex/resident` | Not built. Review finding, 2026-10-01 |

### G. Every return is routed (30)

**Superseded by H** (2026-10-03): routes dissolve into procedures, and the
route machinery leaves the kernel. Nothing in G is built.

The rule, agreed 2026-10-02 (30, "Every return is routed"):
when the runtime derives a return, it computes the return's type and runs the
receiver's route for that type; the route's decision is the next transition;
with no route, the default route interrupts, of kind novelty. **F10 comes
first:** without it, the rule routes every return through F10's hole.

| Id | Change | Where | Status |
|---|---|---|---|
| G1 | One lookup: the receiver's route for the type, else the default route (interrupt, kind `novelty`). Declared routes (F5) are recorded into the same table at registration, so "recorded before declared" goes | `route.go` (`lookedUp`), `runtime/instance` (`lookupRoute`), `runtime/registry` (`LoadWithRoutes`), `runtime/tree` | Not built. After F10 |
| G2 | Delete `routable`'s exceptions: a facet's return and a return at the operator are routed, and reach the default. The operator's default hands the return to the human, as today. `MaxChain` stays the one gate outside routes | `route.go` (`routable`), `core/machine` (`gather`) | Not built |
| G3 | A fault is routed: `TypeOf` types a fault discharge from what the route is given (kind, cause, observation), and a route branches on its kind. Faults that climb to the human become a route that sends upward | `route.go` (`TypeOf`, `Decided`), `targets/route` (the return a fault presents), `replay` | Not built. Open: whether the fault's kind is part of its type |
| G4 | Fan-out: each child's return is routed on its own; the round ends when every route has decided, and the parent is woken once if any interrupted, with every interrupt | `core/machine` (`gather`, `resolve`) | Not built. Waits for fan-out rounds (one output per step today) |

### H. Procedures (32)

Agreed 2026-10-03 ([32](procedures.md)); the plan is
32-procedures-proposal. Supersedes G and F10.
The kernel keeps instructions and authority, and never sees a procedure;
routes and types leave it. The interpreter is an actor holding procedures in
its own state; `remember` builds one from a strand and names it with the
Boundary's `extend-reach`, which needs no approval: an actor can only extend itself. One representation per contract; versioning is later.

| Id | Change | Where | Status |
|---|---|---|---|
| H0 | The documents: 30 and its proposal marked superseded where 32 replaces them; G superseded; `summary.md` P9, P10; the root README's fan-out claim | `docs/`, `README.md` | **Built** (`02bd1b9`) |
| H1 | Remove the route and type machinery from the kernel, the route runner, and their scenarios | `core/machine` (`route.go`, `write.go`, phases), `core/contract/shape.go`, `registry`, `tree`, `replay`, `boot`, `targets/route`, `run.sh` | **Built** (`e95930d`). `shape.go` waits in history for H5 |
| H2 | Fan-out: one emission, N successors, each taking one instruction; the emitter supervises all N, opening every slot before releasing any | `core/machine` (`handoff`), `runtime/instance` | **Built** (`1ce5fe7`). A fan-out may not return, carry a resident connection, or hold `narrow` (which changes the waiter): those go alone. In a fan-out a fault holds a slot of its own; replay tells by the release its parent committed |
| H3 | The Boundary as the actor `system`; contracts by (target, schema), selected by fit; `extend-reach(schema)`: an actor extends only itself | `core/machine` (`room.go`, `interpret`, `Narrow`), `core/boundary`, `replay` | **Built** (`20b6355`). A Boundary frame knows its `Name` and `Origin`; an extension reaches every frame of its Boundary in the stack. A branch of a fan-out may not extend (`Forked`). Every Boundary keeps `system` through a narrowing. Schemas gain `title` and the type `any`. The Codex adapter's one tool per contract waits for H8 |
| H4 | `strand`: the hashes from an observation back to the invoke, through the contract the requester names | `core/machine` (`room.go`), `runtime/instance` | **Built** (`dd7e68b`). The cause is found by climbing frames (never a sibling's invoke); the walk lives in `runtime/replay` (`ReadStrand`), reached through the `ReadStrand` effect. A refusal is a supervisor fault of kind boundary, its kind derived again from its observation |
| H5 | An actor sees only its own state; the interpreter: procedures and positions in `.skyra/interpreter/`; base types | `controller/interp` (new module), `boundary.Render`, `boot` | **Built** (`9850dcd`). A registry entry with `"state": true` owns `.skyra/<name>/`; a contract file may declare more `contracts`. Bindings are `{"$": [root, path...]}`; nodes live in `nodes/<id>`, procedures in `procedures/<contract key>`, positions in `frames/<frame>`. A faulted call returns a refusal until H7 |
| H6 | `remember`: a strand compiled to procedures, named by `extend-reach` | `controller/interp`, the registry | **Built** (`61f7368`). A step carries its discharge's stamp (`observation`) so a worker can name it. Each round runs after the one before. A return is control when every leaf is bound; a frame that authored its return stays a call. Identical instructions in one emission would be one record: the kernel refuses them, and the interpreter makes repeats distinct bytes |
| H7 | Running a remembered procedure: dispatch, base types as the default refinement, falling back to the model at the refused edge | `controller/interp` | **Built** (`2488a27`). An edge's base type is the name called and the value's shape. A faulted call is an edge that refused. At an edge, the fallback resumes through a contract titled `resume` when the original actor holds one (the scripted agent does); otherwise, and at entry, it is given the command. The original's answer is the procedure's |
| H8 | The demo (P9): scripted and with Codex; the research metric | `run.sh`, `targets/agent`, `codex/adapter` | **Built** (`d1a7044`), the scripted demo and the fake Codex in `run.sh`; `skyra metric`. The resident adapter offers remember and procedures, and the launcher registers the interpreter, but real Codex was not run against them here. Codex's tools are fixed at `thread/start`, so a procedure remembered in a turn is called through a `procedure` tool |
| H9 | Refinements in CEL, written by the model at `remember` | `controller/interp` | **Built** (`9ee7e68`). The model is the actor the procedure was remembered from, asked through a contract titled `refine` when it holds one (the scripted agent does; Codex does not yet, so its procedures keep their base types). At most 3 attempts. The environment has no `invoked_at`: records carry no timestamp, and H changes no record field. `map` and `filter` are left out altogether |

## Status

**Implemented:** A (all), B3, B4, B6, B7, B8, B10, C1, C2, D2, F1–F9, H0–H9.
**In part:** B1, B2, D1, D3.
**Not built:** B5, B9, B11, C4, D4, D5, D6, E1–E7, F14 (a decision for the human). **Superseded by H:** F10–F13 (dissolved), G1–G4. **Deferred:** C3.

Every Go test and every `skyra demo` scenario pass, each ending in a
byte-identical replay. A fake-Codex conversation driven through the webhost
(turns, `echo`, `read`, a native attempt, a close) replays byte-identically.
Real Codex was not run. The Status column above says what each change became;
the per-document proposals say the same for their documents.

| Commit | What |
|---|---|
| `d49ce18` | A: returns address the slot; faults carry their observation |
| `a275748` | B1 (in part), B6, B7, C1, C2: one authority per Boundary; the surface is identity and contracts |
| `dad1bf0` | B2 (in part), B3, B4, B8, B10: Boundaries committed and looked up; resume from the tree; authored genesis |
| `8ba6f4c` | D1 (narrow), D2, D3 (in part): the room's `system.narrow`; references join the caller's reach |
| `a24fdfb` | the document edits below |

## Order

1. ✅ **A** (A1–A9). No change to record encoding except the new fault kind.
2. ✅ **C1, C2**, **B6, B7**; ◐ **B1**; C3 deferred: the surface shrinks and the Boundary becomes
   authority only, shared, rendered once. These land together.
3. ✅ **B3, B4, B8, B10**; ◐ **B2**; ✗ **B5, B9**: the Boundary committed and looked up, the stack durable,
   the room at genesis, crash recovery and resume from the tree.
4. ✗ **B11**, then frame hashes.
5. ✅ **D2**; ◐ **D1** (narrow only), **D3** (narrow's reference only); ✗ **D4, D5**: the room's facets, the c-list, facets at registration.
6. ✗ **E**: identity, one encoding change for all of it.
7. ✗ **C4** and **D6**, with improvements item 4: Codex as an agent, the loop
   operator.
8. ✓ **F** (2026-10-01, branch `self-extension`): F1 first; then F2–F3 (types), F4–F5 (routes), F6 (routing), F7
   (the interrupt), F8, F9. Self-extension (28, `system.register`) follows.
9. ~~**G**~~ (agreed 2026-10-02): superseded by H, as is F10.
10. ✓ **H** (agreed and built 2026-10-03, branch `sky-boundaries`): H0, H1 (remove), H2 (fan-out), H3–H4 (the
    Boundary's syscalls), H5 (the interpreter), H6–H7 (remember, and running
    what it built), H8 (the demo), H9 (CEL refinements). Real Codex was not
    run against H8.

## Per document

| Document | Proposal | Kind | Implemented |
|---|---|---|---|
| [23](https://github.com/skyraOS/skyra/blob/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs/next/23-desktop-app.md) | [23-desktop-app-proposal](https://github.com/skyraOS/skyra/blob/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs/next/proposal/23-desktop-app-proposal.md) | cut 3 gets its mechanism | **Done**: cut 3's mechanism named; code: the admin facet is not built |
| [24](24-the-room.md) | [24-the-room-proposal](24-the-room-proposal.md) | implementation plan | **In part**: status line added; see B |
| [26](26-agents-and-facets.md) | [26-agents-and-facets-proposal](26-agents-and-facets-proposal.md) | implementation plan | **In part**: `system.narrow` and its references built; see D |

Removed on 2026-09-30, with their per-document proposals, because they were
retired or fully done: 14 (interpreted, not stated), 15 (adapters), 16
(ingress), 19 (the app-server gap inventory), 22 (the read tool) and the
agenda. The proposals for 20, 21 and the research question were removed too:
their edits are applied, and those documents stay. All are in git history.

Removed on 2026-10-28, with their per-document proposals: 17 and 18 (the
app-server in custody, replaced by [49](49-services-behind-adapters-proposal.md)),
25 (the surface refactor, done by 49's cleanse), 30 (types by origin, built),
and the proposals for 32 (built), 37 (superseded by the
[delegate spec](../../ideas/delegate-procedure-spec.md)), 40 and 41–42
(built), think and act (never applied). 32 itself moved to
[`docs/proposals/procedures.md`](procedures.md).
