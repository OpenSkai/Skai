# 55 — One tool trees: the invariant

Date: 2026-11-03

Status: **Historical draft.** This proposal describes the functional core of
[54](54-one-tool-per-model-experiment-proposal.md). The [archived version](https://github.com/skyraOS/skyra/blob/dac4f5bc83d81a7e446a34dbd9b8abd0a63297c6/docs/next/proposal/55-one-tool-trees-invariant-proposal.md)
includes the original Lean proofs. The Go tests still replay the
[JSON fixtures](../../../controller/apprentice/typesys-prototype/invariants/vectors/) generated from that specification.

## Superseded by 58

[58](58-type-and-transition-machine-proposal.md) proposes a different type
and transition machine. The following table compares the two designs.

| Here | In 58 |
|---|---|
| Invariant 19: until a guard is written, the refinement type is the default string match | The default survives as the **default branch**, stored only when the model gives no assumption. A new base's refinement is **empty**: its first arrival is `null` and the model is called |
| Invariant 20: a return base type is the contract, the bases passed and the shape back | Kept. 58 fixes the shape: keys, recursively, with each leaf's JSON kind; key order, array order and array length excluded; one number kind. The **core** infers it from the bytes |
| Invariant 22: a refinement type is a return base type and its guard, hashed | A refinement is **one per base, always the current version**: the base's set of **branches** (conditions with the instructions they select), each with a local id. A version's id hashes its base and its branches |
| Invariant 23: every known base type has exactly one guard slot | Every installed base has exactly **one current refinement version**; earlier versions are **stale**, kept in lineage, never evaluated |
| Invariant 25: on first sight, the slot is made with the default guard | `hesitate` installs the base with an empty refinement |
| Invariant 26: a rewrite overwrites the one slot | Nothing is overwritten. `startle` and `reconcile` publish a new current version; the previous goes stale. A conflict retires the older branch by local id and keeps its remainder |
| Invariant 29: two paths, a return guard (continue or fall back) and an invoke guard (procedure or model) | One path: `distinguish` evaluates the current refinement and selects a branch; `trust` runs it; `null` calls the model (`startle`); a conflict reconciles. Guards return instruction templates or `null`, not Booleans, and are stored under the base of the value that arrived; there is no separate invoke guard |
| Guards: each (input, output shape) has one guard, overwritten when a value changes | A base holds many branches, never overwritten. The model is never shown existing branches; the system checks and reconciles |
| The Go shell computes canonical shapes and evaluates guards | The core infers shapes and evaluates CEL in-process; the shell provisions, commits and runs what `trust` selects |
| Invariant 32: guards decide and never execute | Kept: `distinguish` selects and runs nothing; `trust`'s instruction runs through the shell |

Invariants 1 to 18, 21, 24, 27, 28, 30 and 31 are unchanged by 58.

## The invariants

Every invariant the system holds, with the theorem that proves it, or what
it rests on when Lean does not. The proof names refer to the archived version.

**Identity**

1. A contract is its binary and its input shape, nothing else; every one is
   made by `identify` (`contract_identity`, `identify_parts`).
2. An observation type is its contract and its own output shape; every one is
   made by `ObservationType.of` (`observation_identity`).
3. Values never enter a type. Value is CEL's. What the system makes of a
   value is its refinement type, which an observation carries beside its
   type (invariant 19).

**Observations**

4. `observe` is the only way to an observation from an instruction, and
   `rootObservation` the root's endowment. `Observation`'s constructor is
   private, so validity throughout a lineage is by construction
   (`observe_eq_some`). Across the Go package boundary it rests on unexported
   fields.
5. An effect has no members; a computation has members. Every observation is
   exactly one (`Observation.effect_iff`, `Observation.computation_iff`,
   `Observation.effect_xor_computation`).
6. The caller never says what it sends: `observe` decides by what it has, and
   admits by the kind of node sending it. An exit comes from every kind; a
   description and a packaged reach from a delegate, each through its own
   contract; a goal is never written: a delegate cuts it, through `goal`,
   from lines of a text in its scope; an input, through `create_input`, and what came back
   through its `perform_effect`, typed by the contract passed to it, from an
   act node. Nothing comes from nowhere: what an act node dispatches is an
   observation in its scope, never a raw string, and what an input holds
   that the node already has, it refers to by name, never retypes.
7. A computation comes three ways, no member twice (`observe_computation`):
   from a delegate, through `delegate`; from a delegate, through `goal`, a
   goal of one member, what it was cut from (`observe_goal`), so every goal
   traces back to the tree's input; or from an act node, through
   `create_input`, an input filled from names in its scope, which are its
   members (`observe_filled_input`). Everything else an act node makes is an
   effect (`observe_act`).
   Nothing becomes an effect through `observe`, `root`, `return`,
   `perform_effect`, `delegate` or `goal` (`observe_not_through`); a description and
   a packaged reach come only from a delegate (`observe_composed`), an input
   only from an act node (`observe_input`). An exit the system forces is a
   fault.

**Kind and authority**

8. The apprentice is one binary and its contracts: `observe`, `root`, `exit`,
   `return`, `perform_effect`, `create_input`, `delegate`, `goal`, `create_delegation`,
   `create_act`, `package_reach`; each of that binary, none twice
   (`Apprentice.contracts_mine`, `Apprentice.contracts_nodup`).
9. The apprentice's contracts never count, for the self check or the kind
   (`classify_apprentice_before`, `classify_apprentice_after`).
10. No agent reaches its own binary, at every count, the root included
    (`classify_none_iff`, `rootKind_none_iff`).
11. Two kinds, act and delegate; there is no effect node. A child's kind is
    counted from what its delegate passed, under the tree's act bound
    `act`, which the root sets: one to `act` contracts an act node, more a
    delegate (`classify_act_iff`, `classify_delegate_iff`). At `act = 1`,
    one contract is an act node and two or more a delegate
    (`classify_one_act_iff`); raising the bound only moves that line
    (`classify_act_mono`). A
    delegate passes at least one contract: none is refused
    (`classify_passes_one`). Decided in the `observe` phase. The root's kind
    is not counted: no delegate chose its reach. It is given, by whoever
    started it (`rootKind_given`).
12. The kind decides what is loaded: `exit` and `return` for every kind;
    `create_input` and `perform_effect` for an act node; `delegate` and `goal` for a delegate.
    `observe` and `root` are never loaded, nor `create_delegation`,
    `create_act` and `package_reach`, which `delegate`'s CEL runs before the
    model's point; and loading never changes the kind (`loaded_mine`,
    `loaded_never_privileged`, `classify_loaded`). The kind also decides how
    a delegate's CEL describes the child, the act transformation: an act
    child by `create_act`, with no reach to pass on; a delegate child by
    `create_delegation`, with its reach packaged (`parts_apart`).
