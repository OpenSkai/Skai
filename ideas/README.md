# Skyra design questions

## After runtime 110

- [Studio on the kernel](studio-on-the-kernel.md) — What did the fresh start cut, and what does Studio keep?
- [Kernel, image and runtime](kernel-image-runtime.md) — Who grants capabilities, and how can Think delegate work that requires human approval?
- [Durability](durability-was-lost-during-experiments.md) — What must the journal record before a tool changes the workspace?
- [Blast radius](blast-radius-before-approval.md) — Which callers need new evidence when behavior changes?
- [Reconstruction sandbox](expanding-the-reconstruction-sandbox.md) — How should verification represent multiple arguments and receiver state?
- [Three phases](three-phases.md) — How do endorsement and data provenance travel through a plan?
- [Dependencies as needs](dependencies-as-needs.md) — Can a plan describe what each step needs without fixing its execution order?

## Earlier proposals

These notes describe earlier versions of Skyra. Some examples use retired tools.

- **Planning and delegation.** [Create a specification](create-spec.md), [delegate a goal](delegate-procedure-spec.md), [coordinate local signals](goal-stack-and-local-signals.md) and [pursue a goal over time](pursue.md).
- **Tool interfaces.** [Tool improvements](agent-tool-improvements.md), [one dispatch tool](one-tool.md) and [novelty by type](novelty-by-type.md).
- **Lifecycle and history.** [Boot and setup](boot-as-genesis-then-setup.md) and [storage compression](forgetting.md).

The [earlier ideas directory](https://github.com/skyraOS/skyra/tree/3889f9ec6305c90dd2346bfc1e2e03b05f84a1c5/ideas) preserves the original desktop attachments, design studies, check reports and writing drafts.
