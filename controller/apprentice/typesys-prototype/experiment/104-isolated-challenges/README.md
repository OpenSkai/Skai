# Experiment 104 · Isolated challenge inputs

Ask Think to challenge a function's saved intent and verify a candidate against the resulting inputs.

```python
suite = tools.conversion.challenge(row)
candidate = tools.conversion.reconstruct(row)
check = tools.conversion.verify(candidate)
```

Check each result's exit status before continuing. Think chooses the node. A separate Act session receives the function signature and saved intent, then returns a JSON array of input strings. It has no access through the runtime to the implementation, candidate, other test inputs or conversation. Its trusted image writes only the array. The generator supplies no expected answers and no test code.

The implementation writer runs independently using the existing reconstruction contract. Either writer can run first. With Native Go enabled, the verifier compares the original and candidate on the baseline, literal probes and saved inputs. Inspect `suite.inputs` or expand the sample coverage on the verification reference. The evidence uses Go-quoted strings for clarity.

A suite is saved under `.skyra/challenges` for the current tree identity, node, signature and intent. Repeating the request reuses it. After changing the intent or signature, request a fresh suite. Existing candidates for the same node revision can be verified again. A newly saved suite invalidates previous verification fingerprints for that contract. Reverify pending batches before acceptance.

The offline regression test supplies a controlled response containing `fixtures/../main.go`. The literal probes alone miss the difference between directory cleaning and splitting a path. Both standalone and batch verification detect it once the suite exists. A live generator may choose different inputs.
