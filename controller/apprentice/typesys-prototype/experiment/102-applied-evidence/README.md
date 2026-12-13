# Experiment 102 · Applied evidence

Ask Think to refresh `tools.conversion.status()` after accepting an implementation commit. The project summary counts nodes, so a verified implementation that has been applied contributes once to `matched` and once to `applied`. The counts overlap. `legacy_matches` identifies reusable older matches that lack variation evidence and have no current match, divergence or inconclusive verdict. Reverify those candidates to establish current coverage.

`summary.reconstructed` counts each node in focus once if it has a generated candidate for its current revision on this branch. Applying a candidate can change the revision, moving the generation record into history while the new revision counts as applied and matched.

Inspect `tools.conversion.verifications(row).records` for the history of a node. The original comparison keeps its original revision. The acceptance adds an `apply` record with outcome `applied`, both node revisions, the resulting tree revision, candidate SHA-256 and the combined verification fingerprint. For batches, `commit_id` links the result to the approved Skyra proposal. The project manifest stores the decision and applied revisions together. Reading history merges these records with individual conversion events without writing files.

Runtime 101 saved no acceptance timestamp or resulting node revisions. Where the saved implementation digest, intent and reconstructed prior revision agree with the accepted proposal, 102 recovers the link from the saved tree and the completed comparison count from the review. The original acceptance time is unknown and omitted. Recovery never promotes a standalone legacy match.

An inactive record includes `inactive_reason`. Verification can run against uncommitted files. Git HEAD identifies the checkout base. A branch, node revision or HEAD change can make a result historical. Accepting a Skyra commit does not advance Git HEAD. An applied match records the comparison against the previous implementation. A native build still requires its own checked input fingerprint.
