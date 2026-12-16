# Witnesses

Rough spec · 2026-12-15 · After [composite tools as programs](composite-tools-as-programs.md)

A crash between an intent and its outcome leaves the operation unresolved.
Most operations can be resolved automatically. Either
they are safe to repeat, or the world shows whether they happened.

A **witness** is an executable's proof of its own effect. Given what the
effect should have left behind, it reports whether the effect happened.

## Status

Implemented in the [catalog](../system/kernel/catalog/catalog.go),
[run](../system/kernel/run/recovery.go) and [shell](../system/kernel/shell/recovery.go).
`Recover` validates and reconstructs the journal. The active host calls
`Drive` to check witnesses and repeat safe work. A replacement candidate
only replays. Studio exposes the three decisions for interrupted conversations
and write-enabled editors. Plan and standalone recovery commands are in
the [system guide](../system/README.md).

Whole-file reads can supply an edit expectation. Projected reads and cache
misses use a separate probe. A composite declares exact evidence, challenge
and source hashes before publication. An uncertain binary publication or
unclassified external effect still requires a human.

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

The runtime publishes by atomic link or rename, so the file afterwards has either the
old content or the new.

## Recovery

On the first `Drive` after `Recover`, the shell handles each unresolved intent by its kind:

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

## Frame state from the definition

The executable definition declares how its outcome changes the frame.
The core implements a closed set of changes.

| Frame change | Effect on the frame | Used by |
| --- | --- | --- |
| `None` | Delivers the outcome only | Most executables |
| `SetsDirectory` | Sets the working directory to the path in the intent, never one supplied by the response | `cd` |
| `AdvancesConversation` | Records the exchange and the session. A failure clears the session. | `model` |

The definition is data, so the kernel never imports the runtime. The
catalog's frame changes are pinned with the program and covered by its
digest. A new kind of frame change is a kernel change. A new executable
that uses an existing kind is a runtime change.

The core looks up the executable in the pinned catalog and applies the
declared change. No operation name appears in `Step`.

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
- `Step` contains no operation names. `cd` and `model` behave as before
  through their declared frame changes. An executable with no declared
  change can't alter the frame's directory or conversation.