13. Only an act node invokes a contract outside the apprentice, through
    `perform_effect`; a delegate only passes on (`offered_invoke`,
    `offered_delegate_invokes_nothing`, `offered_apprentice`).
14. A parent passes only contracts it holds (`passable_iff`).
15. `self` comes from the kernel, never a payload. The Go enforces it.

**Scope**

16. An agent passes only what is in its scope: what it was passed, what its
    children returned, what it created (`mayPass_iff`). An observation is
    obtained only by endowment, creation or introduction.
17. A child starts with only what it is passed; a parent keeps its scope and
    adds what is returned (`receive`).
18. A return holds something, and nothing its model created directly
    (`mayReturn_iff`). Passing is not creating. Nothing returned meets the
    lineage of what the node was passed (`nodeMayReturn_iff`).
19. Refusal is by refinement type: two observations of one refinement type
    are the same. Uniqueness is the system's interpretation; there is no
    stamp. An observation carries its refinement type, which `observe` and
    `rootObservation` are given, and Lean takes as a value; of one type and
    members, two observations are one exactly when their refinement types
    are (`observe_same`). Until a guard is written, the refinement type is
    the default's, a string match: one return base type and one value, one
    refinement type; another value, another (`defaultRefinement`,
    `defaultRefinement_iff`). The shell digests each value it holds, so the
    value never enters a type. So two results of one contract and shape are
    one observation when they are the same string, and two cuts of one text
    are two when their text differs.

**Base types, refinement types and guards**

20. Two edges, two base types. Down an edge, an input base type is the
    contract and the return base types passed, in order, hashed; up an
    edge, a return base type is the input base type it answers and the shape
    back, hashed (`input_eq_iff`, `return_eq_iff`). So a return base type is
    the contract, the base types passed and the shape back; not the parent, the
    path, the depth, the goal, or any guard (`base_eq_iff`). Refinement types
    are never part of a base type.
21. Input base types are made only by `create_invoke` (`createInvoke`), and
    return base types only by `create_return` (`createReturn`), which takes
    the input base type it answers: every return answers an invoke. Their
    constructors are private. Nothing comes from nowhere: calling a
    contract of the apprentice crosses an edge too, so what it makes (a
    goal, an input, a description, a packaged reach) has a return base type,
    and what two contracts make never share one (`baseOf_isSome`,
    `baseOf_apart`).
