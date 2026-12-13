# Experiment 106 · Decisions with evidence

Think can investigate a behavior question before proposing an intent or implementation commit. The human reviews one batch. Acceptance saves its records and cited observations in the Skyra project history. It makes no Git commit.

All four operations take a tree row or ID in the current focus. They require the tree read grants and work with Native Go off.

- `tools.conversion.callers(row)` finds direct Go call sites.
- `tools.conversion.dependencies(row)` lists calls in the declaration, including builtins and conversions.
- `tools.conversion.tests(row)` finds test-file references and same-package helper chains. No tests run.
- `tools.conversion.history(row)` lists accepted node changes, decision summaries and up to 20 Git subjects for the file.

Check `.limitations` and `.skipped`. The Go parser sees build variants and cannot resolve all receivers, imports or dynamic dispatch. An empty result does not establish absence. Git subjects can concern unrelated functions.

## Review

Given a selected row and a proposed intent, Think can attach multiple decisions per draft.

```python
calls = tools.conversion.callers(row)
tests = tools.conversion.tests(row)
d = tools.conversion.draft()
d.set_intent(row, revised_intent)
d.decision(
    question="How should empty input behave?",
    alternatives=["Keep empty", "Reject"],
    recommendation="Keep empty",
    reasoning="The renderer passes empty labels through. No test establishes a rejection rule.",
    evidence=[calls, tests],
    confidence="medium",
    node=row,
)
receipt = d.propose("Clarify empty labels")
```

Omit node for a shared decision. For an implementation draft use `d.include(check)` and cite the verification result. Only cite whole tool results suitable for persistence. Each citation stores its full snapshot alongside the original conversation reference. The proposal digest covers these records, including during rechecks. Existing drafts can omit them.

Inspect citations in the review or reopen them from the accepted node in Plan. Asking Think to reconsider appends an unsent question. The writer and challenger continue to receive their isolated contracts without review notes.
