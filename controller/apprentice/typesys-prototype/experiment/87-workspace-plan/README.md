# 87 · Workspace Plan

Open **Plan** (⌘2) to explore the current workspace. The scan is local
and read-only. It uses the project identities and Git snapshots from
[experiment 86](../86-living-tree/README.md).

Click a folder tile or the scope icon beside a directory. The outline,
search, **No intent** and **Unfilled** filters now cover just that subtree.
Click the workspace name or clear the path to return. Focus stays local
to Plan and survives tab changes. It has no effect on the workspace,
Think, Act, executable grants or the scope of a project save.

## Go discovery

The Go adapter uses the standard parser with documentation comments enabled.
Directories group packages by declared name. Go files contain types, interfaces
and functions. Methods are grouped with their receiver when there is a unique
type in the package, including receivers defined in other files. Otherwise
they stay under their source file. The implementation still points to the
actual file and declaration. This is a syntax-level view of the workspace
and includes test files and alternative build configurations.

Each named interface method creates a requirement slot with its own signature.
It starts without an implementation. Assign a source explicitly to fill the
slot. **Unfilled** describes the assignment in the project tree. It does
not diagnose whether the Go compiler knows a matching implementation.
Embedded interfaces are not expanded. Files with parse errors remain visible
at file level. Other languages retain experiment 86's file-level view.

Attached Go documentation seeds an immutable intent. While the source is
**Go documentation**, changes to the comment update its reference on the next
scan. **Save intent** records a human override in the manifest, including
an explicitly cleared intent. Old definitions remain available. Human edits
do not rewrite Go comments. **No intent** finds undocumented declarations
and empty custom slots. Package and file containers are excluded.

Saving writes the entire workspace's `.skyra/project.json`. Commit this
alongside source to inspect saved revisions. No retroactive Git history
import or checkout runs. The Markdown planner remains available from
`./skyra-boot plan path/to/spec.md`. Act still takes reviewed execution trees.
