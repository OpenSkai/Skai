# Core experiments

Isolated attempts at the design in [SKAI-STATE.md](../SKAI-STATE.md) and
[SKAI-CANVAS.md](../SKAI-CANVAS.md). Nothing in `system/` or `studio/` uses them.

Each was built by one worker from `SPEC.md`, and checked by another who saw only the
spec. `SEAMS.md` is the builder's own account of where the design resisted.

| | Idea | What it showed |
|---|---|---|
| [core-v4](core-v4) | The program decides when to flush. A program is a folder. | One sync per saved stroke, down from ten. Programs could not use each other's state. |
| [core-v5](core-v5) | Programs made of other programs, one save per action. | All or nothing holds at every kill step, and drawing continues while Think works. The split was wrong: a process for every piece, and conversations owning notes. |
| [core-v6](core-v6) | A canvas as small cores in one process: `mark → char → word → canvas`. | It held, with less than half the supervisor. A handle is the hash of how it was made, so nobody assigns them. |
| [core-v7](core-v7) | Time and mass worked out from how handles were made. | **The rule failed.** The build works, but mass ranks things wrongly and is being dropped. Three checks fail on purpose. |
| [core-v8](core-v8) | A handle is a value and its parts. People, AIs and cores are functions from one handle to one handle, and they race. | It mostly held. Losing, undo and history all work. What is unsettled is how things on a canvas hang together. |

Start with each `LEARNED.md`, then `SPEC.md`. `SEAMS.md` has the details. In V6 and later,
`apps/canvas/cores/` is the canvas itself and `cmd/skai/` is the supervisor.

```bash
cd experiments/core-v8
go build -o /tmp/skai8 ./cmd/skai
go test ./...
SKAI_BIN=/tmp/skai8 SKAI_APPS=$PWD/apps node --test acceptance
```

These need Go and Node, and the full test runs take a few minutes each.
