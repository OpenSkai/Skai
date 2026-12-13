# Experiment 107 · Behavior revisions

A Think draft can test a proposed intent and implementation together. The human reviews one Skyra commit. Existing intent-only drafts and exact-match implementation batches still work.

## Think workflow

Start from a function row in `tools.tree().nodes`. Investigate callers, dependencies, tests and history. The draft survives separate programs.

```python
d = tools.conversion.draft()
d.set_intent(row, revised_intent)
suite = d.challenge(row)
candidate = d.reconstruct(row)
check = d.verify(row)
diff = d.compatibility(row)
```

Check each result's exit and stderr. The challenger and writer work independently. Draft verification and publication require Native Go. Compatibility returns the latest held verification without running code again. Inspect its changed cases, preserved count, samples and checks. A failed or incomplete check cannot establish preservation.

For an already approved intent, omit set_intent. To reuse a reconstruction from the current node revision start with `d.include(check)`, then use challenge and verify on the tree row. A previous blocked proposal remains immutable.

After investigating a specific difference, associate it with a decision in the same draft.

```python
why = d.decision(
    question="What should a space separator occupy?",
    alternatives=["Remove it", "Draw one space"],
    recommendation="Draw one space",
    reasoning=rationale,
    evidence=[callers, check],
    confidence="high",
    node=row,
)
d.allow_change(diff.changed[0], why)
```

Repeat for each difference covered by that decision. Resolve unexpected changes before publishing. Editing the intent, replacing the candidate or running draft verification again invalidates prior case selections. Repeat for related functions within one Go module and publish once with `d.propose(message)`.

## Review and acceptance

The final batch stages all code together and reruns checks. The runtime binds decisions to the node revision, proposed intent, candidate, challenge suite, sample position and exact input and outputs. Long previews are abbreviated, while comparison keys cover full values. Existing challenge inputs and prior intent probes also run when revising the intent.

A complete, varied comparison with zero differences is matched. A changed result can be intentional only after all differences are accounted for and compilation, package tests and the full comparison succeed. Challenger agreement is evidence. The human judges whether the reasoning supports each change.

Acceptance checks the staged inputs and saves the proposed intents, implementation revisions, decision records and compatibility results together. Applied intentional changes count as applied without claiming a match against the prior code. A draft suite is cached separately and becomes active through the accepted commit. Rejecting a proposal leaves the live intent and code unchanged.
