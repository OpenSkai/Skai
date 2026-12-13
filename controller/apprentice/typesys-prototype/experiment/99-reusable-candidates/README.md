# Experiment 99 · Reusable candidates

An Act candidate can be tested again after a Git commit if its project, named branch and node revision still match. Detached checkouts require the same commit. In Think, pass the whole previous candidate or check handle to `tools.conversion.verify`. Studio also reopens the candidate for fresh verification without carrying over an old approval or binary.

`verifications(row)` reports `candidate_reusable` independently of `current`. Generation follows the node. Check and build records also require the same Git commit to be current. Build and apply recheck the exact staged inputs, including fixture contents, even when the commit is unchanged.

The verifier stages regular files under testdata, fixtures and vectors directories throughout the Go module. After compilation it reports package tests and sampled comparisons separately. Both must pass before a build or source edit can proceed.

The Act contract and isolated Go type checker share selected declarations from strings, path/filepath, unicode and slices. The file must already import each package with its default name. Workspace helpers and filesystem operations such as filepath.Glob remain unavailable. Methods and more complex function signatures are outside this experiment.

In **Plan → Reconstruction → Blocked**, expand **Compiler details**. Think can group rows by `ineligible_reason` and read the optional `diagnostic` for the original compiler message.
