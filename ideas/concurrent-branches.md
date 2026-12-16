# Concurrent branches

Decision · 2026-12-15 · Builds on [directory descriptors](directory-descriptors.md) and [linear-cost runs](linear-cost-runs.md)

Branches of a cactus stack and spawned processes run at the same time. The
time goes to external work, such as model calls, builds and tests, so
concurrency means several effects in flight at once.

## Status

Implemented in the [scheduler](../system/kernel/run/schedule.go) and
[shell](../system/kernel/shell/shell.go). Routes require a mode. A host can
lower the program caps. A parked intent keeps its write region and releases
its worker slot. Held reads that race a write get a conservative warning.
See the [branch tests](../system/kernel/run/branches_test.go).

## The agent chooses, the program allows

The image chooses how to invoke a node. In Starlark, `call(node, input)`
blocks the caller. A successful `h = start(node, input)` returns an integer
handle at once and `join(h)` waits for it. When the kernel refuses a start,
the caller can check `type(h) != "int"`, inspect `h.error`, join a sibling
and retry without losing its evaluation.

Each route in the program declares which modes it permits: sync, async or
both. This replaces the fixed `Wait` flag on
[`node.Invocation`](../system/kernel/node/node.go). The core rejects a
requested mode the route doesn't permit, as it already does for an
unrouted target or a mismatched input.

## One owner, many workers

The shell loop is the only writer of run state and the journal. It ticks
while frames are runnable, commits each intent, then hands the effect to a
worker and moves on. Workers execute and return a response on a channel.
When nothing is runnable and effects are in flight, the loop waits on the
channel.

- Commits stay serialized. A commit is one journal append.
- The core accepts responses in completion order. The journal records that
  order, so replay is deterministic.
- The program caps in-flight effects per kind, such as `model` and `exec`.
  Each cap defaults to 5. File operations are uncapped. The host can lower
  a cap, for example for provider rate limits, but never raise it.
- The caps that apply to a frame are part of the context it is given, so
  the agent can plan within them. An effect over a cap stays queued in the
  core until a slot frees.
- Cancellation reaches the workers. A cancelled effect without a durable
  outcome is unresolved on restart and needs reconciliation, as before.
- The shell tells *in flight* apart from *unresolved*. After recovery,
  every outstanding intent is unresolved. During a live run it is in flight.
  [`Drive`](../system/kernel/shell/shell.go) parks work that needs a human
  decision and continues scheduling unrelated branches.
- An unresolved intent blocks only its frame and the ancestors waiting on
  it. Other branches keep running. Exclusive write regions guarantee they
  can't touch the files the uncertain operation may have changed.

## Exclusive write regions

A write right on a region acts like a lock on it.

**A grant lends the region.** When a frame provisions a child with write
access to a region it holds, the parent can't write there until the child
returns. For a sync call the parent is suspended anyway. For an async call
the parent keeps running, but its writes to the lent region are denied
until it joins the child.

**No two live frames hold overlapping write regions.** Two regions overlap
when either path contains the other, so `src/` overlaps `src/pkg/a.go`,
and `src` doesn't overlap `srcx`. The core tracks live write regions in run
state. When a parent provisions a child through `call`, `start` or
`spawn`, or a frame derives a descriptor with `open`, the core compares
the requested write regions with every live one and refuses an overlap
before the child exists. The check is string matching on resolved paths,
so it is pure and replays identically. The image receives the refusal as
an error and can recover, for example by joining a sibling first. Nothing
waits on a lock, so the kernel never deadlocks.

**Returning releases the region** to the frame that lent it.

**Readers don't conflict with a writer.** Think's read-only workspace
descriptor stays valid while an Act frame writes. The runtime writes by
atomic rename, so a reader sees either the old file or the new one.

## Stale context

A reader can still hold old contents. Every held value read from a file
records its origin: the resolved path and the transaction that read it.
When a write to an overlapping path commits, the core marks each live held
value with that origin as stale.

On the holding frame's next model call, the input cites each stale handle:

```text
$7 is stale: src/pkg/a.go was written by frame 4 at transaction 19
after $7 was read at transaction 12.
```

The notice is derived from committed transitions, so replay reproduces it.
It is reported once per write. The stale value stays readable. The agent
decides whether to read the file again.

## Tests

- Two async siblings requesting overlapping write regions: the second
  provisioning fails, the first proceeds.
- A parent's write to a region lent to a running async child is denied,
  then allowed after `join`.
- Sync and async modes accepted or refused according to the route.
- A slow effect in one branch doesn't delay another runnable branch.
  Use a blocking fake runtime to show it.
- Replay after concurrent completion reproduces the same state, including
  stale notices.
- Recovery with several unresolved intents requires each to be reconciled.
