# Proposals and design history

These records preserve earlier designs and their original status reports. For current behavior, start with the [architecture guides](../README.md). The [previous directory](https://github.com/skyraOS/skyra/tree/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs) contains retired benchmarks, setup notes and desktop proposals.

For the Go implementation, start with [agentic programs](agentic-programs.md), [the tree machine](56-tree-machine-proposal.md) and [the model](61-static-and-dynamic-proposal.md).

## Execution and authority

- [Act: the tree that implements](act.md)
- [Agentic programs](agentic-programs.md)
- [Separate Boundary authority from adapter configuration and delegation](BOUNDARY-CONCERNS-SPEC.md)
- [Missions: Plan, Spec, Launch](conversation-work.md)
- [Delegation](DELEGATION.md)
- [Durable storage](durable-storage.md)
- [Fan-out, fan-in, custody and residents: how they work today](FAN-OUT.md)
- [Faults and interrupts](faults.md)
- [I/O buckets](io-buckets.md)
- [Content identity: the runtime speaks hashes](os-primitives-and-content-identity.md)
- [Procedures](procedures.md)
- [Research question: an agent runtime on object capabilities](research-question.md)
- [Proposal: the stateless controller](stateless-controller.md)
- [Think → human → Act: implementation assessment](think-human-act-handoff.md)
- [Think: the conversation that proposes](think.md)

## Plans and tools through proposal 52

- [Boundry crossing](20-boundry-crossing.md)
- [Observation passing: author on the way down, pass on the way up](21-observation-passing.md)
- [24 — The room: proposal](24-the-room-proposal.md)
- [The room: authority derived from state and proposal](24-the-room.md)
- [26 — Agents and facets: proposal](26-agents-and-facets-proposal.md)
- [Agents and facets](26-agents-and-facets.md)
- [A Boundary is a process](27-a-boundary-is-a-process.md)
- [Types, observations, and checks](28-types-observations-checks.md)
- [Actors own their state](29-actors-own-their-state.md)
- [33 — Conversation workflows through interpreter procedures](33-procedure-adapter-extraction-proposal.md)
- [38 — Think: the first continuation procedure](38-think-procedure-proposal.md)
- [39 — Unified think: model as a parameter, not a fork](39-unified-think-procedure-proposal.md)
- [43 — The kernel step: observations only, exec'd kernels, claim-then-spawn](43-kernel-step-proposal.md)
- [45 — Boundaries, pipes and frames](45-address-spaces-threads-slots-proposal.md)
- [46 — The kernel is entered on traps](46-kernel-entered-on-traps-proposal.md)
- [47 — One sandbox path for Codex and Claude](47-one-provider-sandbox-proposal.md)
- [48 — SQL schemas](48-sql-schemas-proposal.md)
- [49 — Long-lived processes behind adapters](49-services-behind-adapters-proposal.md)
- [50 — The kernel keeps isolation; the procedure picks its write policy](50-write-policies-proposal.md)
- [51 — Conventions the kernel still knows](51-kernel-conventions-proposal.md)
- [52 — The kernel provisions; skyra-spawn controls; the apprentice means](52-kernel-provisions-apprentice-spawns-proposal.md)

## Tree machine and reconstruction research

- [53 — Capabilities, information flow, and need-to-know](53-capabilities-and-information-flow-proposal.md)
- [54 — One tool per model: an experiment in structural composability](54-one-tool-per-model-experiment-proposal.md)
- [55 — One tool trees: the invariant](55-one-tool-trees-invariant-proposal.md)
- [56 — The tree machine](56-tree-machine-proposal.md)
- [57 — Act creation and returns](57-act-creation-and-returns-proposal.md)
- [58 — The type and transition machine](58-type-and-transition-machine-proposal.md)
- [59 — Deciding by tally](59-tally-proposal.md)
- [60 — Effect classes: what an instruction does sets how sure the tally must be](60-effect-classes-proposal.md)
- [61 — Definition and instantiation](61-static-and-dynamic-proposal.md)
- [62 — Amendment to 61: citation, and equivalence that is learned](62-citation-and-learned-equivalence-proposal.md)
- [63 — Amendment to 61 and 62: evidence counts where it was cast](63-evidence-and-replay-proposal.md)
- [64 — Two primitives: dependence assumed, removed by trial](64-dependence-and-trial-proposal.md)
- [65 — Amendment to 64: every introduction is from an elimination](65-eliminate-before-introduce-proposal.md)
- [66 — Amendment to 64: expectation is the system's](66-expectation-is-the-systems-proposal.md)
- [67 — Amendment to 65: substitute first, assert after giving up](67-substitute-then-assert-proposal.md)

## Early design notes

- [Where the step boundary falls](thoughts/01-where-the-step-boundary-falls.md)
- [Custody and the stamp](thoughts/02-custody-and-the-stamp.md)
- [What the stamp proves](thoughts/03-what-the-stamp-proves.md)
- [The three phases of an instance](thoughts/04-the-three-phases.md)
- [The release is a handle](thoughts/05-the-release-is-a-handle.md)
- [The release is the Boundary](thoughts/06-the-release-is-the-boundary.md)
- [The sandbox is rendered from the Boundary](thoughts/07-the-sandbox-is-rendered-from-the-boundary.md)
- [Leaves](thoughts/08-leaves.md)
- [Leaf as a capability, or invoke/return as a state?](thoughts/09-leaf-as-capability-vs-state.md)
- [The Move is the state of a computation](thoughts/10-the-move-is-the-state.md)
- [The Potential](thoughts/11-the-potential.md)
- [Stateless adapters, stateful actors](thoughts/12-stateless-adapters-stateful-actors.md)
- [Dependencies](thoughts/13-dependencies.md)

## Historical indexes

- [Next: capability](capability-index.md)
- [Design: the stateless controller](controller-design-index.md)
- [Proposals: every change the new design asks for](proposal-register.md)
