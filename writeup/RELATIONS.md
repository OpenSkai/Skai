# Relations, and what time does to them

*Start here tomorrow. Written by the assistant, December 23, 2026.*

> "handles can only do something through a relation. x relates y to z."

## The finding

A **relation** takes two things and says whether they are related. A **function** is a
relation where each input has exactly one output.

```lean
def Relation (α β : Type) := α → β → Prop
```

- The unit is a **handle**, and it is static. x, y and z are all handles.
- A **crossing** is x run on y, leaving z. It is one time the relation held.
- The crossings of x in the log are everything we know about x so far.
- You can ask from any side by leaving a hole. "What did x make of y?" "What made z?" "What
  was made from y?" That is `search`.

## How it relates to time

`open X` gives "not there", and later gives a mark. One input, two outputs, so it is only a
relation. Now add how many times X's place has been changed:

```text
open  X          →  "not there", "a mark"       a relation
open  X, t = 0   →  "not there"                 a function
open  X, t = 1   →  "a mark"
```

**Time is what turns that relation back into a function.** [Time.lean](time/prototype/Time.lean) checks
this example.

| | Without t | With t |
|---|---|---|
| **`text`** | one output | one output |
| **`open`** | several | one output |
| **a person** | several | still several |

So these are not three kinds of thing. They are one kind, and the question is what has to
be known before the output is settled. For a person, we never have all of it.

## The tick

*A proposal from the end of the night. Not tested.*

The tick is a crossing that changes something.

- Nothing runs: no tick.
- Something runs and changes nothing: a line in the log, and no place is older.
- Something changes a place: that place ticks, and only that one.

So there is no single Skai tick. Each place has its own, and the log gives the order. Time
is the gap between an observer and a place: its ticks since they last looked. Looking
closes the gap. "When something references something. its time is 0."

Read next: Leslie Lamport, *Time, Clocks, and the Ordering of Events in a Distributed
System* (1978). See what is solved there already, and what trust adds, if anything.

## Be careful

**The cheap version is empty.** Use the position in the whole log as t, and everything is a
function, people too, because no position happens twice. It explains nothing. The t worth
having is the **smallest** one that still settles the output: only the places x reads.

**We never see that it is a function.** We see that it has not failed yet. That is the
person's point about trust: it is a projection of history, and not a property of x.

**What was checked is small.** Three crossings of `open` and two of a person, in Lean, and
the prototype's own log. None of it is a real system.

## To pick up

1. If a place changes and changes back, is t the same? By counting, no. By contents, yes.
2. Can the smallest t be found from the log, by looking at what had changed whenever the
   output did? If it can, nobody has to write the label.
3. `search` leaves a hole and asks the whole log. What is its t?
