# Expanding the reconstruction sandbox

2026-12-13 · Idea for the next experiment after runtime 110

Can we teach the sandbox what a Go call looks like once, then reuse that description for reconstruction, challenges, verification and review?

Today the sandbox accepts a standalone function with one string input and one string, bool or int result. A method adds a second question even when it has no explicit parameters. What state does the receiver bring to the call?

## First experiment — two strings

Start with `and(p, q string) string` in `controller/apprentice/typesys-prototype/tree/refine.go`. It has no dependencies and argument order is visible in the result. Review its imported intent first. Could someone recover the exact parentheses and spacing from the comment alone?

- Read the ordered parameters and result from the Go signature. Both `p, q string` and `p string, q string` describe two inputs. Leave a place for an optional receiver.
- Represent each sample as one ordered argument list. Preserve exact bytes, including invalid UTF-8. Carry the whole call through the challenge, comparison, counterexample, compatibility decision and evidence hash.
- Give the reconstructor and challenger the same signature and intent in separate sessions. Keep the original body private. The challenger predicts a result for each complete call.
- Vary one argument at a time, then add related pairs such as equal values, swapped values, one empty side and both sides empty. Avoid multiplying the entire existing suite by itself.

Try a deliberately reversed candidate. Think should be able to show the exact failing pair, both outputs and the challenger's prediction. Then run a correct candidate through the existing batch review. Confirm that old single-input evidence still replays and cannot be mistaken for a two-input run.

## Then add methods

Start with a value receiver whose fields are simple values. Give both isolated sessions the receiver's type declaration and the method signature and intent. Generate a fresh receiver for each side of each comparison. Hold the arguments fixed while varying the receiver, then reverse that exercise.

For a pointer receiver, decide what counts as observable behavior. Two implementations can return the same result and leave different state behind. Before admitting those methods, work out how to compare post-call state, nil receivers and shared references.

Start in `experiment/92-reconstruction/reconstruct.go` under `Eligibility`. Count which real nodes each new signature would unlock, including any remaining dependency blockers. Use that count to choose between mixed parameter types and value receivers for the next pass.
