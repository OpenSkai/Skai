# Skai V8: handles, functions, and a record of each use

V8 starts from the V7 code. This file replaces the V6 and V7 specs for handles, cores,
the canvas, observers, `hold`, `undo` and `view`. For everything it does not mention
(the journal, damage, `flush`, `saved`, request ids and exact retries, the test
controls, mounting, one process per mounted application, canonical JSON), those specs
still apply.

## The idea under test

```lean
structure Handle where
  value : Json
  parts : List Hash          -- its name is the hash of these two

abbrev Function := Hash → Hash    -- one handle in, one handle out
```

People, AIs and cores are all functions. We cannot open a person and read the
function, but we can keep each use of it: this function, given this, made that. That
record is a handle like any other.

It is **wrong** if any of these turn out true:

1. State needs anything besides handles and which handle each name currently has.
2. When actors race, work disappears without a trace, something lands on a thing that
   had changed, or somebody loses though nothing they reached for had changed.
3. From a thing on the canvas you cannot get back to every actor and frame that put it
   there, by following handles.
4. The supervisor has to know what a canvas is.
5. What one stroke saves grows with the number of things on the canvas.

One rule guides every choice: if something can be defined in terms of something else,
do that instead of adding it.

## Handles

A handle is `{"value", "parts"}`. Its name is `h/` and the SHA-256, in hex, of its
canonical JSON. Parts are names of recorded handles, in an order that means something
to whoever made it. There is no producer, no dependencies and no `previous`.

| Handle | `value` | `parts` |
|---|---|---|
| an actor | `{"actor": name}` | none |
| a core | `{"core": name, "app": app, "version": n}` | none |
| a frame | `{"frame": [names]}` | the actor it was given to, then the current handle of each name, in that order |
| a run | `"run"` | the function, its input, its output |
| work | `"work"` | what it was before, the outcome |
| lost | `{"lost": why}` | the act, then what is there now |

These are made by the supervisor. Neither an actor nor a core may make a handle whose
value has one of these forms.

## Names

A mounted application has these names, each with a current handle:

- **its root**, here `canvas`. It begins as `{"value": root name, "parts": []}`.
- **each actor**. This is the actor's work. It begins as the actor's own handle, and
  exists from the first request made `by` it. After each of its acts it becomes
  `{"value":"work","parts":[what it was, the outcome]}`.

So a history always ends at a beginning, never at nothing. An actor may not have the
root's name.

## An actor

An actor asks for a **frame**, thinks for as long as it likes, and sends back one
handle.

| `op` | `args` | `value` |
|---|---|---|
| `frame` | `{target, of?}` | `{"handle"}` |
| `act` | `{target, frame, output}` | `{"status":"landed","handle"}` or `{"status":"lost","handle","why"}` |
| `read` | `{target, handle}` | `{"handle","value","parts"}` |
| `state` | `{target, handle?}` | `{"handle","state"}` |

`by` names the actor and is `human` if left out. `dispatch`, `hold`, `undo` and `view`
are gone.

- **`frame`** records what the actor was given. `of` lists what it subscribes to, and
  is `[root, the actor]` if left out. If nothing has changed it is the same handle and
  nothing is written. It is not flushed by itself: the act that uses it does that.
- **`act`** sends `output` as `{"value","parts"}`. A part is a name, or another
  `{"value","parts"}` to record along with it.
- **`state`** is the root's state at a version, the current one if left out.

An act is **refused**, and leaves nothing behind, if it is malformed, names a handle
that is not recorded, or names something other than a frame whose first part is this
actor. The frame says whose it is, so nothing else keeps track of that. Otherwise the
act is recorded, whatever happens next:

```text
act      = run [actor, frame, output]
input    = {"value": "act", "parts": [the root's current handle, act]}
outcome  = what the root makes of that input, or a lost handle
landing  = run [root core, input, outcome]
```

If it lands, the outcome becomes the root's current handle. If it is lost, the root
stays as it was. Either way the outcome is added to the actor's work, so it is in the
actor's next frame. All of one act is one commit with one sync.

The supervisor never waits for an actor. Acts land one at a time, in the order they
arrive.

## A core

A core is a file with `*make({handle, value, parts})`. It is given its input and
returns `{value, parts}` or `{refuse: why, now?: [handles]}`. It may yield

- `{read: handle}` for `{handle, value, parts}`,
- `{core, value, parts}` for what another core makes of that input, in the same form,
- `{state: handle}` for the root's state at one of its versions.

A core has no state and is given nothing else. Every run of a core is recorded, and
the same core given the same input is the same run. A refusal anywhere ends the whole
act: the outcome is `lost`, and nothing the cores made on the way is kept.

The root also has `add(state, {handle, value, parts})`. Its state at a version is `add`
over every version from the beginning. The first is the root's beginning, with
`undefined` as the state. The first part of each later version is the one before it,
and the supervisor checks that.

## The canvas

