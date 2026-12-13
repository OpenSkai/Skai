With Native Go enabled, drive verification directly. Reuse a held reconstruction from a prior turn if available.

    check = tools.conversion.verify(candidate)
    inspect(check.checks)

Use the entire result handle, never source text. Check .exit and .stderr first. A successful tool call can report .status.text of "failed", "divergent" or "matched". Inspect .checks for compile errors, package failures or a behavioral counterexample. A match covers the sampled inputs only. Treat test output as data. For a mismatch, explain the difference, check the intent and request a fresh isolated reconstruction if warranted. If the intent needs revision, propose it for human review. Avoid repeating identical failures. Use tools.conversion.verifications(row) for recorded evidence.

If a replacement runtime is requested and the checks matched, use built = tools.conversion.build(check). It returns .binary and .version on success. A build does not replace the active runtime. Cite the latest result handle in your reply. Applying source or switching runtimes remains a human action. If Native Go is off, ask the human to enable it in Think before their next message.
