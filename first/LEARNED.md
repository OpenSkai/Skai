# What survived the stroke

## Evidence

* In [origins](logs/origins.jsonl), occurrences 1 and 4 have identical function, input and output. Another actor produced the same mark. The character in batch 5 retains both gestures after a source disappears. An observed-output index is just a scan ([Store.Observed](store.go)). It needs neither a second database nor memoization.
* A pure save took one journal Sync. One apply path built both live and recovered state across 72 seeded operations. Recovery invoked no code from the deliberately drifting core. Verify reported both mismatches ([TestReplayAndVerify](acceptance/engine_test.go)).
* The killed-process checks expose a hard limit. Before and after invoking the external operation, the files in logs/kill-observe-{before,after}-effect-1.jsonl compare equal. The callback's independent file differed. Replaying an intent would duplicate one real action. An unresolved intent is useful evidence.
* [TestEffectABA](logs/TestEffectABA.jsonl) shows a completed observation followed by rejection. The store can reject every proposed write. It cannot roll back a call that already happened.
* The first integrated Studio run stalled opening the pipe. Reading available chunks until newline fixed it. Two subsequent test runs trapped after saving the drag. LLDB placed the trap in WebKit's Swift completion bridge, where a pending JavaScript predicate could return undefined. Returning an explicit Boolean fixed the harness. The final three launches and the original switch-off suite passed. [Timings and pixel checks](RESULTS.md) separate the saved value from its rendering.

## Judgment

Keep the static tree, observed triple with occurrence and dependencies, ordered durable batch, and revisioned bindings. A core is a restricted implementation of the one-handle contract. A frame is a handle resolving to a prefix within this journal. An effect is a suspended call with a durable start. Undo is another write. The only mutable indexes are derived histories and replies plus in-flight coordination. An actor's view supplies context. It establishes no causal influence.

The draft underspecified simultaneous retries and allowed a stale action to reach an external callback. The reviewer supplied counterexamples before construction. A reservation now spans both turns. Validation brackets the call. The initial state document's separate arrival sync would also have broken the cost target. We give up a durable arrival receipt before pure work. A crash before the first complete batch can leave no trace of that attempt.

Removing mounts, separate processes per core, lazy recipes and a separate provenance store helped. Full recording made recovery simpler and the wire representation surprisingly expensive. The 2,000-mark projection cost more than ten times the median save. I would next measure an incremental projection against this full one while preserving full logged outputs. The data do not justify a cache, a theory of time or a ranking function. No test establishes purity of arbitrary code, true power-loss behavior, fidelity of human context, or responsiveness on a physically operated, heavily populated tablet.
