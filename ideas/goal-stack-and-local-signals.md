# Goal stacks and local signals between frames

Two ideas from experiment 72, run 2. Neither is built, and they are not proposed
for the current run: its result is the baseline they would be measured against.
The run's numbers are in the
[experiment README](https://github.com/skyraOS/skyra/blob/4e60092717a1a61285ea4c836085188187a7b821/controller/apprentice/typesys-prototype/experiment/72-downloads-decomposition/README.md).

## What run 2 showed

- **Goals were lost going down.** Under substitution, each child goal was text
  copied from its parent's: "Likely projects or activities" → "Likely projects"
  → "Identify relevant evidence". After frame 1, no child held the root goal
  ("summarize… cite supporting files, distinguish observations from guesses,
  say what remains unclear") or two of the three `requested_output` items.
- **Context was copied, not carried.** Every child received the seven
  constraints, wrapped in one more array per level (five levels deep by frame
  10). A constraint, "Identify relevant evidence you could not inspect.",
  became the goal of frames 5, 11 and 14.
- **No frame knew about its siblings.** Frame 3 split the work into "projects"
  and "activities". Both branches needed the same inventory, and their leaves,
  9 and 13, made 30 identical calls. Frame 13 had been given page 1 of the root
  listing by child 11, and listed it again.
- **Nine delegate frames forwarded work.** Frames 1–8 and 10 spent about 20
  requests restating a goal and then slept.

## Idea 1: the context window as a stack frame

A frame carries the **goal stack**: the root goal and its context at the
bottom, its own focused goal on top. Each delegation pushes one entry. Up to
depth `k`, a child sees its ancestors' entries; `k` is the dial between today's
blindness (`k=0`) and the full stack.

- **The top is the task. The rest is why.** A partial view keeps the child
  focused. The risk of a full stack is that every leaf answers the root
  question. The prompt marks the entries below the top as context only.
- **Each entry records the split, not just the goal.** Frame 3's entry reads
  "projects / activities", so each branch knows the other exists. This is what
  lets a stack help with duplicates, which came from cousins, not ancestors.
- **Narrowing becomes checkable.** A child goal that is not narrower than the
  top of the stack is refused. That removes the restated delegations.
- **Returns skip pass-through frames.** A frame that only re-delegates is a
  tail call ([45](../docs/proposals/45-address-spaces-threads-slots-proposal.md)
  D8). A return goes up to the nearest frame waiting on more than one child,
  which is a join point and must combine its branches. In run 2 that is
  7 → 3 → root, three hops instead of eight.
- **The root receives a stack trace and a result.** The chain of goals the
  result passed through is its citation chain, the "chain, like a stack trace"
  of [28](../docs/proposals/28-types-observations-checks.md).

The stack is goals and splits, not arrivals, so it stays small: a few hundred
bytes per entry, against frame 9's 130KB of held arrivals.

## Idea 2: local signals, as between cells

A cell does not see its tissue. It reads local signals: how crowded its
neighbourhood is, and electrical coupling with its neighbours through gap
junctions, which lets a group act as a unit. Frames can work the same way, with
no frame holding a view of the whole tree.

- **Crowding.** A frame reads how many live frames hold observations of this
  type in this region. A high reading discourages splitting further and favours
  handing off (contact inhibition). Frame 13 would have read that one other
  frame was already paging `<root>`.
- **Coupling.** Frames whose observations have the same type are joined
  directly, so one's arrivals reach the other without a round trip through a
  common ancestor. Frames 9 and 13 match on their first call.

The two ideas cover different neighbours. The stack says who is above a frame;
the signals say who is beside it.

## Two levels of duplicate

1. **Exact.** The same argv against a read-only, frozen snapshot. A result
   keyed by its hash removes this with no types. This is change 1 in the
   experiment README and does not need to wait.
2. **Same kind.** Different calls that gather the same data: both branches
   inventorying the root through different paths. Recognizing this needs a type
   for the observation. Signals need types.

A directory listing, typed by path and page, is a first type small enough to
start with. It would have caught run 2's largest cost.

## Testing it

Use the same snapshot, spec, model and provider as run 2, and change one thing
at a time:

1. `k` = 0, 1 and all, with split-recording stack entries.
2. Coupling on and off, after listings have a type.

Measure duplicate calls, restated delegations, requests before the root holds
an answer, and whether leaves stay inside their goal. The run replay page shows
most of these per frame.

## Extension: branch-local tool bounds and linear goal visibility

Discussion extension, 2026-11-24. Not implemented. This revises the visibility
and return proposal above: branch points delimit the carried goals, rather than
an arbitrary ancestor-depth setting. Here `k` means the act tool bound, as in
the experiments; it is separate from the visibility dial called `k` above.

### Each node tracks its own act bound

Each node starts with `k = 1`. If a node branches into three children, that
branching node now has `k = 3`. Children track their own bounds, starting at
one; they do not inherit the parent's increased bound.

A branching node can become an act node when it holds `k` or fewer tool types.
For example, a node holding three tool types can delegate three branches and
then qualify to act with those tools itself. Increasing `k` changes whether
the node may act; it does not grant any additional tools. Tool authority still
comes from the tools passed to the node.

The exact counting rule for successive branching decisions remains to be
specified: whether the count is cumulative, currently live children, or the
width of a particular split. The agreed example is a three-child split giving
the branching node a bound of three.

### Linear chains carry goals up to the nearest branch or root

A node in a linear decomposition sees its own goal and the preceding goals
along that linear segment, stopping at the nearest branch point or root.
It does not automatically see sibling goals, sibling arrivals, or goals above
that boundary. Explicitly passed context remains available as before.

For example:

```text
Root
  Branch B
    A → C → D
    E → F
```

`D` sees the goals of `A`, `C`, and `D`; `F` sees the goals of `E` and `F`.
The current goal is the task, and the preceding goals explain the local
decomposition. This retains isolation between the two branches without losing
the purpose of each linear chain.

### Results return to branch points or the root

When a linear segment finishes, its result returns directly to the nearest
branch point or root. In the example, both `D` and `F` return to `B`. `B` judges
and combines the branch results, can act itself if its tool count permits,
and eventually returns toward the next branch point or root.

There is no proposed judgment pass through a separate focus stack. Linear
forwarding nodes are skipped on return. An implementation must distinguish
that forwarding from a node retaining unfinished work after its child returns;
the continuation semantics for that case remain to be specified.

### Relation to act procedures

The companion idea is to let act nodes write Starlark procedures using a Skyra
library to invoke their authorized tools. Existing substitution/assertion
declarations supply bindings to the program. A procedure can loop over pages
or files, and its execution returns an arrival for the act model to judge.
Individual tool invocations remain recorded. Delegate nodes do not gain this
computation facility.

The branch-local bound replaces the earlier suggestion of a fixed `k = 3`.
The procedures, dynamic bound, and linear visibility are separate experimental
changes; their combined benefit has not been demonstrated. Useful observations
include whether branches perform distinct work, whether nodes act after
branching, whether linear goals stay relevant, and whether results reach their
branch point with enough evidence to judge them. In particular, inspect for
branches created only to raise `k`.

## Later: variable reuse across steps

Noted 2026-11-25, not pursued yet. In experiment 73's round 2, some steps
named vars declared in earlier steps instead of declaring them again: once
`$5` held `cat` and `$3` the directory, Opus wrote `$8 := $4.stdout[2]` and
`final: act: $5 $3+$8`, binding only what changed. Opus did this in 2 of 27 act
steps fresh and 5 of 33 resumed, where it saw its own earlier replies; Sol
never did. 67's checker already allows it, and provenance holds: `$5` still
traces to `$1[3].name`.

A step that keeps its bindings and changes one is a loop body, which ties this
to act programs and to `remember` in
[procedures](../docs/proposals/procedures.md). Worth shaping later: measure it
(`tally2.py` counts it), try showing held bindings in the frame, and test
whether a session encourages it.
