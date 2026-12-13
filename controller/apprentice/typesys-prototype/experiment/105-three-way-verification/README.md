# Experiment 105 · Three-way verification

Ask Think to challenge the saved intent and verify the existing candidate again.

```python
suite = tools.conversion.challenge(row)
check = tools.conversion.verify(candidate)
inspect(check.samples.agreement_counts)
inspect(check.samples.challenge_results)
```

The isolated challenger predicts a boolean, integer or string of the declared return type for each input. An ambiguous case can carry `unsure: true` instead. New suites start from the signature and intent alone. For an input-only suite from runtime 104, requesting a challenge again supplies those exact inputs as well. Neither writer sees the other's response. No expected value comes from executing either implementation.

The verifier compares full values before formatting any examples. Every new counterexample has a source of `base`, `probe` or `challenge`. The first three original-to-candidate differences appear in `samples.examples`. All completed prediction comparisons appear in `samples.challenge_results`, including when the two implementations agree.

| Agreement | What to review |
| --- | --- |
| `all_agree` | Both implementations gave the predicted result. |
| `original_candidate` | Check the prediction and the wording of the intent. |
| `candidate_challenger` | Check whether the original behavior needs to be stated explicitly. |
| `original_challenger` | Check the candidate against the specified behavior. |
| `all_differ` | Review all three results. |
| `unsure` | The challenger declined to predict a result. |

A challenger prediction is advisory. The original and candidate still have to agree on every sample for a match. The existing output variation and package test requirements still apply. An expectation change updates the suite fingerprint and requires fresh verification. Previously saved evidence remains available in history.

Implementation lives in the shared reconstruction verifier and challenge tool. Regression tests cover all six outcomes, validation of typed predictions, upgrading saved inputs, sources, and batch comparisons.
