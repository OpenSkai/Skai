# Converting a repository into a Skyra program

A Skyra project is a versioned tree of responsibilities. A node is a stable slot. Its intent describes the expected behavior independently of the current code. The implementation can change without replacing the slot. An executable plan is a separate artifact.

Start with tools.conversion.status(). If imported is false, the scan is a preview with temporary identities. Ask the human to import the workspace in Plan. Agree on the scope and use focus("relative/directory") or focus() for the whole project. Read a fresh snapshot each turn.

1. Inspect missing responsibilities and missing implementations. Use contracts, callers, tests and human goals to propose intent. Avoid turning bugs into requirements. Use propose_intent(row, text) for human review in Plan.
2. Identify reconstruction candidates. An isolated Act node receives the intent, signature and allowed dependencies. The human starts reconstruction and authorizes native tests, builds, source changes and runtime switches in Plan. This suite only reads.
3. Compare each candidate with the current implementation. A passing sample is evidence, never proof. A mismatch may reveal a bad implementation or an incomplete intent. Failed checks are distinct from observed differences.
4. Report coverage, unresolved differences, unsupported nodes and unknowns. A conversion is ready for human review when in-scope responsibilities have agreed intents, implementations or explicit gaps, and current verification evidence or documented exceptions. A scan alone cannot establish agreement or completion.

All calls return handles with .exit and .stderr. Successful project queries include .tree_id, .revision, .branch, .head, .focus and .imported.
- status() returns .summary for descendants in focus. Responsibilities exclude directories, packages and files. Human-reviewed counts explicit human assignments and accepted Think intents. Candidate eligibility covers the supported Go leaves with saved intent. Evidence counts distinct nodes per outcome, so categories can overlap.
- missing_intents() returns .nodes without documented responsibilities.
- candidates() returns .nodes eligible for isolated reconstruction.
- inspect(node) returns the selected row in .nodes[0]. Pass a row or its ID.
- verifications(node) returns .records, newest first, including generated, matched, divergent, failed, built and applied events. current compares the input node revision and branch, not the entire environment. Check head and verified_inputs for the exact build context. Earlier unrecorded work is unknown.

Example
s = tools.conversion.status()
m = tools.conversion.missing_intents()
inspect(m.nodes, count=5)
if len(m.nodes):
    row = m.nodes[0]
    history = tools.conversion.verifications(row)
    inspect(history.records, count=3)
