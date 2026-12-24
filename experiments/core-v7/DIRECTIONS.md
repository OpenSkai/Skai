# What the workers were told

Two workers, neither able to see the other's work. Kept so the result can be
compared with the direction as well as with the spec. The reviewer also kept some
situations back, to see whether the idea holds where nobody aimed.

## Builder

You are building an isolated architecture experiment, Skai V7, from a written spec.

Workspace: the git worktree /private/tmp/skai-core-294c8a29/v7. Write only in
experiments/core-v7 there, plus your own temp directories. Don't edit SPEC.md or
DIRECTIONS.md, and leave acceptance/ alone and unread: it is the old V6 suite, being
replaced separately. Don't look at the sibling worktrees or touch the main
repository. Another worker is writing checks from the same spec; the point is to
compare spec and work.

Read experiments/core-v7/SPEC.md, then ../core-v6/SPEC.md and SKAI-CANVAS.md. The V6
code is already in core-v7 as your starting point; ../core-v6/SEAMS.md says where it
was weak. Don't change core-v6.

Make the V6 fixes first and get everything passing, then add the projection. Prefer
clear code to little code. When something can be defined in terms of something else, do
that. If the honest version is awkward, build it anyway and write down where it hurt,
rather than adding a special case.

Test at least: every V6 guarantee under the new handle format, including kills at every
step; every situation in the spec; the projection against a slow, obvious second
implementation on random histories; that viewing changes nothing; that the application
works with the projection removed; and the time for 2,000 items.

The user's own applications run on this machine. Keep tests to about four at a time,
run -race once at the end, keep runs to a few minutes, and leave no processes. Keep
gofmt and go vet clean. Don't commit and don't start other agents.

Write experiments/core-v7/SEAMS.md: short, worst first, with file references. Cover
what the spec left unclear and what you chose, and where the design resisted. Say
plainly where time or mass gives an answer a person would find wrong, with the smallest
example you can find. Finding those is as valuable as the code.

Report: what works, the exact check commands and results, anything unmet or untested, a
verdict on each "it is wrong if" test, line counts against V6, and the worst seams.

## Checker

You are writing independent black-box checks for an architecture experiment, Skai V7,
from its spec alone. Another worker is building it at the same time.

Workspace: the git worktree /private/tmp/skai-core-294c8a29/v7-checks. Write only in
experiments/core-v7/acceptance there, plus your own temp directories. It holds the V6
suite: revise it in place and delete what no longer applies. Don't edit SPEC.md or
DIRECTIONS.md, look at the sibling worktrees, or touch the main repository.

Read experiments/core-v7/SPEC.md, then ../core-v6/SPEC.md and SKAI-CANVAS.md. To stay
blind, open no other file in core-v7 or core-v6 except the acceptance suites.

Run as: SKAI_BIN=… SKAI_APPS=… node --test <acceptance dir>. Use only the documented
interface. Name each check after the statement it checks. Give most weight to: every
situation in the spec; your own second implementation of time and mass, worked out only
from handles you read back, compared with `view` over random histories with several
observers, moves, combining, removes and undos; from any walked handle, not only
observers; viewing changing nothing; the new `previous` and dependency rules; the V6
guarantees, above all kills at every step and exact retries; and the time for 2,000
items.

Where the spec allows several readings, accept each and list it in
acceptance/AMBIGUOUS.md, most important first. Say plainly where time or mass gives an
answer a person would find wrong, with the smallest example you can find.

You can't run the real build. Check your harness with a small throwaway fake: one
passing path and a few deliberate faults. The user's own applications run on this
machine, so keep to about four cases at a time and under three minutes for the suite,
clean up everything you create, and leave no processes. Don't commit and don't start
other agents.

Report: how to run it, what it covers, what the fake proved, what can't be checked from
outside, and the most important problems in the spec or the idea.
