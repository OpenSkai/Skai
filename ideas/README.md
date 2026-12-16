# Skyra design questions

## After runtime 110

- [Studio on the kernel](studio-on-the-kernel.md) — What did the fresh start cut, and what does Studio keep?
- [Kernel, image and runtime](kernel-image-runtime.md) — Who grants capabilities, and how can Think delegate work that requires human approval?
- [Durability](durability-was-lost-during-experiments.md) — What must the journal record before a tool changes the workspace?
- [Blast radius](blast-radius-before-approval.md) — Which callers need new evidence when behavior changes?
- [Reconstruction sandbox](expanding-the-reconstruction-sandbox.md) — How should verification represent multiple arguments and receiver state?
- [Three phases](three-phases.md) — How do endorsement and data provenance travel through a plan?
- [Dependencies as needs](dependencies-as-needs.md) — Can a plan describe what each step needs without fixing its execution order?

## Background

- [Grips and invariants](grips-and-invariants.md) — Why Skyra exists.
- [Linear-cost runs](linear-cost-runs.md), [concurrent branches](concurrent-branches.md), [composite tools as programs](composite-tools-as-programs.md), [witnesses](witnesses.md), [directory descriptors](directory-descriptors.md) and the [decision log](seam.md) record how the kernel got its current shape.

Skyra 1's proposals are in git history before `a217d5f`.
