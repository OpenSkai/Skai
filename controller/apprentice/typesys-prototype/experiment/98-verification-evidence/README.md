# Experiment 98 · Verification evidence

Plan → Reconstruction has a Blocked tab for Go functions and methods in focus. Think can ask for the first blocker for each responsibility via `tools.conversion.blocked()`, an individual row via `tools.conversion.inspect(row)`, or grouped counts via `tools.conversion.status().blockers`. The eligibility rules are unchanged.

The two help paths use a single versioned guide. Read [the conversion help](help.md) for the new fields. A prior help handle still represents the original observation.

The sample generator starts with 13 ordered edge cases, enumerates 5,456 short strings over four byte values and ends with 65,536 NUL bytes. A completed match covers 5,470 cases. On a mismatch, the counterexample index is zero-based and the compared count includes the failing case. If execution fails without reporting progress, no comparisons are credited. Verification compares the original implementation to the candidate. Intent provenance and review are separate from the outcome. Old evidence retains its original fields.

The deliberately wrong line counter in the reconstruction tests returns zero on every input. It agrees on empty text and diverges on the next input, one LF. A separate Think probe checks the actual attributes returned for a search hit.
