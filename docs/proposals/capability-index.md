# Next: capability

Where the controller goes after the prototype. What is built is described in
the [controller README](https://github.com/skyraOS/skyra/blob/a8ae07665047f01fa68f711bc1ba9974b398f62a/controller/README.md) and the
[summary](https://github.com/skyraOS/skyra/blob/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs/summary.md); what is here is still open. Documents that were
retired, or fully built, were removed on 2026-09-30 and 2026-10-28 and are in
git history. The procedures design (was 32) moved to
[`docs/proposals/procedures.md`](procedures.md).

Each document says whether its open work is **in the proposal**
([`proposal/`](proposal-register.md), the tracked list of changes and what each
became) or **not in the proposal**.

## In the proposal

1. **[`24-the-room.md`](24-the-room.md)**: authority derived from state and
   proposal. A Boundary is an execution context, shared by every call unless
   narrowed, committed and handed over by hash. The room is the root; faults
   climb to whoever can grant. Built in part.
2. **[`26-agents-and-facets.md`](26-agents-and-facets.md)**: an agent is a
   Boundary, a facet is a group of contracts over it, reach holds facets. The
   room's `system.narrow` is built; facets and `system.register` are not.
3. **[`23-desktop-app.md`](https://github.com/skyraOS/skyra/blob/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs/next/23-desktop-app.md)**: `Skyra.app`, the user's entry
   point. Cuts 1 and 2 built; cut 3 waits on faults that climb to the human.
4. **[`think.md`](think.md)** and **[`act.md`](act.md)**: the think/act split.
   Think is a read-only conversation whose compaction writes a spec and its
   contract proposal; act is write-only, one function per LLM invocation, under
   a limit of k continuations per node. Proposed.
## Not in the proposal

5. **[`27-a-boundary-is-a-process.md`](27-a-boundary-is-a-process.md)**: a
   Boundary is our process; OS processes are its workers. Near and far invokes,
   the creator supervises, one stdin envelope for every program.
6. **[`28-types-observations-checks.md`](28-types-observations-checks.md)**:
   types are contracts, observations are values. The parent owns the check on
   its children, written in Starlark at a novelty interrupt and kept; the log
   is the test suite; agent-written tools as Starlark.
7. **[`29-actors-own-their-state.md`](29-actors-own-their-state.md)**: the
   runtime owns control flow, an actor owns its state. The kernel provisions
   where an actor's state and methods live, in no Boundary; a novelty interrupt
   shows three interfaces. The Codex adapter as the example.
8. **[`21-observation-passing.md`](21-observation-passing.md)**: observations
    travel by hash; continuations pass their children's observations up instead
    of authoring a replacement.
9. **[`20-boundry-crossing.md`](20-boundry-crossing.md)**: the rule every new
    crossing of the trusted boundary must answer. A standing rule.
10. **[`research-question.md`](research-question.md)**: the question, the
    metrics, the baseline, and the September–December plan.
11. **[`31-the-sky-dreams.md`](https://github.com/skyraOS/skyra/blob/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs/next/31-the-sky-dreams.md)**: the desktop sky as a
    machine hallucination of the tree. Every pixel derived from a record;
    Rest, Work and Dream; replay as the dream. Proposed.
12. **[`33-the-public-boundary.md`](https://github.com/skyraOS/skyra/blob/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs/next/33-the-public-boundary.md)**: the website's
    live mode without a model. A stranger's request is a run under a read-only
    public root; its records come back to replay. Proposed.
13. **[`34-cua-driver-observation.md`](https://github.com/skyraOS/skyra/blob/15fe50c39e2ebda2e353e24cbb2f12c476d67204/docs/next/34-cua-driver-observation.md)**: Cua
    Driver as observation-only desktop tools, with bounded app scope, a private
    adapter/bridge, recorded text and later screenshots. Click is an action;
    input is outside the initial cut. Proposed.
14. **[Penpot integration](https://github.com/skyraOS/skyra/blob/3889f9ec6305c90dd2346bfc1e2e03b05f84a1c5/ideas/design/penpot-integration.md)** (was 35): Penpot
    MCP as a selectable `design` procedure in the normal app: session-bound
    design editing, exported previews, recorded adapter calls and offline replay.
    The original desktop client supported local drafts. Live account validation was pending.
