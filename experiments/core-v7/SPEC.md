# Skai V7: time and mass from the handles alone

V7 starts from the V6 code. Where this file is silent, ../core-v6/SPEC.md still
applies. Where they differ, this one wins. SKAI-CANVAS.md explains why.

## The one idea under test

How long ago something was, and how important it is, can be **worked out from how
handles were made**. Neither is saved anywhere.

It is **wrong** if any of these turn out true:

1. Working them out needs something saved that is not already a handle.
2. One of the situations below comes out in the wrong order.
3. Deleting the projection would change anything except the `view` operation.
4. Viewing a canvas with 2,000 items takes more than 100 ms, sent and answered.

One rule guides every choice: if something can be defined in terms of something
else, do that instead of adding it.

## Fixes to V6

- **A holder's revision says what came before it.** Its definition gains
  `"previous"`: the revision before it, or `null` for the first. It is no longer
  among the `dependencies`. Handles that are not a holder's revisions do not have the
  field. The outside half checks it, and a holder's revisions can now be found by
  following it from the current one.
- **Referring to an item is a reference.** Every handle a request's result names is
  among its dependencies. For the canvas, in this order:

  | Change | Dependencies |
  |---|---|
  | `place` | the thing, the input, then each combined item in order, then `from` if it is an item |
  | `move` | the item, the input, then `from` if it is an item |
  | `remove` | the item, the input |

  The value does not repeat them. It says only what cannot be told from them.
- **A path starts at `[0,0]`.** `mark` refuses any other. Whoever draws sends the
  path from its own start, and a place. A `yield` returns exactly
  `{handle, definition, value}`, with no other channel.
- **An observer holds revisions, not things.** After `dispatch` and `undo`, the
  observer holds the root's current revision, or nothing if there is none. Cores no
  longer return `hold`. The host's `hold` accepts only revisions of the root, and an
  empty list. What is held is the revision's dependencies, so its value is `{}`. The
  observer's state is still `{"holds":[…]}`.
- **An input's producer cannot be forged.** An application may not have a core named
  `input` or `observer`, and an observer may not have the root's name.

## The projection

A pure function of the recorded handles and one starting handle. It is in its own
file, saves nothing, and knows no core by name.

**What it walks.** Only holders' revisions and inputs. Never what a thing is made of:
two words sharing a letter are not related by it. A revision of the root that has
been undone is not walked.

**A step** joins two of those handles when

- one is among the other's `dependencies`, in either direction, or
- one is an observer's revision and the other is its `previous`.

The root's `previous` is not a step. Everything on a canvas would be joined by it.

**Time** from a handle to another is the fewest steps between them. With no way
between them there is no time, and only a search could find it.

**A reference** to a handle is a walked handle with it among its `dependencies`.
`previous` is not a reference.

**Mass** of a handle, seen from a starting handle:

```text
mass = sum over references to it of 1 / (1 + time from the start to the reference)
```

A reference with no time adds nothing.

**Distance** needs nothing new. How far B is from A is B's mass seen from A: more mass
is nearer.

### View

| `op` | `args` | `value` |
|---|---|---|
| `view` | `{target, from?}` | `{"from", "seen":[{"handle","time","mass"}]}` |

- `from` is any walked handle. Left out, it is the current revision of the observer in
  `by`. If that does not exist, `from` is `null` and `seen` is empty.
- `seen` holds the revisions of the root that have a time, heaviest first, then
  soonest, then by handle.
- `view` is not recorded and changes nothing.

### Situations

"Heavier" and "sooner" are what the named observer sees.

1. What you just made or picked up is heavier than something equal you made before it.
2. A note ten others were placed from, followed by nine unrelated notes, is heavier
   than the newest of the nine. One unrelated note from the middle is lighter than both.
3. Picking an old note up again makes it sooner, and heavier than it was.
4. While the AI makes fifty things of its own, nothing changes for the human: the same
   handles, times and masses.
5. The human places a question. The AI holds it and places an answer, naming nothing.
   The human sees the answer without searching, sooner than anything the AI made
   without holding something of the human's.
6. Two notes that share letters, made by observers who never held anything of each
   other's, have no time between them.

## Not in V7

Layout, whitespace, brush, dividers, pinning, search, Think, Studio, undo for one
observer, V6 journals, and choosing a better curve than `1 / (1 + time)`.
