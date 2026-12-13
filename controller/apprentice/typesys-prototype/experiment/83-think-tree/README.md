# 83 · Draft the tree in Think

Select the intended workspace and ask Think to plan work there. Think can
explore directories with the workspace's read-only executables and ask for
clarification. Its image now knows the node schema and accepts a structured
tree response alongside programs and messages.

The controller calls the same pure loader as Plan. Invalid proposals go back
for correction. On acceptance, the controller stores canonical YAML with
`tree = create(...)`. Each revision gets a fresh held level. The conversation
keeps the previous draft until a new proposal passes validation. A Markdown
spec is still available on request. Existing histories replay under their
original images before continuing with the new one.

Studio opens the first live draft alongside chat when the inspector is closed.
Pin `$tree` to follow revisions or a numeric reference to keep a fixed version.
The diagram lays out one row per depth, with the parent above its children.
Select a card for full details, fold a branch, or switch to YAML.

**Review in Act** stages the selected snapshot and its original workspace.
Only **Run tree** invokes the executor. A held tree runs from that workspace
via stdin. A saved YAML tree still runs relative to the folder containing it.
This matters when exporting a tree to a different location.

Directory checks during drafting are lexical. The model is instructed to
verify locations before proposing them. Execution opens each directory under
its parent's actual root. Skyra's available commands remain read-only.
