# Experiment 93 — Discoverable conversion tools

Try asking Think “How far along is this repository in becoming a Skyra
program? Check the available tools, show the gaps and suggest one next step.”

The Think image teaches generic tool discovery. The executable suite owns
the [conversion guide](help.md). Neither that guide nor workspace counts
are injected into the system prompt. The catalog describes the human’s
grantable commands and labels local helpers with `scope: think`. The latter
cannot be passed to a child plan.

```python
caps = tools.capabilities()
grep_doc = tools.grep.help()
guide = tools.conversion.help()
```

Help is returned in `.stdout`. The human catalog can also describe a granted
command that Think cannot run, for example `tools.capabilities.help("write")`.
An executable’s documentation includes the input shape, output, example
and applicable flags. Reading it does not invoke the executable.

## Project queries

Think needs both ls and cat, the same grants used by the project tree.
The queries follow `focus()` and share a project snapshot within a turn.
Use new calls in a later turn to pick up changes. Large results remain held.

```python
status = tools.conversion.status()
inspect(status.summary)
missing = tools.conversion.missing_intents()
inspect(missing.nodes, count=5)
eligible = tools.conversion.candidates()
if len(eligible.nodes):
    item = tools.conversion.inspect(eligible.nodes[0].id)
    history = tools.conversion.verifications(item.nodes[0])
    inspect(history.records, count=3)
```

The suite has no operations that edit, reconstruct, test, build or switch
runtimes. Think can still submit intent proposals for human review.

## Evidence

Plan saves a small record per completed reconstruction, verification, build
or source application under `.skyra/conversion/`. The records are separate
from the project manifest and contain identifiers and outcomes, without
source or test output. A fresh conversation can read them. Historical
activity predating these records cannot be inferred from a binary on disk.

Current counts use the input node revision and branch. A later change to
the intent or implementation moves the previous evidence into history.
A match means the comparison cases passed for one candidate. Compare the
recorded commit and verified input fingerprint when the wider module
changes. A node can have both matching and divergent candidates.