22. A refinement type is a return base type and its guard, hashed.
23. Two levels, kept apart: the base types the system recognizes (`known`),
    and a guard slot for each (`guards`). Every known base type has exactly
    one guard, and only a known one has any (`Store.WellFormed`,
    `refinement_known`); so one refinement type each (`one_refinement`).
24. A guard belongs to one base type and cannot move (`refinement_base`;
    `Guard b` is indexed by `b`).
25. Unseen is a hash the system does not recognize: no slot at all
    (`see_unseen_iff`). On first sight the base type becomes known and its
    slot is made with the default guard; no other slot is touched
    (`see_known`, `see_other`, `see_wellFormed`).
26. A rewrite overwrites the one slot of a known base type; an unknown one
    has no slot (`rewrite`, `rewrite_wellFormed`).
27. `known` only grows: seen stays seen (`see_grows`, `rewrite_known`).
28. The one assumption is no hash collisions, written once (`Hashes.Sound`)
    and taken as a hypothesis. Lean never computes a hash.

**Control**

29. Two paths, never a third: a return continues without the model only when
    its return base type is seen (`see`) and its return guard holds
    (`ret_continue_iff`); an invoke runs a procedure only when its input base
    type is seen (`do`, `do_unseen_iff`) and its invoke guard holds
    (`invoke_procedure_iff`). Anything else falls back.
30. Novelty measures, never refuses; validity refuses.
31. A replayed procedure is still its subtree in the records: the original
    invoke grants, each observation through the kind it was first made by.
    Not yet proven.
32. Guards decide and never execute; only `skyra-spawn` execs, enforced by
    the OS. On macOS, in part, until 52 is built.

The default guard's value is settled for sameness: a string match on the
value (`defaultRefinement`), which the shell digests. `Guard.default`, the
slot procedure memory keeps per return base type, still does not carry it.

## Contract identity proof

Every contract goes through `identify`, which refuses a binary without a
known scheme and digest, or a shape that is not well formed, and every contract carries the
proof that it passed. So rebuilding a contract from its parts always gives it
back (`identify_parts`). The scheme is part of the identity: the cdhash and
the SHA-256 of one binary are different contracts, never confused. Whether
the hash belongs to the binary is the runtime's to compute. `Binary` and
`Schema` are distinct types, so swapped arguments do not typecheck. Every shape, input
or output, is checked by one predicate, `Schema.wellFormed`: non-empty for
now, and the one place a canonical check goes when Lean takes it from
`contract.Normal`.

A contract is identified by the pair, never by a second hash of it. Two
contracts are the same exactly when their binaries and shapes are; no proof
of a contract's identity assumes anything about collisions (base and
refinement types do, and say so: see "Base types and refinement types"). One binary may have several shapes, each
its own contract. A return's shape is `create_return`'s (see [56](56-tree-machine-proposal.md)).

## Observation identity proof

An observation is typed by the contract it came back through (binary and
input) and its own output shape. The contract has one input; the many
observations of one invocation share it and differ in their shapes. Every
observation type goes through `ObservationType.of`, which refuses an output
shape that is not well formed, so rebuilding one from its parts always gives
it back (`ObservationType.of_parts`).

Blame runs both ways: an input that does not fit the contract is the
caller's, an output that does not fit is the agent's. What an output must fit
is not settled: shapes the contract declares, or the input it is passed to.

## Observe: the one way to an observation

`observe` is the boundary. It is the only function that creates an
observation from an instruction: `Observation`'s constructor is private, so
nothing outside this file can make one any other way, and every member of an
observation was made before it. Validity throughout a lineage is by
construction; there is nothing else to check. Protecting it means protecting
this file (see "The Go shell"). The root's endowment is the one observation
with no instruction before it, made by `rootObservation`, through `root`.

An observation is an effect or a computation, by what it has:

- **An effect** has no members. Every observation-producing syscall is one:
  an exit, from every kind; from a delegate, a goal through `goal`, a
  description through `create_delegation` or `create_act` and the reach it
  passes through `package_reach`, each its own contract; from an act node,
  an input through `create_input`, and what came back through its
  `perform_effect`, typed by the contract passed to it, outside the
  apprentice; the root's endowment.
