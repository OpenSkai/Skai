# Skai canvas state

What the canvas has to remember, worked out from the smallest piece up. This is
a design in progress. **Agreed** is settled for now, **Proposed** still needs a
yes, and **Open** is deliberately undecided.

## Agreed

### State is independent of its projections

The Mac app and the text sent to an AI are both projections of state. Neither
decides what the state is. Pan, zoom, animation, wrapped text and "what the AI
sees nearby" are computed, never stored as canvas state.

Conversations are left out for now. They may only be a projection.

### A mark is the smallest unit

A mark is the path of a pen. It knows nothing about groups, letters or the
canvas.

```go
type Mark struct {
    Path [][2]float64
}
```

- The shape is the line through an ordered list of points. The points are
  samples of that line.
- Points are measured from the mark's own origin, not from the canvas, because
  the canvas is infinite and cannot define them.
- The unit is the one Studio already uses: one CSS pixel at 100% zoom.
- A dot is a path with one point. Studio stores a click as two points 0.1 apart
  so that Canvas 2D will draw it. That is a drawing trick and belongs in the
  renderer.

### Bigger things are made by cores

A char, a word and a canvas are not fields on a mark. Each has a core that takes
handles in and puts a handle out.

```text
canvas ← word ← char ← mark ← pen gesture
```

**The provenance of a handle is its type.** It is a char because the char core
made it, so no separate label is needed.

- The core is the rule. The handle is the thing it made. There is one char core
  and many chars.
- The handle's definition says how it was made. Its value holds only what that
  core added.

### The canvas is a holder

The holder of marks is separate from what it holds. The canvas has no marks of
its own.

### Place belongs to the holder, and is relative

A place is where a mark sits right now. The holder owns it, and the mark does not
know about it. Moving a mark changes the holder, never the mark.

The canvas is infinite, so it has no natural zero to measure from. A place is
relative to another handle. Coordinates are a projection: pick any mark, call it
zero, and work out the rest.

For something placed by hand, a place is how far right and down it is from another
mark, in the unit above. If choosing that mark gets too hard, use one center and
place everything from it. The state has the same form either way.

### Brush belongs to the projection

Color and size are not part of a mark. Recoloring changes nothing on the canvas.

### Observers

An observer is a human or an AI. Each is somewhere in the state, given by the
handles they hold, and moves by picking up others. "Now" is relative to the
observer. The canvas only rearranges around you because you moved.

Zoom and drag belong to the human's projection. They are how a human moves.

### Time, mass and distance

All three are relative to an observer. Time is the only one measured. The others
are computed from it.

| | What it is |
|---|---|
| **Time** | How many cores something goes through to be observed |
| **Mass** | How important a handle is: a function of what references it, and the time of each reference |
| **Distance** | How important something is, relative to some handle |

- **The supervisor counts time.** Each core that runs is one step. The canvas does
  not count steps.
- **A reference being viewed has time 0.** It counts fully. As the observer moves
  on, its time grows and its weight fades, so what is not being viewed cancels out.
- **Mass is computed, never stored.** It does not belong to the handle, so being
  referenced changes nothing about the handle.
- **Mass is not dependency.** A dependency is what a handle points at, fixed when
  it is made. Mass comes from what points at it, and changes as others arrive.

### Actions are effects

An action that changes several things is a step that returns several effects. It
does not need a core of its own.

### A process bounds memory

A process holds the memory its cores can walk by themselves. `search` is how to
reach past it.

## Proposed

### Char

```go
type Char struct {
    Letter string
    At     []Place // one for each mark, in dependency order
}
```

The marks are the handle's dependencies, so the value does not list them again.
What `Place` holds is open, below.

Keeping `letter` means typed text can still be searched and read. The strokes
alone would keep the drawing and lose the word. A letter shape is one mark, used
everywhere that letter appears.

### Type and identity

The type is the kind of path: "made by `char` from marks". The exact handles in
the path are the identity. Two chars made from different marks are both chars.

