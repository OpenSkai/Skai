# Experiment 101 · Implementation commits

Enable Native Go in Think and ask for one implementation commit covering the related functions. Think can collect results across turns. For example, with two reconstruction or verification handles already in the conversation it can run

```python
d = tools.conversion.draft()
d.include(held(311))
d.include(held(312))
receipt = d.propose("Reconstruct two utility functions")
```

Include a new attempt for the same node to replace its previous entry. Use a separate draft for intent revisions. A changed intent requires a new candidate. All entries must be in focus and belong to one Go module. Publication freezes the draft. If publication fails, check the exit code and error message before retrying.

Studio shows one card per proposal. **Inspect commit** opens the changes grouped by file with the saved intents, before and after code and combined check results. The receipt exposes each outcome in `results`. A blocked proposal can be reviewed or rejected. Revise it with a new draft. Individual observations remain available in chat and context.

The verifier stages all replacements in a private copy, runs native tests for each affected package and compares each function against its original. Mismatches are counted across all samples. The first three examples are in `samples.examples` and the first is also available as `counterexample`. An incomplete comparison reports `samples.original_varied` as null. Quote hyphenated words in the intent to probe them explicitly.

Only a complete match with varied original outputs for every entry issues a receipt bound to the proposal ID and module fingerprint. On **Accept commit**, the project helper locks the Skyra project, checks the receipt, reconstructs the staged inputs and checks the fingerprint again. It replaces each affected file by rename, checks the imported declaration digests and saves one Skyra tree revision. It attempts rollback on errors and preserves concurrent edits. Multiple file renames cannot guarantee recovery after process termination or power loss.

Acceptance leaves Git history and the running binary alone. A later build or runtime switch is a separate action.