- **A computation** has members, none twice, in order. Only a delegate makes
  one, through `delegate`: the description, the goal, the reach packaged for
  a delegate child, and the observations passed. A child's input is that
  computation.

The caller never says which it sends. `observe` takes the kind of node
sending, decided in the `observe` phase by `classify` (see "Act or
delegate"), and admits what that kind may make. Nothing is made as an effect
through `observe` or `root`, which are privileged, `return`, which passes,
`perform_effect`, which takes on the contract passed to it, or `delegate`,
which composes. An exit the system forces is a fault, never an exit status.

An observation's type has two halves, typed apart here: the contract it came
back through (the input half) and its own output shape (the return half). At
runtime they are joined in its hash.

A computation's members are a list, in the order passed: order is part of
what a child is shown, so `[a, b]` and `[b, a]` are different computations.
The members' types stay on the members, so a computation holds them without
restating them.

## Inputs

A child's input is one computation, the delegate's: the description, the
goal, the reach packaged, then the observations passed to it, in order. It is
never empty: it always holds its goal. `{}` is the input of a contract that takes none. Nothing else is
assumed of a callee's declared shape.

## Scope

An agent may pass only what is in its scope: what it was passed, what its
children returned, and what it created. The direction says who the sender
is: on invoke the parent, on return the child. An observation is obtained
only by endowment (`rootObservation`), creation (through `observe`), or
introduction (passed on invoke or return), the object-capability rule. The
runtime supplies the sender's scope as a value, from the records; Lean
checks it.

Every kind returns through `return`, and its shape is `create_return`'s: the
observations returned, in one array, under the name of the node returning
them. The model emits integers into it, references to observations in scope;
passing is not creating. A return holds something, and nothing its model
created directly. A violation is a fault. What its model created is the
frame's own, known from its state, never a field on an observation.

Nothing returned may meet the lineage of what the node was passed
(`nodeMayReturn`): it would be found twice on one edge, once going down and
once coming back. Nothing is assumed about what a node should return beyond
this.

## The two edges

Every edge of the tree is crossed through one of two wrappers, each the
fixed shape `wrapper<T>`, and each mints the base type of its side. A base
type is created nowhere else.

| Wrapper | Mints | Novelty | Guard |
|---|---|---|---|
| `create_invoke<T>` (down an edge) | the input base type: the contract and the return base types passed | `do` | invoke guard → `invoke` |
| `create_return<T>` (up an edge) | the return base type: the input base type it answers and the shape back | `see` | return guard → `ret` |

The return base type is a hash of the input base type, so it cannot be made
without one: every return answers an invoke, by construction. The root's
input base type is minted when the kernel invokes it.

The input base type is minted from the contract, not its binary. Every
contract of the apprentice is the apprentice's binary, so by binary a goal
and an input, both made from the same names, would be one base type; by
contract they are two. The same holds outside the apprentice:
two shapes of one binary are two contracts, and two input base types.

Calling a contract of the apprentice crosses an edge like any other, so
nothing comes from nowhere: `goal(of, lines)` is an invoke of `goal`, passed
what it cuts, and the goal it makes has the return base type `baseOf` mints,
down to `goal` and back up with the goal's output shape. The lines it cuts
are not in its type, as no value is. Descriptions, inputs and the packaged reach
are minted the same way.

Novelty is by base type, never by value, and split by direction, as one input
gives many observations. Down an edge (`do`), an input base type is unseen
when this binary has not been handed this sequence of return base types
before. Up an edge (`see`, below), a return base type is unseen when the
system does not recognize its hash.
The goal is typed like any observation; its base type is made from what it
was cut from, never from its lines, so it does not change an input's novelty.

Novelty is apart from validity: validity refuses, novelty measures. The
runtime supplies the history; Lean answers.

## Return base types and refinement types

A return base type is a hash of two things: the input base type it answers
(itself a hash of the contract and the return base types it was passed, in
order) and the shape of what came back. A refinement type is a
hash of a base type and its guard's code. Refinement types are never part of
a base type: two nodes with one binary, handed observations of the same base
types and returning the same shape, are one base type, wherever they sit in
the tree, whatever guards stand upstream.

Equality is by hash, so it is string equality, and Lean never computes a
hash: Go does, and Lean takes the hashes as values. What that assumes is written once,
`Hashes.Sound` (no collisions), and every theorem that needs it takes it as a
hypothesis.

Two levels, kept apart (`Store`). The base level is `known`: the base types
the system recognizes. A base type is unseen when the system does not
recognize its hash: it has no slot at all, not an empty one. The refinement
level is `guards`: one slot per known base type, holding its one guard. A
slot is made exactly when a base type becomes known, so every known base type
has exactly one guard and only a known one has any (`Store.WellFormed`).
Neither level is keyed by parent: the base type already holds the contract and
what it was passed, and a child never knows its parent exists. The parent
matters to the records of what happened, and to remembering, which is off.

When a return comes back, Lean decides (`see`): seen, or unseen. On unseen
the base type becomes known, and its slot is made with its one guard, the
default. That is an invariant of the system, so it is Lean's. The shell
reacts: on unseen it registers the default CEL for that base type. When a
guard breaks, the model runs and writes another, which overwrites the one
slot (`rewrite`); the base type is the same and stays known, and its
refinement type is the new hash. An unknown base type has no slot to
rewrite. `known` only grows (`see_grows`, `rewrite_known`), and both keep the
store well formed (`see_wellFormed`, `rewrite_wellFormed`).

So there is one refinement type per base type (`one_refinement`), and a
guard cannot move to another base type (`refinement_base`): its refinement
type hashes in the base type it was written for, and `Guard b` is indexed by
it.

A rewrite of base type `T`'s guard may cascade, by design: a new guard means
the behavior changed. It runs both ways along the tree's edges: down, to
every node passed an observation of `T`, and up, to the node it was returned
to. On each side,
each guard meets what now comes to it. Where one holds, it absorbs the change
and the cascade stops there. Where one breaks, the model runs and rewrites
it, and that new refinement type is a change for its own neighbours in turn,
up and down. `T` itself stays seen; the cascade goes only as far as guards
cannot absorb it. A rewrite changes no base type, so every guard downstream
keeps its slot, and the guard decides.

### Example: the path is not in the type

One observation is passed down a tree by two paths: 11 deep on the left, 9
deep on the right. At the bottom of each, the same binary is handed it, and
returns the same shape.

```
left:   n1 → n2 → … → n11 → B(obs) → [string]
right:  m1 → m2 → … → m9  → B(obs) → [string]
```

Both returns have one refinement type. The return base type is its input
base type (the contract and the base types passed) and the shape back, and all
three agree:

- **The binary**: `B` on both sides.
- **What it was passed**: `obs`, whose base type travels with it. A
  pass is an introduction, never a new observation, so 11 hops or 9 leave it
  unchanged.
- **The shape back**: `[string]` on both sides.

So one base type, one guard, one refinement type. Depth is not in the hash,
and neither is the path.

They differ only if what `B` is handed differs: another observation in its
input, one of another base type, or the same ones in another order
(`[a, b]` is not `[b, a]`). The goal does not count: its base type is made
from what it was cut from, never from its lines.

## Guards

There are two paths, never a third:

| | Guard holds | Guard breaks |
|---|---|---|
| **Shape unseen** | | fall back to the model |
| **Shape seen** | continue: the apprentice takes the next instruction, with no model | fall back to the model, which writes or extends that shape's guard |

The system handles shape; guards handle assumptions. A guard is CEL, in the
apprentice's refinement environment (`apprentice/refine`: `input`,
`input_type`, `returns`, `types`; no `map`, no `filter`, no clock). Each
(input, output shape) has exactly one guard, so one input, which may return
many shapes, has as many guards as shapes it has returned.

