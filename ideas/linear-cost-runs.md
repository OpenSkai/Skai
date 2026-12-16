# Linear-cost runs

Decision · 2026-12-15 · Comes before [concurrent branches](concurrent-branches.md)
and [composite tools as programs](composite-tools-as-programs.md)

A run's cost should grow with the work done, not with the square of it.
Today two costs are quadratic, and they stack.

## Why

**Every suspension replays the whole frame.** The Studio evaluator lives
for one `Resume` call
([interpreter](../system/host/studio/interpreter.go)). When the image asks
for external work, the evaluator panics to unwind and the Go stack is
discarded. The next `Resume` runs the image from the top, answering earlier
requests from the frame's history until it reaches the new one. Only the
external answers are reused. All of the agent's Starlark computation, such
as finds, inspections and derived values, runs again. A frame with N
requests executes about N²/2 request replays. Every concurrent branch pays
this separately.

**Every step copies and hashes the entire run.** `Step` deep-copies the
`Run` through a JSON round trip, several times per transition, and hashes
the whole state for the record's `StateDigest`
([run](../system/kernel/run/run.go)). The run holds every frame's history
and every conversation's full context, so each step costs time in
proportion to everything that has happened so far.

Recovery pays both again, because replay steps through every record from
the start of the journal.

## 1. Live evaluators as a cache

Each frame's evaluator runs in its own goroutine. When the image requests
external work, the evaluator blocks on a channel instead of unwinding.
When the response is committed, the evaluator continues from where it
stopped. Live cost per request is constant.

`Machine` holds live evaluators in a cache keyed by frame and history
position. The cache is not run state, and the core's results must not
depend on it:

- On a hit, the machine continues the live evaluator.
- On a miss, after recovery or when the history doesn't match, it rebuilds
  the evaluator from the pinned source and the frame's history, as today.
  It then keeps the rebuilt evaluator live.
- A cancelled, returned or mismatched frame's evaluator is stopped and
  evicted. Evaluators never outlive the run.

A rebuild happens once per frame on recovery, not once per step.

## 2. History out of the run state

Frame histories and conversation context only grow, and the journal
already holds them.

- Run state keeps, per frame, the history length and a running hash of
  it. The exchanges themselves are read from the journal, or from an
  append-only store the shell maintains beside it, when a rebuild or a
  fresh provider session needs them.
- `StateDigest` becomes a hash chain:
  `H(previous digest, event, state change)`. Replay checks the chain
  record by record.
- Run state uses per-frame copy-on-write in place of the whole-run JSON
  round trip. A step copies only the frames and tables it changes.

The journal format version increases. Replay compatibility with earlier
system journals isn't required.

## 3. Checkpoints

Later, not in this phase. Periodic state snapshots in the journal let
recovery start from the latest one. Evaluators still rebuild from their
frame's history.

## Tests

- **Cache equivalence.** Run the same scripted runs with the evaluator
  cache enabled and disabled. Every record's digest and the final state
  must be identical. Include cancellation, mismatch and recovery partway
  through a run.
- **Linear live cost.** A frame making N requests executes its image once.
  Count evaluator starts and executed Starlark steps for N = 10, 100 and
  1,000.
- **Linear step cost.** Bytes copied and hashed per step stay flat as the
  history grows. Benchmark at 10, 100 and 1,000 exchanges and report the
  numbers.
- **Recovery.** A recovered run rebuilds each live frame once and then
  continues on the live path.
- **Tamper detection.** Altering any record, including an earlier history
  exchange, breaks the hash chain at that record.
