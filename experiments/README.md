# Core experiments

Isolated attempts at the design in [SKAI-STATE.md](../SKAI-STATE.md) and
[SKAI-CANVAS.md](../SKAI-CANVAS.md). Nothing in `system/` or `studio/` uses them.

Each was built by one worker from `SPEC.md`, and checked by another who saw only the
spec. `SEAMS.md` is the builder's own account of where the design resisted.

| | Idea | What it showed |
|---|---|---|
| [core-v4](core-v4) | The program decides when to flush. A program is a folder. | One sync per saved stroke, down from ten. Programs could not use each other's state. |
| [core-v5](core-v5) | Programs made of other programs, one save per action. | All or nothing holds at every kill step, and drawing continues while Think works. The split was wrong: a process for every piece, and conversations owning notes. |

Start with each `SPEC.md`, then `SEAMS.md`, then `supervisor.go` and `programs/`.

```bash
cd experiments/core-v5
go build -o /tmp/skai5 ./cmd/skai
go test ./...
SKAI_BIN=/tmp/skai5 SKAI_PROGRAMS=$PWD/programs node --test acceptance
```

These need Go and Node, and the full test runs take a few minutes each.