Until the model writes one, a shape's guard is the default: a string match
on the value last returned. It is overwritten when the same input returns the
same shape with a different value: the world changed under the procedure, and
the model, falling back, writes a guard that covers more.

The objective is coverage: for a given input, as many of its outputs as
possible fall inside a guard that holds, so the procedure runs
deterministically, with no model. A model's own writing rarely repeats, so it
mostly falls back; that is low coverage, and it is measured.

### Example

A run on `{"path": "~/Documents/A"}` was remembered as:

```
r0c0 = list_dir({path: input.path})        → ["notes.md", "q3.xlsx"]
r1c0 = categorize({files: returns.r0c0})   → {"docs": ["notes.md"], "sheets": ["q3.xlsx"]}
```

1. **The default guard**, before any model has written one:

   ```cel
   returns.r0c0 == ["notes.md", "q3.xlsx"]
   ```

   The next run with the same input and the same listing: the guard holds,
   `categorize` runs compiled, no model.

2. **The world changes.** `report.pdf` appears. The shape (an array of
   strings) is seen; the string match breaks; the apprentice falls back. The
   model writes a guard that covers more:

   ```cel
   returns.r0c0.all(f, f.endsWith(".md") || f.endsWith(".xlsx") || f.endsWith(".pdf"))
   ```

   Any listing of those kinds now runs compiled: one input, many outputs.

