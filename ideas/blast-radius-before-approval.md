# Blast radius before approval

2026-12-13 · Idea for gating behavior changes after runtime 110

Before Think presents a behavior change, can it show exactly what the change
reaches, and can we make that hard to get wrong?

Experiment 107 already binds each allowed difference to the exact input,
output, candidate and intent. Reverification clears allowances. Unexplained
differences block. That part holds. What follows adds weight where a change
reaches further than the function it edits.

## 1. Measure past the function

`compatibility` diffs one function's outputs. The ramifications live in its
callers, and `callers(row)` finds only direct static call sites. An empty
result does not establish absence.

- Compute the transitive callers of each changed node.
- Run package tests for every package in that set, not only the node's own.
- Mark verified evidence on any caller in the set as stale. Its dependency
  changed underneath it.
- Report the result as one summary: cases changed, callers reached, packages
  tested, nodes whose evidence is now stale, and what the static analysis
  could not see.

## 2. Predict, then measure

Before running anything, Think states which callers, tests and nodes it
expects the change to affect. The runtime then computes the actual radius.
The review shows both, with the gap first.

A model that understands a change can predict its effects. "Predicted 2,
actually 5" tells the human more than any self-reported confidence.

## 3. Don't let the proposer grade its own change

Today the same Think that wants the change picks which differences to allow.
The challenger is already independent, so use it:

- An allowed change where the challenger predicted the new behavior is low
  friction.
- An allowed change where the challenger predicted the old behavior is an
  override of independent evidence. It needs its own decision and is flagged
  in the review.

## 4. Friction scales with the radius

| Radius | Path |
| --- | --- |
| Leaf, no callers, no stale evidence | Current 107 flow |
| Crosses a package, or makes evidence stale | Recheck, plus prediction gap shown |
| Crosses a module, or touches the runtime contract | Above, plus a second isolated reviewer |

The second reviewer sees the diff, the radius and the evidence, but not
Think's reasoning, and must reach the same verdict on its own.

## 5. Review order

The human sees, in order:

1. The radius summary.
2. Predicted against actual.
3. Decisions, each with the cases it covers.
4. Individual cases.

Starting at the cases is where reviewers stop reading.

## Runtime swaps

The same gate applies when swapping the runtime. Replay the programs the model
emitted before, serving recorded observations back so differences come from
the runtime rather than a changed workspace. Each replayed program that fails
is a difference. Marking it an expected failure is an `allow_change` with a
decision behind it. The radius is the set of conversations, images and held
values the failure touches.

## First experiment

Take `safe`, which already has an applied intentional change ("Unicode spaces
become ASCII spaces"). Rerun that change through the new flow:

- Have Think predict its radius.
- Compute transitive callers and run their packages' tests.
- Compare the two and show the review in the new order.

Then try a deliberately wide change to a function with many callers, and
check that the heavy path triggers and the gap is visible.
