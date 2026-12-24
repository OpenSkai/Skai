# Problems found in SPEC.md while writing the V8 checks, second round

Written from the revised spec alone, most important first. Nothing here has been seen from
the real build. "Note" means a check in `notes.test.js` accepts each answer and prints the
one it saw.

The revision settles the first round's worst problems: each live item has one name, undo
walks back any number of steps, a frame says whose it is, and a copy leads to its maker.

## New wrong results that the revision causes

Each follows from the wording, so a build that follows the spec gives them.

| Smallest example | What happens |
|---|---|
| **A note hangs on your stroke. Combine the stroke into a char. Move the char** | The note stays behind. It hangs on the stroke, which is gone and "keeps its place", and nothing hands it on to the char. Before combining, moving the stroke took the note along |
| **a hangs on a base and b does not. Combine them, the AI moves the base by 500, undo** | The two were 4 apart inside the char, which went along with the base. Undo puts a at the base and b where it first was, 496 apart. "Exactly what it was before" is true of what is written, not of where things are |
| **X hangs on B, B hangs on C. Remove B. The AI moves C** | X moves too, by way of something nobody can see. Removing "is not a change" to X, so X still follows C |
| **B hangs on A, X hangs on B. Remove B. Move A onto X** | Lost for a loop, through something nobody can see. `now` names A and X, which look unrelated |
| **The AI draws a stroke. A third takes it away and undoes that** | From the stroke only the AI can be found, because undo gives back the old `last`. It is there because the third put it back. By the letter this is the third "it is wrong if", though everybody who drew or moved it is found |

The first is the one people will meet. Handing on what hangs on a combined item would
change those items, which the revision set out to avoid. Reading a gone item's place through
what it was combined into would not, and `now` already follows that link.

## Results a person would find wrong that were there before

| Smallest example | What happens |
|---|---|
| Draw a stroke, then place from it, move it or undo it without a new frame | Lost, to yourself. Undo now needs the version in the frame as well |
| Drag A twice from one frame | The second is lost, to yourself |
| Move A from B to the center, the AI moves B far away, undo | A comes back far from where it was |
| You undo your drawing while the AI, from an older frame, copies it | It is on the canvas again, and only the AI can undo that |
| The AI places your mark by its name instead of copying it | It lands and only the AI can be found. `place` is for "what the actor made", but nothing stops it, and it works inside chars and words too |
| The same stroke twice from one frame | Two items, one act |

## Where the wording is open

1. **`last` names one live item, but a combination shares it with what is gone in it.** a
   and b are gone "as of" the combination, and it is live as of the same version. *Checks:
   a `last` names the one that is there, in the actor's frame first.*
2. **What "pressing undo repeatedly" names.** The newest version of one's own is then an
   undo, and undoing it is a redo. An actor has to work out which of its versions are still
   in force, and neither its frame nor state says.
3. **"Reached for" in `now`.** It is taken to include what an act leans on. Whether it
   includes what a copy copies, and what an undo's version changed, is open. *(either,
   counted in random)*
4. **Copying what was already gone in the frame.** "Has to have been in its frame", where
   gone things are listed too, or "on the canvas". The same for a `last` older than the
   frame. *(note)*
5. **What a combined item is placed from.** Only where it is, is said. If from the center,
   it stops following what the first hung on. *(any, counted, note)*
6. **`gone` for what is there**: `false`, or left out. *(either, note)*
7. **What an undone creation is as of.** "As of the undo" is for what a version created.
   Undoing an undo's undo gives the first undo's version back, since the item was then
   already something. *Checks follow this.*
8. **Refused or lost.** What the canvas cannot make sense of is lost. A throw, an unknown
   core, an unknown handle from a core, a forbidden value from a core and an ended process
   are not placed. *(either, but nothing may be kept)*
9. **What a canvas accepts as a thing.** Nobody is said to refuse a path that does not start
   at `[0,0]`, or no path at all. *(note)*
10. **An impure core** given the same input twice, and **`{state: handle}`** giving the state
    or `{handle, state}`. *(either, note)*
11. **When a name exists**: whether `read` or `state` counts as a first request. *(note)*
12. **`"act"` is not in the table** of what the supervisor makes, and an application whose
    root is called `run` or `work` begins with a forbidden handle.
13. **Handles do not say which mounted application they are of.** A frame from another one
    may be known or not. *(note)*
14. **Combining an item twice, nothing, or with text that does not match; an id reused with
    other content; a retried `frame`; an odd `of`; values that are not JSON.** *(note)*

Request ids and mounts are still kept and are not handles, against the first "it is wrong
if" by the letter.

Still open from V6: number format and key order of canonical JSON (taken as
`JSON.stringify`, keys in UTF-16 order) and what "one letter" is.

## Worth knowing

State now holds everything ever placed. What an act saves does not grow, but what it takes
to work out and to send as state does, also on a canvas that looks empty.

## Not checked

- That state is kept in nothing but handles and names, and that the supervisor does not
  know what a canvas is. Seen from outside: an application of our own works the same, and
  a restart gives the same answers.
- What a core of the canvas is given for `args`.
- Cores that never return, do I/O, or change their inputs.
- Two supervisors on one journal, and an actor whose name is an empty string.
- A sync that fails, other than by a file size limit.