3. **Outside the assumption.** `clip.mov` appears. The guard breaks; the
   model extends it, or handles it another way.

4. **An unseen shape.** The directory becomes unreadable, and `list_dir`
   returns `{"error": "permission denied"}`. This input has never returned
   that shape, so it falls back with no guard involved. Handled, the shape
   gets its own guard:

   ```cel
   types.r0c0 == "list_dir → {error: string}" && returns.r0c0.error.startsWith("permission")
   ```

   One input, two shapes, a guard for each.

### The invoke path

The invoke path mirrors the return path. An unseen input base type (`do`:
this binary has never been handed this sequence of types) runs the model. A seen
one runs its invoke guard over the input's values: if it holds, the remembered
procedure runs in place of the model, for the whole subtree; if it breaks,
the model runs, and writes or extends the guard.

A return guard decides whether to continue inside a procedure; an invoke guard
decides whether to enter one. Goals share one base type, so many procedures
may sit under one input base type ("categorize `~/A`" and "summarize `~/A`").
Which one runs is whatever the model encodes in the invoke guard's CEL; the
system runs what is encoded and decides nothing. The default invoke guard is a
string match on the whole input: reuse only for an identical input, until the
model writes one that covers more.

A procedure replays its calls under the original invoke grants, and creates
each observation as the kind that first created it. So a
procedure in place of a subtree is still that subtree in the records:
lineage, scope and `nodeMayReturn` hold as they did for the model.

### Who executes

Guards decide; they never run anything. On both paths:

```
CEL guard         holds / breaks                       pure, no effects
Lean ret/invoke    continue / fallback / procedure      policy
apprentice        writes the instruction               meaning; cannot exec
skyra-spawn       checks the grant, execs              mechanism; the only exec
```

Execution is enforced by the OS, never by CEL, Lean or a Go package any code
could route around ([52](52-kernel-provisions-apprentice-spawns-proposal.md)):
the apprentice's seccomp filter denies `fork`, `pipe` and `exec`, and its one
authority is a socket to `skyra-spawn`, bound to its grant. `skyra-spawn`
alone execs pinned binaries, and only those the asking socket's grant allows.
A procedure's replayed call runs in the Landlock domain of the invoke grant it
was learned under, as the model's act node would have.

**For now, on macOS:** 52 is Linux only and not built. The experiment runs
under today's kernel, which mediates every hop, with Seatbelt allowing exec
only for the program being run. That enforces part of the rule, not "only
`skyra-spawn` execs"; accepted until 52 exists.

## Act or delegate

There are two kinds of node, act and delegate. There is no effect node. An
effect is an observation, one with no members. An act node makes them with
`perform_effect(<contract>, <observation>)`: a generic, a dispatch, that
takes on the properties of the contract passed to it.

Nothing comes from nowhere. What an act node dispatches is one observation
in its scope, by reference: one it was passed, such as its goal, or one it
made through `create_input`, from a string. A string, because that is what
a model ("summarize this"), an API and a shell line all take; whatever
structure it has, a JSON body for instance, is value, and value is CEL's. In
one call, the act node may make the input and dispatch it:

```
[ create_input("summarize this")
, perform_effect(<contract>, {"earlier": 0}) ]
```

The dispatch crosses an edge, so `create_invoke` mints its input base type
from the contract and the return base type of the observation
dispatched. Values never enter a type (invariant 3): two inputs of
different text through `create_input` are one input base type, and what
tells them apart is CEL's, over the value. The
type of what comes back is never declared: it is learned, on the way back,
where `create_return` mints its return base type. The act node returns what
came back; what it made through `create_input` it may dispatch but never
return (`mayReturn`).

A child's kind is counted, at pass time, from the contracts its delegate
passed; a delegate passes at least one. The root's kind is not counted: no
delegate chose its reach. It is given, by whoever started it, with `self` and
the reach; only the self check applies.

The core passes the tree's act bound, the apprentice, a child's contract and
the contracts its delegate passed as values, and Lean decides, in the `observe` phase: refused,
an act node, or a delegate. The apprentice's contracts are taken out first;
they count for neither the self check nor the kind. Then no contract of the
child's own binary may be in what is left, at every count, and duplicates
count once:

- **None: refused.** A delegate passes at least one contract.
- **One to `act`: an act node.** It dispatches observations to those
  contracts, with `perform_effect`, and makes them with `create_input`.
