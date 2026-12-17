# Three phases: spec, tree, execution

> Authority flows down from endorsement, labeled data flows up from the world,
> and the trusted runtime enforces both at each arrow.

```text
                user
                 │ endorses
                 ▼
     tree @ {user, plan}               │ authority
                 │                     ▼ (endorsement, tools)
          ┌──────┴──────┐
          ▼             ▼
      delegate      delegate           ▲ labeled data
          │             │              │ (each arrow adds its executable)
          ▼             ▼
         act           act
          │             │
          ▼             ▼
    ls @ {files}   grep @ {files}      the world

  every arrow: the runtime checks the authority going down
               and computes the label coming up
```

The label grows at each arrow, and each arrow is an executable:

```text
NL @ {user}  ──opus──▶  NL @ {user, opus}  ──grep──▶  NL @ {user, opus, grep}
```

Nothing starts labeled. Even the user's words are made by an arrow:

```text
() @ ∅  ──user──▶  NL @ {user}  ──opus──▶  NL @ {user, opus}  ──▶ ...
```

Date: 2026-11-30
Status: proposed, not implemented. This is the current direction.

Builds on create-spec (`git show c10f617:ideas/create-spec.md`) and
[dependencies as needs](dependencies-as-needs.md). Engine references are to
[76](https://github.com/OpenSkai/Skai/blob/4e60092717a1a61285ea4c836085188187a7b821/controller/apprentice/typesys-prototype/experiment/76-downloads-split/README.md).

## The phases

1. **Spec.** Free back-and-forth with the user that ends in a spec.
   create-spec (`git show c10f617:ideas/create-spec.md`) is the proposed design for this.
2. **Tree.** Build the tree from the spec: a hierarchy of nodes. This is the
   tree's starting structure before anything runs.
3. **Execute.** The phase experiments 65 to 76 have been working on, except
   the tree already exists. Execution starts at the leaves and works back up:
   a node runs once its children have returned.

In 76, one run does phases 2 and 3 together: delegate frames build the tree
while act frames work through it. This splits them apart.

## Names

| Phase | Name | Produces |
| --- | --- | --- |
| Spec | `think` | a spec |
| Tree | `plan` | a tree |
| Execute | `executor` | a result |

- `think` is the agent described in think (`git show c10f617:docs/proposals/think.md`): the
  read-only conversation with the user that produces a spec.
- `plan` is the agent. What it produces is called a tree, not a plan.
  Whether the tree is code or data is decided later.
- `executor` is not a third agent. It's the execution engine, the same one
  `think` and `plan` run on. Execution isn't called `act`: `act` is the name
  for leaf nodes. think (`git show c10f617:docs/proposals/think.md`) uses `act` for all of
  execution, which predates this.

## Nodes

All nodes are the same kind of thing. Some exist when execution starts because
phase 2 made them; others are created during execution. Nothing separates
the two except when they were created.

Structure keeps growing during execution. The tree from phase 2 is a starting
point, not a limit.

## How the tree grows

No new mechanism is needed. A frame that can't do its goal calls `give_up`,
which moves it to its assert phase (`step.py`). From there it can return
`failed`. Its parent receives that as the child's result and can adapt,
usually by delegating something else. That delegation is the growth.

Phase 2 can't know how wide the tree will get. In the Downloads task,
there's one branch per invoice, and which files are invoices isn't known until
something has looked. A node may depend on a need ("which files are invoices")
rather than on a particular sibling. See
[dependencies as needs](dependencies-as-needs.md).

## The tree as a diffable artifact

Phase 2 writes the tree to a file. After the run, rebuild the tree as it
actually ran from the event log: `delegate` events carry `child_spec`,
`return` events carry the result, and `give-up` events mark where a frame
stopped trying. Write both trees in the same format and diff them:

- **There at the start, completed:** the starting structure held.
- **There at the start, failed:** planning was wrong there.
- **Created during the run:** where the structure grew.

No versioning yet. The tree as it ran can be rebuilt after the fact, so
frames don't have to return anything new. If watching the tree change during
a run starts to matter, live versions can be added later in the same format.

The diff is also a measure for the benchmark: besides whether a run finished,
how much of the starting tree survived and where growth happened, compared
across the 3 runs.

## Order

Reproducible builds, the benchmark, and a 3-run baseline still come first.
Those are the yardstick for this too.

After that, build phase 3 first, using a hand-written tree for the benchmark
folder, so that the first experiment changes only one thing. Phase 2 comes
next, and is measured by how its trees diff against the runs. Phase 1 comes
last.

## Still under discussion: delegate nodes come only from planning

Not settled. This changes parts of "How the tree grows" above.

Today k forces decomposition: `frame.py` makes a frame an act frame if it
holds k tools or fewer, and a delegate frame otherwise. With k=1, a frame
holding several tools has to delegate until each child holds one. The model
never chooses to decompose; it runs out of options.

Once decomposition is negotiated between the human and the AI during
planning, k doesn't need to force it. The proposed rule:

- **Delegate nodes are created only during planning.** At run time, a
  delegate node can create act nodes, but not more delegate nodes.
- **Nodes stay one kind.** The only distinction is the act/delegate split
  that already exists. A node's kind comes from where it was created, not
  from how many tools it holds.
- **Fan-out still works.** One act node per invoice is what a delegate
  creates at run time.
- **k bounds act nodes.** It stops forcing decomposition and only limits how
  many tools an act node can hold. Keep k=1, so act nodes don't turn into
  small agent loops.
- **Failure goes back to planning.** If a delegate's act children can't do
  the job, the decomposition was wrong. `failed` goes up to that delegate,
  and the fix is made in planning, with the human.

The cost: delegation the planner missed can't be patched at run time.
Planning has to be able to resume from a failed node, not just start from
scratch. Each trip back to planning goes through the human, so runs will stop
and wait more often.
