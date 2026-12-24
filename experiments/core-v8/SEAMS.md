# Seams in V8, second round

Worst first. "Inside" is `cmd/skai/inside.cjs`, the half of the supervisor in the
application's process. Every example under the first heading is a passing test in
`cmd/skai/wrong_test.go`. A slow second version in `cmd/skai/model_test.go`, which
compares full pictures of the canvas, agrees with it on 5,000 random acts by three
actors, so these are the rules' answers.

## Where racing or undo is wrong for a person

Nearly all of these have one cause: a place is relative, and moving what a thing hangs on
does not count as changing the thing. The first is new in what it leaves behind.

**1. What hangs on a combined thing is left behind.** The AI hangs a note on your stroke.
You combine the stroke into a char and move the char by 500. The note stays, because it
hangs on the stroke, which is gone and cannot move. Had you moved the stroke, the note
would have come along. *Change:* hang the combined things on what they became, in the
same version. They are being set there anyway.

**2. Undoing a combine moves part of it.** a is at 100, and b hangs on the AI's q at 110.
You combine a and b. The AI moves q by 500, and the char stays. You undo the combine: a
is at 100 and b is at 610. The change in 1 does not help, since
b must come back exactly as it was.

**3. Undo puts a thing where it never was.** a hangs on b, at 10. You move a to 50 from
the center, the AI moves b by 500, and you undo. a is at 510. It had been at 10 and 50.
"Exactly what it was before" is true of the item and false of what you see.

**4. A combine lands on things that had come apart.** The AI sees two strokes 10 apart
and combines them into a char. Meanwhile you moved what one of them hangs on by 500. It
lands, and the char is 510 wide. This is the second "it is wrong if": it landed on
something the AI would say had changed.

**5. A removed thing still ties others together.** low hangs on middle, middle on top.
You remove middle. Moving top still moves low, and hanging top on low is lost as "placed
from itself", with nothing on the screen to explain either.

**6. Somebody loses though what they changed had not.** You hang a on b while the AI
hangs b on a. The second is lost, and `now` gives back the `last` the AI sent. In the
same way, you cannot undo moving a off b once the AI has hung b on a.

**7. Smaller ones.** Both remove a, and the second is told it lost. You cannot undo or
move what you just drew without a new frame.

## What does not lead back

- **A thing does not say who put it back.** The AI draws a, you remove it and undo that.
  a's `last` is the AI's drawing again, so from a nothing leads to you. Undo restoring
  `last` is what makes repeated undo work, and this is its price. Your acts are in the
  history of versions, and an undo version names what it undid.
- **`place` by name still forgets the maker.** `copy` leads to them, but nothing makes an
  actor use it: once recorded, a named part and one sent along are the same handle, so
  the canvas cannot tell that the thing was not the actor's own.
- **A run is among nobody's parts.** Core runs and landings are recorded, but you must
  work out their names to read them.
- **Following every part finds too much.** A version and a frame both lead to the whole
  history. To find who made one thing you must know which part of a version is the act
  and which part of a run is the output (`makers` in `main_test.go`).

## Where the design resisted

- **What a `last` names had to be worked out.** An act gives a version, and the canvas
  asks which item that version is the `last` of (`named` in `canvas.js`). A combine is
  the `last` of the new item and of those it left gone, so the one still there wins.
- **Any handle can look like a version.** Before believing one, the canvas walks back
  from the current version to it. That grows with how far back it is.
- **The canvas needs its beginning, and a core is not told it.** It follows the first
  item's `from` to the end (`center`).
- **Nothing ever leaves, so work grows with the history,** not with what can be seen.
  What is saved does not. A frame and a stroke took 12 ms with 2,000 items, and undoing
  the first of them 37 ms, since an old state is built again from the beginning.
- **Undo does not say what to undo next.** After an undo, your newest version is the undo,
  and undoing that brings the change back. To walk back, whoever presses undo must keep
  its own list.
- **How cores make marks.** There is no mark core, but `char` makes marks from its
  alphabet. So a core's parts may be `{value, parts}`, as an actor's may.
- **Nobody checks a mark until a char is made of it,** so a bad path can be placed.

## Readings I chose

- `now` covers every item an act names: what it changes, copies, leans on, or what the
  version it wants to undo had changed. That includes acts lost for another reason, such
  as undoing somebody else's version. An act with the wrong number of parts names nothing.
- `from` may not name a thing that is gone, even for a move of something that already
  hangs on it. Leaving `from` out works.
- A version writes `from` even when it is the center.
- An actor begins with its first `frame`. `read` and `state` record nothing.
- `frame` is not remembered by id: a retry gives the present frame. One lost in a crash
  must be asked for again, and is the same handle if nothing changed.
- `saved` on a frame says whether the record holding it has been synced.
- A throw, an unknown core, or a state that is not JSON is a lost act. A process that
  dies is a refusal, and the same request can run again.
- Unknown fields in what an actor sends, `scale` for example, are kept and ignored.
- Replies are still kept by request id for exact retries. They are neither handles nor
  names, but the state does not depend on them.
- The journal header did not change, so a journal from the first round is not refused by
  its header, and does not work.

## Line count

| | V7 | V8, first round | V8 now |
|---|---|---|---|
| Go, without `main.go` or the projection | 710 | 734 | 696 |
| JavaScript half | 182 | 217 | 220 |
| Projection | 134 | | |
| Canvas application, without the alphabet | 166 | 292 | 316 |

The supervisor lost its record of who was given what. In the canvas, attaching things
again and the difference between two states went away. `copy`, following a combined thing
for `now`, and checking what a `last` names took more than that.
