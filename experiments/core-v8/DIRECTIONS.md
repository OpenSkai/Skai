# What the workers were told

Two workers, neither able to see the other's work. Kept so the result can be compared
with the direction as well as with the spec.

## Builder

You are building an isolated architecture experiment, Skai V8, from a written spec.

Workspace: the git worktree /private/tmp/skai-core-294c8a29/v8. Write only in
experiments/core-v8 there, plus a temp directory of your own from mktemp -d. Don't
edit SPEC.md or DIRECTIONS.md, and leave acceptance/ alone and unread: it is the old V7
suite, being replaced separately. Don't look at the sibling worktrees or touch the main
repository. Another worker is writing checks from the same spec; the point is to
compare spec and work.

Read experiments/core-v8/SPEC.md, then the SPEC.md files of core-v6 and core-v7, and
../core-v7/SEAMS.md. The V7 code is in core-v8 as your starting point, without its
projection. Replace what the new shape makes unnecessary instead of wrapping it. Don't
change the older versions.

Prefer clear code to little code. If the honest version is awkward, build it anyway and
write down where it hurt, rather than adding a special case. If the spec contradicts
itself, follow the wording as far as it goes, choose, and report it.

Test at least: every situation in the spec; every statement about losing and undoing;
kills at every step, with and without losing unflushed bytes; exact retries; random
interleavings of several actors with old frames, against a slow, obvious second
implementation; that a restarted process gives the same state; and what a stroke saves
on 10 and on 2,000 items.

The user's own applications run on this machine. Keep tests to about four at a time,
run -race once at the end, keep runs to a few minutes, and leave no processes. Keep
gofmt and go vet clean. Don't commit and don't start other agents.

Write experiments/core-v8/SEAMS.md: short, worst first, with file references. Cover
what the spec left unclear and what you chose, and where the design resisted. Say
plainly where racing or undo gives a result a person would find wrong, with the
smallest example you can find. Finding those is as valuable as the code.

Report: what works, the exact check commands and results, anything unmet or untested, a
verdict on each "it is wrong if" test, line counts against V7, and the worst seams.

## Checker

You are writing independent black-box checks for an architecture experiment, Skai V8,
from its spec alone. Another worker is building it at the same time.

Workspace: the git worktree /private/tmp/skai-core-294c8a29/v8-checks. Write only in
experiments/core-v8/acceptance there, plus a temp directory of your own from mktemp -d.
It holds the V7 suite: revise it in place and delete what no longer applies. Don't edit
SPEC.md or DIRECTIONS.md, look at the sibling worktrees, or touch the main repository.

Read experiments/core-v8/SPEC.md, then the SPEC.md files of core-v6 and core-v7. To stay
blind, open no other file in any core-v* directory except the acceptance suites.

Run as: SKAI_BIN=… SKAI_APPS=… node --test <acceptance dir>. Use only the documented
interface. Name each check after the statement it checks. Give most weight to: every
situation in the spec; your own second implementation of landing, losing and undoing,
compared over random interleavings of several actors holding old frames; following
every thing on a canvas back to all the acts and frames behind it; exact handles,
recomputed from what you read back; that lost acts are kept and refused ones leave
nothing; kills at every step and exact retries; and what a stroke adds to the journal
on 10 and on 2,000 items.

Where the spec allows several readings, accept each and list it in
acceptance/AMBIGUOUS.md, most important first. Where it contradicts itself, say so. Say
plainly where racing or undo gives a result a person would find wrong, with the
smallest example you can find.

You can't run the real build. Check your harness with a small throwaway fake: one
passing path and a few deliberate faults. The user's own applications run on this
machine, so keep to about four cases at a time and under three minutes for the suite,
clean up everything you create, and leave no processes. Don't commit and don't start
other agents.

Report: how to run it, what it covers, what the fake proved, what can't be checked from
outside, and the most important problems in the spec or the idea.

## Second round, to both

The first round is committed. Both of you found the same faults in the spec, without
seeing each other's work: undoing a combine leaves two items with one name, undo works
once per thing, a frame does not say whose it is, and a copied thing loses its maker. The
checks also found that undoing an old removal could bring back what somebody else had
removed since. SPEC.md has been revised: see `git show HEAD` for that file. In short, a
removed item stays, marked gone; undo sets things to exactly what they were; a frame's
first part is its actor; and there is `copy`.

The rest of your section above still applies, and you still cannot see each other's work.

- **Builder:** revise the build and its slow second version. This should remove code, so
  delete what the new shape makes unnecessary. Rewrite SEAMS.md for how it is now.
- **Checker:** revise the suite, its model and AMBIGUOUS.md. Drop readings the spec no
  longer allows. Compare long random interleavings where undo is common.

Look hardest for a new wrong result that these changes cause. Report as before.
