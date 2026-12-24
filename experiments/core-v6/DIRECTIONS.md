# What the workers were told

Two workers, neither able to see the other's work. Kept so the result can be
compared with the direction as well as with the spec.

Only the home folder's path has been changed for publishing.

## Builder

You are building an isolated architecture experiment, Skai V6, from a written spec.

Workspace: the git worktree /private/tmp/skai-core-294c8a29/v6. Write only in
experiments/core-v6 there, plus your own temp directories. Don't edit SPEC.md or
DIRECTIONS.md. Don't look at the sibling worktrees or touch the main repository
under <home>. Another worker is writing checks from the same spec; the
point is to compare spec and work.

Read experiments/core-v6/SPEC.md first. It is the contract. SKAI-CANVAS.md explains
the thinking. experiments/core-v5 is the previous version: copy what helps, mainly
the journal and test controls, and don't change it.

Build all of it. The test is whether the idea is simple, so aim for the least code
that meets the spec, and delete rather than add. When something can be defined in
terms of something else, do that. Don't hide a poor fit behind a special case: build
the honest version and write down where it hurt.

Test at least: a kill at every step, with and without -lose-unflushed, for a drawn
mark, a typed word, a char made from drawn marks, a move, a remove and an undo, then
exact retries; a core that throws or refuses halfway through a word; a commit that
breaks each rule the outside half checks; the same state live and after a restart,
over random operations; nothing moving on `remove` or when items are combined;
following a hand-drawn word back to its gestures; a new core added as a file with no
other change; and one sync per change.

The user's own applications run on this machine. Keep tests to about four at a time,
run -race once at the end, keep runs to a few minutes, and leave no processes. Keep
gofmt and go vet clean. Don't commit and don't start other agents.

Write experiments/core-v6/SEAMS.md: short, worst first, with file references. Cover
what the spec left unclear and what you chose, where the design resisted, what you
would remove, and an honest line count against V5 for the same features (V5's Go
supervisor is 1,768 lines and its runner 53, and it also does Think, project files,
views and children).

Report: what works, the exact check commands and results, anything unmet or
untested, a verdict on each of the four "it is wrong if" tests, and the worst seams.

## Checker

You are writing independent black-box checks for an architecture experiment, Skai
V6, from its spec alone. Another worker is building it at the same time.

Workspace: the git worktree /private/tmp/skai-core-294c8a29/v6-checks. Write only in
experiments/core-v6/acceptance there, plus your own temp directories. Don't edit
SPEC.md or DIRECTIONS.md, look at the sibling worktrees, or touch the main
repository under <home>.

Read experiments/core-v6/SPEC.md, the contract, and SKAI-CANVAS.md for background.
experiments/core-v5/acceptance is an earlier suite you may copy from, its harness
above all. Don't open other files in experiments/core-v5.

Write a dependency-free Node suite, run as:
  SKAI_BIN=… SKAI_APPS=… node --test <acceptance dir>
Use only the documented interface and application format. Name each check after the
statement it checks. Give most weight to: recomputing every handle's hash yourself;
the same thing made twice being one handle; following a hand-drawn word back to its
gestures; state being exactly `add` over the revisions; kills at every step with
exact retries; nothing moving on `remove` or when items are combined; things going
along on `move`; undo and then a new change; a refusal deep inside leaving nothing
behind; observers; applications of your own with cores unlike the shipped ones,
including one dropped in as a new file; and one sync per change.

Where the spec allows several readings, accept each and list it in
acceptance/AMBIGUOUS.md, most important first. Say plainly where the design itself
looks wrong or contradicts itself.

You can't run the real build. Check your harness with a small throwaway fake: one
passing path and a few deliberate faults. The user's own applications run on this
machine, so keep to about four cases at a time and under three minutes for the
suite, clean up everything you create, and leave no processes. Don't commit and
don't start other agents.

Report: how to run it, what it covers, what the fake proved, what can't be checked
from outside, and the most important problems in the spec.
