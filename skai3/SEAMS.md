# Seams

Worst first. Written by the orchestrator, from the code, the workers' reports and the runs.

## 1. A core can stop everybody

Cores run inside the supervisor, one at a time, with a limit on steps and none on memory or on what one step
costs. `x = [x, x]` in a loop of 22 took 1.2 s and 919 MB and wrote 33 MB to the log. Each round doubles it, so by that
rate 30 would need over 200 GB (not run). Nobody is answered meanwhile. The act is not in the log until it ends, so after a kill
**nothing says which core did it**. [core.go:58](core.go), [supervisor.go:288](supervisor.go).

Not mended. A limit on the size of an output would stop this example and not a text that doubles. It
wants a boundary, and the one that fits (a process) is what V5 paid 644 MB for, one for each piece.

## 2. Three rules for "unchanged"

| Who asks | Compares | Where |
|---|---|---|
| erase, combine | the handle | [canvas.star](cores/canvas.star) `compare` |
| undo | the handle and the act that left it | the same line's other branch |
| `put` after a command | the handle and the act | [operations.go:107](operations.go) |

They part when an act puts the same handle where it was, or empties what was emptied before. By the first rule
nothing changed, by the others something did. The spec calls the first *the* rule for a race and amends it in the
next sentence.

On the canvas the first may not be needed. A place there gets its handle from one act only, and an undo brings back
that act with it, so the handle and the act together should decide an erase the same way
(`accept-changed-and-back` too). An actor would then have to name the act it saw, which a look does not list. Not tried.

## 3. What was allowed is not recorded

Grants are read from a file at the start. The log says that a command ran, or that `authority` denied it, and
not what the grants were. `verify` takes the recorded answer as right, so **a wrong denial, or a wrong grant,
passes**. [follow.go:12](follow.go) `Choices`. The same holds for which source a core's name stood for. The
source that ran is recorded; that it was the one in the folder is not. Making each a recorded handle,
given to `authority` as input, would make it a function like the others. I would try that first.

## 4. An interrupted command is a dead end

After a kill the action has no output forever, and `open` lists it. That is honest, and nothing can be done
with it: no act settles it, no place shows it, and somebody who only looks at the outbox sees nothing. The actor
learns of it only by sending the same id again (`reserved-killed-in-a-command`). To say "I checked, it was sent"
there is no word.

## 5. Everything is kept in memory, and a look sends all of it

At 5,000 strokes a look answers 7.7 MB and opening takes 0.43 s; both grow with history. Studio looks at each launch and
after each undo. Every look is also written and synced, so reading makes the log grow.

## 6. A core sees names and not values

It gets its input opened one level. To add 1 to a stored number it must `read`, put the name it gets among its
memory's parts, ask for something else, and find the value opened in the next step
(`reserved-a-counter-reads-a-stored-value`). A `read` that also opened what it found would be simpler, at
the cost of saying how deep.

## 7. Places are named by a small language

`*` becomes `#17`, `lost/*` becomes `lost/#17`, other new names may not have `#`, and old ones may. The core
can't know its own act's number, so the supervisor rewrites names for it. Then the page takes `#17` apart
again to know what to undo ([strokes.js](../studio/Pencils/strokes.js) `showCanvas`), and the canvas has to refuse
`lost/` names in an erase. A loss is not a place on the paper; it is there because places are all there is.

## 8. Where the log can't explain what happened

- **Equal handles don't say which one it was.** If two things came out as the same handle, the viewer can say that an
  input equals both, not where it came from. Only `after` is a cause.
- **A command with no output**: running, interrupted or never started look the same.
- **Errors told to the host**, retries, refused frames: no trace, by choice.
- **`put` does not name its core.** One follows its first part back to the first state.
- **Time.** There is no clock anywhere. "When was this drawn" has no answer but its order.
- **A canceled gesture** leaves nothing.

The viewer says so in each case and does not guess.

## 9. The page still holds things

`acts` in [strokes.js](../studio/Pencils/strokes.js) is what was sent and not answered, and `marks` is a copy to draw from.
Neither is read back as truth, but quitting between pen up and the answer (6 ms, 12 at most) loses the
stroke. Text, sessions and dividers are not in Skai at all, so a line that becomes a divider is an undo in one
system and a new thing in another.

## 10. Unclear in the spec, and what was chosen

- "Not exactly a binary64" banned `0.1`. Now: what a binary64 cannot give back.
- "If nothing was returned": the check and the build read it differently. Now: did not get to return.
- **Canceled gestures.** The task says to preserve them, `SKAI-IMPLEMENTATION.md` says to discard a canceled
  preview, and today Studio keeps the partial mark. With the switch on it is dropped. If that is wrong, it
  is one line in `cancelMark`.
- A limit of 1,000 levels was not in the spec. Without it a core could write a log that never opens.
- A combine lists a handle twice if two places held it, though lists elsewhere do not repeat.
- A torn last line is moved to `FILE.cut`, and an older `FILE.cut` is overwritten.
- Bytes from a command that are not Unicode become U+FFFD, and are lost.

## 11. Special cases

- An ask is known by its two parts and not by its name, since the mistake with `""`.
- `read` and `change` are asked like commands, are not commands, and can't be used as a command's name.
- The 101st ask is answered by `authority`, which has nothing to do with it.
- The first state is made by looking at it.

## What I would remove

`change`, `index`, and the first rule in 2, if that holds. Then the naming in 7, by letting a core put something
"in a new place" without a name, and the supervisor say which it was.
