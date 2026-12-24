# Seams in V6

Worst first. "Outside" is the Go half, "inside" is `cmd/skai/inside.cjs`.

## Needs a design decision

**1. Nothing in the contract tells the canvas where a mark was drawn.** `mark` shifts
its path to start at `[0,0]`, and the canvas must add that shift to the place. But a
`yield` returns only `{handle, definition, value}`, and the canvas may not know that
marks have paths. I let a core return extra fields, which go to whoever asked and are
not recorded (`make` in `inside.cjs`). `mark` returns `shift`, and the canvas adds it
(`canvas.js`, `place`). Any new core can do the same, but it is an unrecorded channel
the spec does not have. *Alternative:* the caller shifts the path before asking.

**2. A handle cannot say whether its first dependency is its previous revision.** The
first revision has none, so its first dependency is an ordinary part. Walking back
from the current revision is therefore ambiguous. The journal keeps each holder's
revisions as a stack instead: a change pushes, `undo` pops (`supervisor.go`, `apply`).
For the same reason `canvas.js` finds the thing at `dependencies.at(-2)`, counting
from the end. *Change:* put `previous` in the definition, beside `dependencies`.

**3. An item is referred to only inside values.** `move`, `remove`, `items` and
`from` name items, but those are not dependencies, as the spec's table lists only the
thing and the input. So the outside half cannot check them, and mass, "a function of
what references it", would not see that something was moved or built upon.

**4. The cores are inside the trust boundary.** A core shares the process with half
the supervisor. It can write a commit of its own to fd 3, and the outside accepts any
that is well formed. The tests break commits this way. An extra line would also be
read as the answer to the next request. A core that mutates its inputs makes live
state differ from restarted state, and nothing notices.

**5. One request at a time, for everything.** There are no threads or locks, which is
much of the saving. But a core that never returns stops every application, not only
its own, and closing stdin does not end it. V5 only lost that instance. A read
deadline in `exchange` (`process.go`) would fix it, at the price of choosing a number.

**6. Cores cannot ask for a flush.** The spec says every canvas change is flushed,
but `make` has no way to say so, and the supervisor may not know what a canvas is. So
every commit is flushed, including `hold` and `undo`. `saved: false` is now left only
for refusals and a mount that has not been followed by a change.

**7. Undo belongs to the root, not to an observer.** An AI's undo takes back the
human's last change. The observer is not moved, so it can be left holding something
that is no longer on the canvas.

## The spec disagrees with itself

- "A moved pointer names a handle in this commit" and "a handle already recorded is
  not written again" conflict when undo is followed by the same change, for a core
  that does not depend on its input. I accept any recorded handle whose first
  dependency is the current revision (`check`).
- "Every handle is the hash of its content" is true by construction. A commit sends
  content without names, and the outside hashes the bytes. It does not check that they
  are *canonical*, which would need a second canonicalizer in Go agreeing exactly
  with JavaScript's. A faulty inside could record one thing under two names.

## Readings I chose

- The input's value is the host's request as sent, so `op` is `dispatch` and `args`
  holds the target. `hold` and `undo` make inputs too. `by` is not in the value; it
  shows only as the dependency.
- Handles, observers and holders belong to one mounted name. A handle from another
  is refused.
- An observer without a revision is `null`, the same as one never seen. An empty
  root is also `null`, not `{"items":[]}`: only `add` knows the shape, and it has not
  run. `undo` there is refused.
- `make`'s state is `undefined` before the first change and for any core that is not
  the root.
- The canvas asks every core for op `make`. `char` asks `mark` for op `letter`, which
  is how a mark knows it was not drawn by hand.
- Combined items take the first one's whole place, scale included, and the others are
  measured in that scale. Giving `place` too is refused. Things placed from a combined
  item are attached further up, as on `remove`, so they do not follow the new word.
- A missing `dx`, `dy` or `scale` means 0, 0, 1, also on `move`. So a move that leaves
  out the scale resets it.
- A `word` made from chars takes its text from them. A different `text` is refused.
- Letters are spaced by their ink, read from their marks, not by Studio's width table.
  Curves are 8 straight pieces.
- "Does not move" holds up to floating point rounding.

## Where it will hurt later

- **Everything is kept, twice.** Both halves hold every handle, and a drawn path is in
  the input and again in the mark. 4,000 strokes of 60 points made a 15 MB journal,
  131 MB in the process, 7 ms a stroke and a 0.9 s reopening.
- **One version for all cores.** Raising the application's version gives every letter
  a new handle, so "a typed `h` exists once" is true per version.
- **Undo replays every revision** (35 ms at 4,000). It was the shortest way to have
  one way of building state.

## What I would remove

- `flush`, `saved` and the host's `flush`, if a mount were flushed too.
- `mount` as a record. The first commit could say which application it belongs to.
- The kill watcher thread in `inside.cjs`, given a deadline (5).

## Line count

| | V5 | V6 |
|---|---|---|
| Go, without `main.go` | 1,768 | 664 |
| JavaScript half | 53 | 160 |
| Together | 1,821 | 824 |

That is not the same work. By my rough count of its functions, about 500 of V5's lines
are Think and starts, views, children and bindings, project files, `changed`,
`search` and holding instances for concurrent requests. For the same features it is
nearer 1,300 against 824. Of that difference, dropping concurrency is part, and the
journal (232 lines) is nearly unchanged from V5. The canvas application is 230 lines,
71 of them the alphabet.
