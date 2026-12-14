Investigate before proposing one commit. Use a row from tools.project(). A draft persists across programs. Check each result's .exit and .stderr.

    d = tools.conversion.draft()
    d.set_intent(row, revised_intent)
    suite = d.challenge(row)
    candidate = d.reconstruct(row)
    check = d.verify(row)
    diff = d.compatibility(row)

Omit set_intent to use the current intent. To reuse an existing candidate against a current intent start with d.include(held(...)), then d.challenge(row) and d.verify(row). The isolated writer and challenger see the proposed contract independently. Native Go must be enabled for verification and publication. Inspect diff.preserved, diff.changed, check.samples and check.checks. A difference is never automatically authorized. Investigate each case and relevant callers, dependencies, history and tests. Use a decision only for cases its evidence explains.

    why = d.decision("Which spaces should change?", ["Normalize","Drop"], "Normalize", rationale, [check, callers], "high", node=row)
    d.allow_change(diff.changed[0], why)
    receipt = d.propose("Normalize spacing")

Repeat allow_change for each intended difference. Each case is bound to this candidate, node, intent and exact comparison. Reverification clears allowances. Fix unexpected differences before proposing. Repeat per node in the same Go module. One human approval applies intent, code and evidence together. A fully explained behavior change has status intentional, distinct from matched. Incomplete checks, failed package tests, constant original output and unexplained differences block approval. Ordinary intent-only and implementation-only drafts still work.