### What the canvas holds

```go
type Canvas struct {
    Marks []Placed
}

type Placed struct {
    Mark  Handle
    Place Place
}
```

- It is a list, so the same mark can sit in two places.
- Drawing, moving and removing each give the canvas a new revision. Where things
  used to be is in its earlier revisions, and undo selects one. Revision already
  keeps that `current` pointer.
- A save should write only what changed, not the whole list.

### Observer

```go
type Observer struct {
    Holds []Handle // where they are right now
}
```

What an observer holds is the center of what matters now. What they are allowed to
reach is the edge.

### The mass function

```text
mass(handle, observer) = sum over its references of 1 / (1 + time)
```

The curve is a first guess. What matters is that it is full at time 0 and never
quite reaches nothing, so something old with many references can still outweigh
something new with one. A pin is a reference whose time is always 0.

### Physics belongs to the projection

If mass is relative to the observer, so is any layout computed from it. State then
keeps only what was placed by hand, and each observer's projection works out the
rest.

Two things could go wrong:

1. **Things move while you work.** Every action changes time, so every action could
   shift the layout. Writing one note should not make ten others slide. Panning and
   zooming are safe, because no core runs. *Possible answer:* the layout moves only
   when the observer picks up something new, and otherwise stays still.
2. **Observers see different layouts.** When the AI says "I put this below your
   note", below exists only in its own view. *Possible answer:* to show something in
   a certain spot, an observer places it there on purpose, the way a hand does. That
   place is state, so everyone sees it.

### Hand-placed and computed

What a hand drew is exact: a circle around a word, or the strokes of a letter.
That distance is kept. Where Skai chooses the place, distance is computed.

### Counting inside a process

If the mark, char and word cores share one process, a supervisor outside it sees
one step. Counting the cores inside means part of the supervisor runs in there.

### One process for the canvas

By the memory rule, the mark, char, word and canvas cores run in one process.
The V5 experiment gave every piece of state its own. A canvas with ten
conversations ran 12 processes and used 644 MB.

## Open

- **Whitespace?** The current thinking is that it is the absence of something,
  not something itself. Nothing made it, so it would have no provenance and no
  handle, and a gap would be found by looking at the marks around it. Not
  described further on purpose.
- **Remembering the brush.** Nothing can compute that a human picked red, so the
  projection has to save it, by the mark's handle. Where does that live? An AI would
  not know the color unless the projection shares it.
- **Erasing.** Does rubbing out the middle of a line give two new marks that
  depend on the original?
- **Which mark a place is measured from**, when it is not the center.
- **The function for mass.** Does a heavier referrer add more, and does being held
  by an observer count as a reference?
- **What pulls on what.** If mass alone set distance, everything would pile up
  around the heaviest thing.
- **Direction.** Distance says how far, not which way.
- **Search.** Does crawling follow how things were made, with search for whatever
  cannot be reached that way?
- **Collisions.** In Studio the lighter note moves, and a pinned one has infinite
  mass. Does that carry over to a layout computed for each observer?
- **Handle numbers.** Does `$2` mean the same thing everywhere on a canvas? In
  Studio today it means something different in each session.
- **Dividers.** They split the paper in Studio today. Are they ordinary marks?
- **Is a handle the state of a core?** Left until implementation shows it.
- **Supervisor in the process.** Beyond counting, could it carry out the
  instance's lifecycle there? Set aside for now.

## Where this came from

- Studio keeps marks in the page's memory as `{color, size, points}`, with the
  canvas position baked into every point (`studio/Pencils/pencil.js`). No code
  was found that saves them.
- The V5 experiment (`experiment/skai-core-v5`) built Pencils from strokes and one
  notes program per conversation. It showed that the split was wrong, and that is
  why this starts again from the smallest piece.

See [SKAI-STATE.md](SKAI-STATE.md) for handles, frames and revisions, and
[priorities.md](priorities.md) for the order of work.
