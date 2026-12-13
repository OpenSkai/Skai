# 82 · Think references

Think declares `spec` before receiving a message. It starts as Starlark
`None` and keeps any value restored from a previous turn. The image asks
Think to create a complete Markdown value and rebind `spec` for each draft.
A plain variable can also hold other values. The inspector shows whatever
the program actually produced.

## Two meanings of pin

| Selection | What stays in view |
| --- | --- |
| `$spec` | The draft bound to the name after each reply |
| `$66` | The held value at level 66 in this conversation |
| `$context` | The most recent completed turn's runtime state |
| `$C4` | The runtime state at the end of reply four |

Click a citation to open it alongside chat. Right-click for pin options.
Previews and pins stay open while composing and sending messages. Closing or reopening the conversation clears the pin.
History reconstructs the underlying values. A citation in an old reply
always opens that reply's version first.

The inspector lists the directory, globals and held values, with the
authorship or executable result where available. Raw source is available
beside the formatted view. Local containers are copied for display with
a 12-level and 4,096-item traversal budget per local. Large nested locals
can show an ellipsis. Functions are represented by their display names.

## System ownership

The Studio bridge emits the context reference with the reply after the turn
finishes. It sends the variable bindings and only newly held levels. Earlier
values are shared across snapshots. The level boundary prevents later data
appearing in earlier snapshots. A model variable named context appears as
local.context and cannot replace the system binding.

Inspection never invokes Starlark, a tool or Claude. The system reference
lives outside the model frame and consumes no model-visible level. Pins,
clicks and hovers stay in Studio. The inspector displays explicit runtime
data, not model reasoning. Reopening history runs the appropriate trusted
controller against recorded effects and rebuilds snapshots locally.

Dragging a draft to Plan or choosing Send to Plan stages a copy of the
selected text. Make tree asks for the destination, passes the spec through
a temporary private folder to the planner and saves the YAML at the
chosen destination. Act uses the saved tree's containing folder as its root.