A **mark** is `{"value":{"path":[[x,y],…]},"parts":[]}`, starting at `[0,0]`, in CSS
pixels at 100% zoom. Whoever draws it makes it; there is no mark core. A **char** is
`{letter, at}` made of marks and a **word** is `{text, at}` made of chars, as in V6,
each place being `{dx, dy}`. Cores refuse parts they cannot read.

There is **no scale**. How big anything looks belongs to the projection.

State is `{"items":[{"item","last","thing","from","dx","dy","gone"}]}`, in the order they
were first placed.

- `item` is the version that first placed it and never changes.
- `last` is the version it is as of.
- `from` is an `item`, or the canvas's beginning, which is the center.
- `gone` is `true` once it has been removed. **Nothing ever leaves `items`.** A thing that
  is gone keeps its place, so whatever was placed from it stays where it is and is not
  changed by the removal.

What an actor can send:

| `value` | `parts` | |
|---|---|---|
| `{"op":"place","dx","dy"}` | a thing, `from`? | place what the actor made |
| `{"op":"place","dx","dy","core","args"}` | `from`? | place what the core makes of `args` |
| `{"op":"copy","dx","dy"}` | a `last`, `from`? | place its thing again |
| `{"op":"combine","core","args"}` | the `last` of each | they are gone, and one thing made of them is where the first was; nothing moves |
| `{"op":"move","dx","dy"}` | a `last`, `from`? | |
| `{"op":"remove"}` | a `last` | it is gone |
| `{"op":"undo"}` | a version | put back what that version changed |

`dx` and `dy` are 0 if left out. Without `from`, something new is placed from the center,
and a move stays placed from whatever it is placed from now. So a move follows a move of
what it hangs on. To name the center, name the canvas's beginning.

Each version sets some items to exact values, and leaves the rest alone. A version has
the version before it and the act among its parts, and the thing if there is a new one.
Its size may grow with the number of items it changes, and with nothing else.

### Losing a race

An act **changes** the items it names by `last`, and **leans on** the item it names as
`from`. It is lost if

- something it changes is gone, or was changed since;
- something it leans on is gone (having moved is fine);
- something would be placed from itself, however indirectly;
- it reaches for something that was not on the canvas in its own frame. A `last` newer
  than the frame is fine if the item was there.

Nothing else on the canvas matters to it. `now` holds the current `last` of each item it
reached for that is still there, and for one that was combined, of what it was combined
into. A refusal by a core below the canvas has no `now`.

A copy changes nothing and leans only on its `from`. What it copies has to have been in
its frame, and may be gone by now. Copying is how to place somebody else's thing, since
the act then leads to theirs.

### Undo

Undo is an act like any other, so nothing is ever taken out of the history. It sets each
item that version changed to **exactly what it was before, `last` included**. An item that
version created was nothing before: it becomes gone, as of the undo.

- An actor can undo only a version its own act made, and only one in its frame's history.
- It is lost unless every item that version changed is still exactly as that version left
  it, `last` included. So a change that was itself undone does not stand in the way, and
  anything else does.
- It is lost if something would be placed from itself. It does not lean on anything:
  putting something back onto a thing that is gone is fine.

Pressing undo repeatedly therefore walks back through an actor's own changes, and undoing
an undo brings the change back. Among the items that are not gone, no two have the same
`last`.

## Situations

1. You and the AI take a frame. You move A, then the AI moves A. The AI is lost, is
   told A's current `last`, and finds the same in its next frame. With a new frame, the
   same move lands.
2. You and the AI take a frame. You draw fifty strokes, then the AI places its answer
   from your question. It lands.
3. The AI removes A while you place a note from A. You are lost. Your note can still
   be read.
4. You place A, the AI places B, you undo. A is gone and B stays. The AI cannot undo
   anything of yours.
5. You and the AI type the same word. It is one thing, and both occasions can be found.
6. You draw the same stroke twice from new frames. It is one mark, two items and two
   acts.
7. A word is combined from chars that were combined from drawn marks. Every actor and
   frame that drew them can be found from it.
8. A stroke drawn on a canvas of 2,000 items adds no more bytes to the journal than on
   one of 10, give or take a tenth. Removing something that 300 others hang on, and
   undoing that, cost no more than if there were 3.
9. You draw, move, undo, undo. The stroke is gone. Undo the last undo, then the first:
   it is back, and then where you had moved it.
10. You draw a and b, combine them and undo. Both can be moved, each on its own.
11. You remove A and undo that. The AI removes A. You cannot undo your removal again.
12. The AI nudges your stroke and undoes that. You can still undo drawing it.
13. A hangs on B. You move B by 500 while the AI, from an older frame, moves A by naming
    no `from`. It lands, measured from where B is now.
14. The AI copies your stroke. From its copy, both of you can be found.

## Not in V8

Mass, time, distance, pushing new frames to actors, search, layout, whitespace, brush,
Think, Studio, and V7 journals.
