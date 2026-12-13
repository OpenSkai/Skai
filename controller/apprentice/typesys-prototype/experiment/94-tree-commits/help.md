## Propose one tree commit in chat

For a batch, use a local draft. Verify each row against its path, signature and evidence first. Example with two verified rows from the same imported tree revision

    draft = tools.conversion.draft()
    draft.set_intent(node_a, "Load a saved project and validate its identities.")
    draft.set_intent(node_b, "Save the project only if the base still matches.")
    proposal = draft.propose("Clarify project persistence")

Drafts persist between programs. Setting the same node replaces its draft text. Publishing once returns a receipt with .id, .status (pending), .count, .added and .revised on success. Check .exit and .stderr for errors. This publishes a review card immediately. Only the human can accept or reject the whole batch. Decisions arrive with a subsequent model update. Continue independent work or reply without polling. After acceptance read a fresh tree before relying on the new intents. On conflict, inspect the changed nodes again and use a new draft. Source code and Git remain unchanged.
