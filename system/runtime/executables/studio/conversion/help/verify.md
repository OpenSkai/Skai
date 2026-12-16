For a saved intent and an eligible row, use independent isolated Act sessions.

    suite = tools.conversion.challenge(row)
    candidate = tools.conversion.reconstruct(row)
    check = tools.conversion.verify(candidate)
    inspect(check.checks)

Check .exit and .stderr after each operation. The challenger sees the signature and intent and predicts typed results or unsure. The writer receives the contract and allowed interfaces. They cannot see each other's work. A saved suite is scoped to node, signature and intent.

Verification requires runtime.native_go. Use a whole candidate handle. Check .status for matched, divergent, failed or inconclusive. Inspect .samples.compared, .mismatches, .original_varied, .examples, .agreement_counts and .challenge_results. Pair names indicate who agrees. An original with constant output is inconclusive. A sampled match is limited evidence. Predictions never approve a change.

Use tools.conversion.build(check) only for a requested build from a current match. A build returns .binary and .version. The human controls runtime switching and source acceptance. Use tools.conversion.help("draft") to propose implementation changes.
