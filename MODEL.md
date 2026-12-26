# The model

**Status: proposed, 25 December 2026. Nothing here is built.** The static half is agreed. The other half, the *head*, is being worked out. What the
engine does today is in [skai3/SPEC.md](skai3/SPEC.md).

## The bottom: what is at rest

Two fixed shapes and one open one. None of them ever changes.

```text
handle {
  made-from:  address of a relation        where it came from. None if it was there at the start
  source:     artifact                     what it is
}

relation {
  id:         uuid                         this one time, and no other
  at:         timestamp                    when it started. For people, not for order
  input:      address of a handle
  function:   address of a handle
  output:     address of a handle          filled in once, when the function has finished
}

artifact {
  content:    any
}
```

An **address** is a pointer. It is a hash, and always points to one exact thing:

| | Is a hash of | Points to |
|---|---|---|
| `h/…` | `made-from` and `source` | a handle |
| `r/…` | `id`, `at`, `input` and `function` | a relation |

**The primary key of a relation is its address:**

```text
r/…  =  hash(id, at, input, function)
```

`made-from` holds this one value, and the log looks it up. There is no composite key to remember. The `id` makes it unique, and with `input` and `function`
in it, the address no longer fits if anybody changes what happened. `at` is for people, and the place in the log says what came first.

- **A relation's hash leaves out its output.** The output points back at the relation, so neither could be worked out first.
- **The id is in the hash** because one person can draw many things from one scene. Each is a relation of its own, also if the strokes are equal.
- **A hash alone says nothing.** The log is where an address is looked up.
- **The bottom does not know what an artifact is.** For now its content can be anything. Before this is built, one thing has to be settled: how the bottom finds the
  addresses inside it, to check that those handles exist and to send everything that something needs.
- Two handles look the same if their *artifacts* are equal. They are the same only if their addresses are.

### Walking back

```text
handle ─ made-from ─▶ relation ─┬─ input ────▶ handle ─ made-from ─▶ … ─▶ the start
                                └─ function ─▶ handle ─ made-from ─▶ … ─▶ the start
```

It cannot loop, since an address can only be of something that is there already. It ends at things that were made from nothing. What was made *from* a
handle is not in the handle. That is found in the log.

For people, a relation can be written as a path: `scene/human/17` is the scene, through the human, and `17` stands for the start of the id.

## Relate

```text
relate(input, function)  →  relation

1. make an id, and write down the time, the input and the function
2. let the function make an artifact
3. wrap it in a handle that is made-from this relation
4. fill in the output
```

- **Relate is not a handle.** It is what runs everything, so it has to be there before the first handle. The log says which version of it wrote the log.
- **Every relation that ends has an output.** One that was cut short has the output `interrupted`: nobody knows whether it happened.
- **The log is every relation, in order**, with the handles they need. It is the only thing that has to be kept.
- **The order is the position in the log**, and never the timestamp. A clock can be set back, and two things can happen in the same moment.

## The top: what an artifact can be

These are built from the bottom, and new ones can be added without changing it.

| Kind | Holds |
|---|---|
| **Path** | where a pen went, in whole canvas units |
| **Stroke** | a path and how thick it is |
| **Drawing** | the drawing before it, and what was added |
| **Part** | a handle used inside something, and where it sits |
| **Code** | rules, as source text |
| **Actor** | a person or an AI. Its rules cannot be seen or run again |

## Projection and mark

A **projection** is a relation that shows a handle in some medium. What it shows is its **referent**, which is simply its input.

```text
                 ┌─ to-marks ──▶ marks ── to-css ──▶ a person sees a line
 stroke ─────────┤
 (the referent)  └─ to-text ───▶ text ─────────────▶ an AI reads a line
```

- **A mark is the smallest unit of a visual projection:** `1, 1, 1`. It has no position. Whatever holds it says where it is. `z` is there so that things can be 3D.
- For text the smallest unit is a character. Each medium has its own.
- **What code projects is not saved**, since it can be worked out again. That somebody was shown it is saved.
- Marks sit between the source and CSS, so CSS can be replaced.

**The source keeps whatever a projection could not work out again.** 3D can be shown in 2D, and going back would mean making things up. Rounding is the
same: if the pen was at 5.37 and 5 is saved, the rest is gone. So positions are whole numbers of a very small unit, and the projection decides how large
that unit looks.