- **More than `act`: a delegate.** It passes them on, through `delegate`.

At `act = 1`, the one-contract tree, that is one contract an act node and
two or more a delegate.

The kind also decides how the delegate describes the child, the act
transformation (`parts`). The parent's model only ever calls `delegate`; it
never chooses the child's kind. The core intercepts a `delegate` that passes
one contract and provisions an act node from it:

| Child | Description | Text | Reach |
|---|---|---|---|
| act (one contract) | `create_act` | "Act on the following goal: " | its one contract, to invoke; nothing to pass on |
| delegate (two or more) | `create_delegation` | "Compose and Delegate the following goal: " | packaged through `package_reach`, pass-only |

Each description is its own contract, so each has its own base type and one
fixed string, and its exact-match guard always holds, whichever kind the
child is: the model never wakes for a description. An act child's input base
type differs from a delegate child's with the same goal and observations.

Two identities, each the stricter for its question. The self check compares
binaries, so an agent cannot reach itself through another of its shapes. The
count compares contracts, so two shapes of one binary are two contracts, and
make a delegate. Either other choice would open a hole.

Once the kind is known, the apprentice's contracts for it are loaded into
the reach (`loaded`). They are handles with their CEL filled in, run when
selected. `observe` and `root` are privileged and never loaded, and loading
never changes the kind.

Two things this invariant does not cover, on purpose:

- **A contract may be wide.** The count is per contract, and nothing bounds
  what one contract covers: a shape of `{"type":"any"}`, or one contract over
  many subcommands, is one contract and so an act node. The rule is only
  as narrow as the contracts registered. A concession for now; the
  experiment registers narrow ones.
- **`self` must be honest.** The theorems hold for the `self` they are given.
  It is the actor being provisioned, supplied by the kernel at pass time,
  never by a parent's payload. The Go enforces this.

## Pass time and provision time

**Pass time** is the parent's act: it chooses the contracts and the
observations a child gets. Checked, in order:

1. **The Boundary.** Every contract passed is held by the parent
   (`passable`).
2. **The observations.** Every one passed is in the parent's scope
   (`mayPass`); the goal is an effect made through `goal`, and the child's
   input the computation made through `delegate`.
3. **The kind.** `classify` runs on the child's contract and the contracts
   passed. Only now is it known to be an act node or a delegate, and only
   now does `delegate`'s CEL pick the description (`parts`).

A child's actor (the model that runs it) is supplied by the core through
`delegate`, never drawn from the parent's reach. So reach need not shrink
from parent to child, and a node may grant its whole reach to one child: its
actor's binary is not among what it is passed. A run may loop; the depth
bound stops it.

**Provision time** is the kernel's act: it grants the child what its kind
allows. A contract outside the apprentice is held with one of two rights: to
invoke it, or only to pass it on. The apprentice's contracts for the kind are
loaded beside them.

- **An act node** may invoke the contract it was passed, through
  `perform_effect`, with one observation in its scope, and make inputs
  through `create_input`.
- **A delegate** may only pass on the contracts it was passed, through
  `delegate`, and makes goals through `goal`. It invokes nothing.

Every kind holds `exit` and `return`.

Pass-only is the right a pure-control node needs; capability systems keep
passing on apart from using (seL4's Grant right, SPKI's propagate flag).

## The Go shell

The functional core is policy; the imperative shell is mechanism. The core
is specified and proven in Lean, and runs as one Go package, `core`, that
agrees with the Lean on every vector the Lean writes (see "Plan"). Where this
proposal says Lean decides, the running decision is `core`'s. The shell
computes facts, asks `core`, and carries out the answer; it decides nothing.

