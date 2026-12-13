# 86 · Living tree

A project records responsibilities and the code currently occupying them.
Opening this tree performs no model calls and never sends it to Act.

## Inspect a project

In Studio, open **Project tree** (⌘4). It previews the current workspace.
The folder button chooses a different directory for this inspector only.
Use **Import project** to save the initial tree. **Working tree** refreshes
the preview from disk. **Save tree** records newly discovered changes.

- Select a node or search by name. Directories organize files. Go files
  also expose functions and methods, including receiver names. Other
  languages currently have file-level slots.
- **Save intent** attaches a new or existing immutable definition. Clear
  the text and save to unbind it. Previously referenced intents remain.
- **Add slot** creates an empty child. **Assign** points its slot to an
  existing implementation. **Detach** leaves both source and intent intact.
- **Relink** is available when a source goes missing. Use it for a move
  plus rewrite that the scanner cannot match. It updates every slot sharing
  the old implementation ID. The chosen source can also retain its own ID.
- Each edit saves the tree to `.skyra/project.json`. No source files or
  Git refs are changed. Draft text needs **Save intent** before navigating away.

## Four primitives

| Object | Identity and contents |
| --- | --- |
| Tree | Persistent ID, root, and tree-local map of slots |
| Node | Stable ID, parent, name and optional intent and implementation references |
| Intent | SHA-256 of the exact UTF-8 goal text, reusable across nodes |
| Implementation | Persistent random ID, relative source path, optional symbol, content digest and missing state |

The source digest distinguishes revisions of the same implementation.
Changing the digest does not change the ID. Node and implementation IDs
become persistent on first save. An unassigned intent means the purpose
is unknown. A missing implementation can leave a known requirement open.
Source presence alone makes no claim of correctness.

## Git

Commit the manifest alongside the corresponding source with your usual
Git workflow. **Inspect revision** accepts a branch, tag or commit with a
saved manifest. It reads both the tree and source at that commit without
checking it out. The working tree includes uncommitted changes. Saves check
the branch, HEAD and previous manifest against the preview.

From the Skyra repository after running `studio/build.sh`:

```sh
./skyra-project scan .            # preview only
./skyra-project import .          # persist or refresh the manifest
./skyra-project show . HEAD       # read a committed project
```

Git imports include tracked and unignored untracked regular files.
Non-Git folders use a filesystem walk. The scanner skips symlinks and
excludes .git, .skyra, .env, .venv, .build, node_modules, __pycache__
and .DS_Store. It creates directory nodes for the files it finds.
Review the manifest before sharing it. It contains paths, symbols, hashes
and authored goals, while source stays in the original files.

Reimport first matches path and symbol, then pairs a unique disappeared
and newly found source with identical bytes. Ambiguous moves remain
unresolved. Go files with syntax errors still appear at file level.
The inspector previews UTF-8 text from files up to 8 MiB and truncates
long previews. There is no automatic intent generation or verification.
