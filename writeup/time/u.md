# Time

*Written by the assistant in the conversation, December 23, 2026, without reading `iso.md`.*

**Time at a place is how many crossings have changed that place.** It is not a clock. If
nothing has written to a place, no time has passed there, however busy everything else is.

## The pieces it stands on

- **A handle is static.** A mark, a letter, the code of a core.
- **A relation is a crossing.** x is run on y and leaves z. "A relation is the crossing
  point between something static becoming dynamic."
- **The log stores crossings,** and is only added to. State is what they left, and is
  overwritten in place. Replay reads the crossings and runs them again.

So the log has an order, and order is the only time there is. Everything below is a way of
counting along it.

## The equation

```text
same(x, y, t)  →  how much to trust that z comes out the same
t = how many crossings have changed what x reads
```

- **Caching:** t is 0, so reuse z.
- **A race:** somebody lands when t is no longer 0 for what they reached for. They lose.
- **"Not there":** a true answer at that point in the log. It arriving later is time passing.

"Always gives the same output" is not something x can know about itself. It is a claim.
History supports it or breaks it, and one mismatch is enough to break it. For now the
developer makes the claim, as a label: *this is everything x reads*.

## How it got here

1. "I want time to be a projection of whats important now."
2. "The amount of cores something needs to go through to observe something."
3. "Time is whats relative... when something references something. its time is 0."
4. **V7 tested a different definition.** I used the fewest links between two handles, mixed
   with mass, and did not say I had changed it. It failed. Definition 2 was never tested.
5. Relations, then crossings, then the log. My two labels, "replays" and "repeats", became
   one when time was made "a parameter in the similarity equation".

Number 3 was nearly the answer, hours early. You are at time 0 with what you are looking
at, until something changes it.

## What was tested

A prototype of 49 lines, in `prototype/`:

- 11,044 crashes, one after each line of the log in 20 random games, then replayed and
  carried on. None ended differently.
- A core labelled as repeating that did not was caught on replay, at its line.
- Pairs of `open` on the same place gave the same answer 77% of the time when fewer than 30
  crossings lay between them, and 26% when 300 or more did. With no write to that place in
  between: 26,056 of 26,056.

**Do not read too much into that last one.** `open` reads one place, so it had to be so. It
shows that the log can tell the right clock from the wrong one. It does not show that real
things have such a simple clock. I wrote the code and the tests, and nobody else has tried
to break either.

## What is open

- **The prototype decides races by comparing contents, not by counting writes.** If
  something changes and changes back, contents say nothing happened and t says 2. Nobody
  has decided which is right.
- **What does a person read?** More than the view we showed them. For a person, t = 0 does
  not mean the same answer again.
- **Reads of many places.** A view reads every mark on the page. Its t is the sum of
  theirs, or the largest, or something else.
- **How much to trust** is not a number yet. The equation has a shape and no formula.
- **The log is long.** 60 steps made about 1,100 crossings, mostly `open`.
- **The labels are not in the log.** They should be crossings too: we claimed this of x.
- **Distance and importance** started in the same thought as time. Mass was dropped. Trust
  must not become mass again: it counts whether things matched, not what they are worth.
