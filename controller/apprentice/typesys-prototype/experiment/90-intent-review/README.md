# Experiment 90 — Reviewing intents together

Open Plan and choose **Import project** once for a new workspace. Select a
node and choose **Ask Think**. Check the prepared message before sending it.
Think can inspect the current tree with the existing ls and cat grants.

```python
t = tools.tree("Restore")
inspect(t.nodes)
```

After checking the path, signature and identity, Think can use the row
directly. The runtime copies the revision and owner from the observation.

```python
proposal = propose_intent(t.nodes[0], "Restore the latest saved conversation.")
```

The draft appears in the reply and in Plan’s **Proposals** menu. The newest
proposal per node is shown. Review the original and suggested text, then
accept, edit or dismiss it. An accepted draft records Think as its author.
Editing it first records human authorship. Either choice survives future
comment imports. Dismissal is local to Studio. A proposal never changes
source code, grants or Git refs.

## What counts as current

- A project ID identifies the tree and a node ID identifies a slot in it.
  Import saves the initial IDs. New entries in an imported project get
  repeatable IDs across independent scans before the next save.
- A node revision hashes the slot, its parent, sorted direct child IDs and
  the bound implementation including its source digest. The slot includes
  the intent ID and provenance. Changing a child’s intent updates the tree
  without invalidating unrelated proposals.
- A tree revision hashes the project ID, root and map of node revisions.
  It describes the current graph. The manifest base hash separately guards
  the saved file, which also includes previous immutable intent definitions.
  The format version remains 1. Legacy manifests acquire revisions on read.
- The project helper rescans before applying an intent. A different project,
  branch, detached commit or target revision prevents acceptance. Other
  changes are retained. Whole-tree saves still check the manifest base
  and Git position under a lock. File edits outside Studio are independent
  of this lock.
- A revision is a fingerprint. To reopen a historical tree, commit
  `.skyra/project.json` together with the matching source and use a Git
  ref in Plan.

Expand **Identity** in Plan for full hashes. Think sees the whole-project
revision on `t.revision` even for a filtered query and the node revision on
each row. Calls within a Think turn share the same project snapshot.
