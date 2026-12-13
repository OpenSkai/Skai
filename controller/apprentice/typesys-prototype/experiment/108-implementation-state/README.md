# Experiment 108 · Implementation state

Think can inspect `tools.conversion.status().implementations` or `tools.conversion.verifications(row).state`. Each row identifies the node, file and function.

| Field | Meaning |
| --- | --- |
| applied | An application on this branch installed the exact declaration digest currently present at this node. |
| verified | Current successful evidence covers that exact digest as the candidate or applied implementation. |
| matched | A candidate matched the current baseline across the sampled inputs. It can have different source from the installed implementation. |
| compatibility | The most recent applicable installation preserved sampled behavior, intentionally changed it, or has unknown compatibility. |
| verification_reason | Why an installed implementation lacks current evidence for its exact source. |

The summary counts nodes once per field. These counts overlap. The preserved and intentional counts describe accepted transitions. A fresh comparison against another candidate leaves the original transition intact. The needs_verification count includes installed code that lacks a current check for its own digest. A change to the intent, challenge suite or Git head can invalidate evidence even when the code remains installed.

## Superseded reviews

An accepted implementation commit covers an earlier proposal when it contains every proposed node at the same starting revision with the same code and resulting intent on the same tree and branch. An accepted superset can cover a smaller proposal. Partial overlap leaves the proposal open. Explicit human decisions take precedence.

The runtime derives the superseded state from accepted commits at review time and on conversation restore. The original proposal remains available through its chat reference. No rejection is written, and the original evidence stays attached to that review.
