# Experiment 94 · Collaborative tree commits

Import a workspace in Plan. In Think, grant `ls` and `cat` and ask for one tree commit covering related responsibilities. The conversion help describes the draft API. For example, given two verified rows from the same project revision,

```python
draft = tools.conversion.draft()
draft.set_intent(reader, "Load the saved project and validate its identities.")
draft.set_intent(writer, "Save the project only if its base still matches.")
receipt = draft.propose("Clarify project persistence")
```

A draft lives in the Starlark session. Setting the same node again replaces its proposed text. Publishing crosses the runtime effect boundary once, freezes the draft on success and returns a pending receipt. The chat card streams immediately. Select **Inspect** for the affected paths and each old and proposed intent. **Accept all** and **Reject** work directly in chat while Think runs.

The project helper checks the submitted proposal identity and all affected node revisions against a fresh scan under the project save lock. The project and branch must still match. Unrelated edits survive. Acceptance records the proposal and actual before and after revisions in the same atomic manifest replacement as the new intent bindings. A rejection or conflict records a decision under `.skyra/review-<id>` and leaves the manifest alone. A repeated decision returns the original outcome. No action edits source files or creates a Git commit.

A decision is delivered once at the end of the next live model request in the same conversation. The runtime invalidates its cached project snapshot at that boundary. A decision after the reply waits until the next turn. Completed turns retain the proposal and delivered decisions for replay. The app can reopen a card without asking the model again.