## One stroke

Ids are shortened to `17` and `18`, and times left out.

```text
r/17  { id: 17, input: scene1, function: human, output: stroke }
stroke    { made-from: r/17, source: { content: { path: [[537,120,0], …], thickness: 400 } } }

r/18  { id: 18, input: stroke, function: core1, output: drawing2 }
drawing2  { made-from: r/18, source: { content: { before: drawing1, added: stroke } } }
```

Shown to a person it is `drawing2/to-marks/to-css`, and to an AI `drawing2/to-text`. If the AI draws, the path leads back from its stroke to the text it
read, the drawing that was of, the person's stroke, and what that person saw when they drew it.

## Now: the head

*Being worked out.*

A handle says what something is. A **head** says what a core is about to do, and it is the only thing that changes.

```text
head {
  drives:     h/…      the function that makes this core tick. Never changes
  points-to:  h/…      its place: the state it is in now
}
```

- **A head is a relation that has not happened yet:** a function and an input. `relate` takes the two and makes it happen.
- **A place is a handle**, whose artifact is the state. Each step makes a new one, and the head moves to it.
- **Other code means another head.** Only the code that made a state is sure to understand it. Moving a state over is a relation too.
- **Its history is behind it.** From `points-to`, follow `made-from` and `input` back, one step at a time.
- **There is no head for the whole system.** Each has its own now, and does not know of the others.

A step:

```text
r = relate(head.points-to, head.drives)
head.points-to = r.output
```

The relation records the handle that the head pointed to, never the head itself. Otherwise the past would change whenever the head moved.

### Core

```text
core {
  uuid:           made at boot. Never changes
  next-relation:  head                 the function, and the state it is in now
}
```

- **The uuid says which core.** The head says what it does next, and moves with every step.
- The function and the state are read together, so nobody can get one of now and the other of before.
- Whatever runs cores needs to know nothing else about them.

### Boot

`boot` makes a handle out of nothing, which is why it has no `made-from`, and a core whose head has that handle on both sides. Boot is not a relation. From
there every step is the same, the first one too. A counter, whose code says "given me, return 0, otherwise add 1":

```text
boot(code)                h0 = code      core { uuid, head { drives: h0, points-to: h0 } }
r1 = relate(h0, h0)       h1 = 0         core { uuid, head { drives: h0, points-to: h1 } }
r2 = relate(h1, h0)       h2 = 1         core { uuid, head { drives: h0, points-to: h2 } }
```

**The first relation uses the core's uuid as its id.** So the uuid is in the log without a field of its own, and a restart finds the same core: it begins at that
relation, and each later one has the output of the last as its input.

### Open

0. **When is there no next relation?** A core with nothing to do has to be able to say so, or it would never stop.
1. **How does something from outside get in?** `relate` has one input, and the state takes it. A stroke needs a way in beside it.
2. **How does a head end**, and what ends with it?
3. **Does each core have its own `relate`?** Suggested: one `relate`, and a runner for each kind of code, such as Go or `exec`.
4. **How does a label such as `/canvas` find its head?**
5. **Is a canvas one head, or one for each stroke?** With one, two strokes at once are taken in turn, and neither is lost.

## It is wrong if

1. A handle, a relation or an artifact changes, other than an output being filled in once.
2. A handle cannot be traced back to the start.
3. A new kind of artifact needs a change to the bottom.
4. Throwing away every projection made by code loses something.
5. Saving a stroke costs more in a larger drawing.

## What is different today

| | Today | In this model |
|---|---|---|
| Handle | `{ value, parts }`, with no trace of how it was made | `{ made-from, source }` |
| Equal strokes | always one handle | a handle each, with equal artifacts |
| Content | JSON | any kind |
| A core | its name and source code | data and code |
| Interrupted | no output, forever | the output is `interrupted` |
| Color | `"#000000"`, which is CSS | not decided |
| A tap | two points, the second made up so that a dot shows (`studio/Pencils/ink.js`, `down`) | one point |

This changes the log format, so it needs a version of its own. [SUPERVISOR.md](SUPERVISOR.md) steps 0 to 4 do not depend on it. Experiment V9 had a
handle much like this one and was not finished. [HISTORY.md](HISTORY.md) says what went wrong with it.
