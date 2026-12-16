Use a draft even for one change. Check a fresh tools.project() row by ID, path and signature. Variables persist across programs.

    d = tools.conversion.draft()
    d.set_intent(row, revised_intent)
    callers = tools.conversion.callers(row)
    why = d.decision(question, alternatives, recommendation, reasoning, [callers], confidence, node=row)
    receipt = d.propose(message)

Alternatives and evidence are nonempty lists. Cite whole tool handles. Full snapshots are saved with the decision. Avoid sensitive or unrelated data. Omit node for a shared decision. Repeat per change. A decision is optional for an ordinary draft.

For an implementation batch use d.include(candidate) or d.include(check) with whole held results, one per node in a single Go module. For an intent and implementation together use tools.conversion.help("compatibility"). Native Go must be enabled for source checks. Publishing freezes the draft. Check receipt.exit, stderr, status and results. Cite the receipt as the review reference. Only the human can accept, reject or recheck. Acceptance updates Skyra and the workspace without creating a Git commit.

Read tools.conversion.pending().proposals before reporting open reviews. Each has ref, id, message, kind, names and status. Blocked reviews cannot be accepted. Superseded reviews stay in history.
