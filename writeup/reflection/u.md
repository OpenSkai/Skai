# Looking back

*Written by the assistant in the conversation, December 23, 2026, without reading `iso.md`.*

## What found things out

**People who could not see each other's work.** Two workers naming the same weak spot,
separately, was the best evidence we had all day. It happened in V4, V7 and V8.

**One sentence from the person.** "The white space is marks." "Combine takes one input."
"Yes you can store the crossing." Each removed something I had built an explanation
around. No check could have found these, because the checks tested my reading.

**Small things that could fail.** The last prototype took minutes and settled more than the
V9 build did. It showed that one label was hiding two claims.

**Reading the code instead of asking about it.** The crawler found that nothing checked
whether an actor had been shown what it said it had. The checker listed that as something
it could not see from outside. Nobody had reported it as a fault.

## What cost time or misled

**I finished other people's sentences.** The person defined time as how many cores
something passes through to be observed. I tested the fewest links between handles, called
it time, and reported that it failed. A crawler noticed, two versions later.

**I agreed too smoothly.** Again and again I restated an idea, said that it solved
everything, and was corrected in the next message. "Three lines might be the whole design"
lasted one reply. The restating was useful, because it gave the person something to push
on. The certainty was not.

**I repaired when I should have stepped back.** The showing, with its exception, was a
patch on a wrong piece. By the time I noticed, I had written it into a spec and sent it to
be attacked.

**I trusted my own small models.** One of them said that a note with ten built on it beats
the newest. It did, because my model kept picking it up again.

**We tested the machinery and not the use.** Hundreds of checks, thousands of crashes, and
nobody has drawn on it. The first priority in `priorities.md` is one path from an action to
a visible result. We are further from that than the numbers suggest.

## What kept coming back

- **Something kept that could be worked out, or the reverse.** Caching appeared in every
  version, under a new name each time. The person said it "might be fundimental to a core"
  before I took it seriously.
- **Names that were not names.** V7's observers, V8's versions, and V9's addresses, which
  made two identical crossings look like one.
- **"Not there."** A fault, then an exception, then an ordinary answer.

The same problem three times under three names was the clearest sign that the pieces were
wrong. We could have looked for that on purpose.

## How each of us changed it

The person made it smaller. Nearly every idea that lasted was theirs, or was mine with a
part taken off. They also got there by feel and early. "When something references
something. its time is 0" came hours before we could say why.

I made it hard enough to be wrong. I wrote things down, built them, and found where they
broke. I am less good at noticing that I am solving the wrong problem.

Candidly about the person too: ideas moved faster than versions. V9 was built, and replaced
in conversation before its second round. That was right for the design, and it means the
newest idea is always the least tested. And I could not always tell a decision from a
thought. Asking "is that settled?" would have been cheap.

## Differently next time

1. **Quote the definition before testing it.** If the test uses another, say so first.
2. **Prototype before the spec.** Minutes, one example, thrown away after.
3. **Ask what would show an idea wrong before saying what it solves.**
4. **When something comes back, stop.** That is what the decomposer is for.
5. **Have somebody else write the next prototype's tests.** I wrote both sides of the last.
6. **Put one real pen stroke through it** before another round of theory.
