# Witnesses

Rough spec · 2026-12-15 · After [composite tools as programs](composite-tools-as-programs.md)

A crash between an intent and its outcome leaves the operation unresolved.
Today every unresolved intent waits for someone to call `Shell.Reconcile`,
and nothing in Studio calls it. Most operations don't need a person. Either
they are safe to repeat, or the world shows whether they happened.

A **witness** is an executable's proof of its own effect. Given what the
effect should have left behind, it reports whether the effect happened.

## Where it lives

Recovery is part of an executable's definition in the runtime catalog
([executables](../system/runtime/executables/README.md)), beside its name and
the rights it needs. It isn't in the project node, for two reasons:

- How to prove a `write` happened doesn't depend on which node wrote.
- Nodes are editable project data. A node that defined its own proof could
  declare its writes always happened and skip reconciliation.

Executables are trusted and pinned, like the built-in images and composite
programs.

## Data model

```go
type Executable struct {
    Name    string
    Rights  []string
    Recover Recovery
}

type Recovery struct {
    Kind    RecoveryKind // Repeat, Witness or Unknowable
    Expect  func(Request, Known) Expectation // pure, runs in the core
    Witness func(context.Context, Expectation) Verdict // runs in the runtime
}

type Verdict int // Happened, NotHappened, Unknown
```

**Repeat.** The effect is safe to perform again. Recovery re-executes it.

**Witness.** When the core creates the intent, `Expect` computes what the
effect should leave behind and stores it in the intent. At recovery, the
runtime runs `Witness` against the world.

**Unknowable.** Nothing can tell whether the effect happened, such as a
message sent to an outside service. Recovery always asks the Human.

## The executables today

| Executable | Kind | Expectation |
| --- | --- | --- |
| `read`, `list`, `find`, `inspect` | Repeat | None |
| `exec` (build, test) | Repeat | None. Runs in a private temp copy. |
| `model` | Repeat | None. Starts a fresh session with the committed context. |
| Deliver to Studio | Repeat | None. The transaction ID deduplicates. |
| `write`, `edit` | Witness | Path, hash before, hash after |
| `mkdir` | Witness | Path, absent before |
| `cd` | Repeat | None. The core sets the directory from the intent. |

A repeated `model` call pays twice. Studio shows a short notice when that
happens.

## The hash before

To separate "didn't happen" from "changed outside the run," a write's
expectation needs the file's hash before the write. The core can't read
the disk. `Known` supplies what the run already knows:

- If the frame or another frame in the run read the file, the stale-context
  tracking in [concurrent branches](concurrent-branches.md) records the
  hash of that content.
- If the run created the path or knows it is absent, the hash before is
  "absent."
- Otherwise the core first emits a hash read as its own effect, commits its
  outcome, and then emits the write. The hash before is then always in a
  committed record before the write runs.

The runtime writes by atomic rename, so the file afterwards has either the
old content or the new.

## Recovery

On `Recover`, the shell handles each unresolved intent by its kind:

- **Repeat:** re-dispatch it.
- **Witness:** run the witness.
  - `Happened`: reconcile with success.
  - `NotHappened`: reconcile as not done, and the frame repeats the operation.
  - `Unknown`: ask the Human.
- **Unknowable:** ask the Human.

Each automatic resolution is journaled as a reconcile observation marked
`witness` or `repeat`, so replay and Studio can tell it apart from a
Human decision.

For a write, the file matching the hash after means `Happened`, and the
hash before means `NotHappened`. Matching neither means `Unknown`, because
something outside the run changed the file. Exclusive write regions rule
out anything inside the run.

## The Human card

Studio shows a card on a frame waiting for a Human decision:

```text
⚠ Frame 4 · write reports/summary.md · interrupted
  expected before  3f2a…   expected after  9c1e…
  file now         77b0…   (changed outside this run)

  [ Keep current file ]  [ Retry write ]  [ Abandon frame ]
```

- **Keep current file:** reconciles as done, with an error saying the file
  changed outside the run.
- **Retry write:** reconciles as not done, and the frame repeats the write.
- **Abandon frame:** ends the frame with an error and releases its write
  region. Its caller receives the error through the normal return.

Only the trusted host can call `Reconcile`. The decision is journaled as
the Human's.

Only the frame and the ancestors waiting on it are blocked, as decided in
[concurrent branches](concurrent-branches.md). Other branches continue.

## Open

1. Whether to run witnesses after normal completion too, as evidence that
   an effect landed, not only on recovery.
2. What a composite step's witness looks like when it writes several files.

## Tests

- A crash after each kind of intent recovers without a Human: Repeat
  re-executes, and a write the witness proves `Happened` or `NotHappened`
  resolves on its own.
- A write to a file changed outside the run produces the card, and each
  of the three choices leads to the outcome described above.
- A write to a file the run never read emits and commits the hash read
  before the write.
- Replay reproduces every automatic resolution from the journal without
  running witnesses again.
- An unresolved write in one branch blocks only that frame and its waiting
  ancestors.