| The shell does | With the core's |
|---|---|
| Computes each binary's hash (cdhash or SHA-256) and canonical shapes | `identify`, `ObservationType.of` |
| Supplies the apprentice's binary and contracts | `Apprentice.of` |
| Supplies `self`: the actor being provisioned, from the kernel, never from a payload | `classify` |
| Reads the parent's reach at pass time | `passable` |
| Reads each agent's scope from the records, what a node was passed, and what its model created | `mayPass`, `receive`, `mayReturn`, `nodeMayReturn` |
| Classifies a child at pass time, and supplies the root's given kind | `classify`, `rootKind` |
| Runs `delegate`'s CEL: the description for the child's kind, the goal, the reach packaged for a delegate child | `parts` |
| Creates every observation by calling `observe` with the sender's kind, and records it; the root's by `rootObservation` | `observe`, `rootObservation` |
| Grants what the kind allows: invoke or pass-only rights, and the apprentice's contracts for it. Faults an invoke of a pass-only contract in the `observe` phase | `offered`, `loaded` |
| Builds the prompt and the contracts offered from the `Offer` | `offered` |
| Reads the history of inputs from the records | `do` |
| Hashes input, return and refinement types: `create_invoke` down an edge, `create_return` up; mints what an apprentice contract made through both | `Hashes`, `createInvoke`, `createReturn`, `baseOf` |
| On unseen, registers the default CEL for that base type; on a rewrite, the model's | `see`, `rewrite` |
| Evaluates a shape's guard in CEL (`apprentice/refine`), writing the default string match until the model writes one | `ret` |
| At invoke, evaluates the invoke guard, and runs the remembered procedure in place of the model, its calls under the original invoke grants | `invoke` |
| Runs the model; stops a run at the depth bound. A forced stop is a fault, never an exit status | |

`observe` is the boundary. In `core`, `Observation` has only unexported
fields and `observe` is the only function that makes one, so nothing outside
the package can make one any other way: Go's form of the private
constructor. `core` is pure, holds no state and imports nothing of the shell.
The original CI checked compilation, theorem axioms and agreement with the vectors. The current Go tests check the recorded vectors.

Left free, to observe: children may share a contract, a node may grant its
whole reach to one child, and a run that loops stops at the depth bound.

## Plan

Values never enter a type: `ObservationType` stays (contract, output shape),
and base and refinement types are hashes of binaries, base types, shapes
and guards. Value is CEL's, configured per shape, on both
paths. For the first runs, guards use the default implementation and
`remember` is off, so no procedure exists and every path falls back to the
model; guards still run, and whether each would have held is recorded.

1. **Finish this proposal.**
   - The default CEL implementation: a string match on the value, for return
     and invoke guards.
   - The refusal rules (no member twice, `mayPass`, `nodeMayReturn`) refuse
     by refinement type, and run after refinement types are assigned: two
     observations of one refinement type are the same, and a second is a
     repeat. There is no stamp; uniqueness is the system's interpretation,
     not an observation's identity. Until Lean takes refinement ids, it
     compares `ObservationType`, which is coarser.
   - Known gaps, written down: endowment has no case in Lean; an invoke
     node that paraphrases its input breaks lineage; contracts may be wide; 52 is not
     built on macOS.
   - The README entry; commit.
2. **The Lean spec and its vectors.** A Lake project pinned to Lean 4.35, in
   `controller/apprentice/typesys-prototype/invariants`; its files are the source of truth, and
   this proposal points to them.
   Never linked or executed by the apprentice. CI compiles it and runs
   `#print axioms` on every theorem, accepting only `propext`,
   `Classical.choice` and `Quot.sound`. A Lean executable writes test
   vectors as JSON: inputs and Lean's answers for every decision, exhaustive
   where the domain is small, generated across it where it is not.
3. **The Go core.** One pure package, `core`, a port of the Lean, decision
   for decision. `Observation`'s fields unexported; `observe` its only maker.
   Its tests replay every vector and fail on any disagreement, so a change
   to either side alone fails CI. Each invariant is also a Go property test,
   named for its Lean theorem.
4. **The Go shell** (apprentice, `proceduretools`, `claude/resident`), as
   [56](56-tree-machine-proposal.md) specifies it.
   - The contracts offered follow the kind: `exit` and `return` for every
     kind; `create_input` and `perform_effect` for an act node; `delegate`
     and `goal` for a delegate.
   - `delegate` runs `passable`, `classify` and `offered`; its input is the
     computation made through `observe`; the model passes observations by
     integer references into one array.
   - What comes back is created through `observe` with the sender's kind;
     every return is checked by `mayReturn` and `nodeMayReturn`.
   - Guards are evaluated with `apprentice/refine` (default string match);
     holds or breaks is recorded; with `remember` off, always fall back.
   - Both novelty measures are recorded; the depth bound is kept.
5. **The treemap harness.** Choose the slice (count candidate directories
   first); the spec sections, written by the user; narrow contracts (`list_dir`,
   `stat`) with tight shapes; a `find` manifest taken before the run for the
   coverage check; a renderer that draws the tree from `.skyra/` records.
6. **First run.** Real Claude or Codex, the small slice, several runs. Read
   the trees.

Stop for review after steps 1, 2, 3 and 4.

Open: where `core` lives beside the Lake project in
`controller/apprentice/typesys-prototype/invariants`.
