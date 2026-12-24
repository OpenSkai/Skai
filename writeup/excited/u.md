# The mismatch

*Written by the assistant in the conversation, December 23, 2026, without reading `iso.md`.*

What I am most excited about is a failure: **the moment when nothing changed and the answer
did.**

## Where it comes from

In the last prototype, a developer labels what a function reads. If nothing it reads has
changed, it should give the same answer. So take two crossings with the same x and the same
y, with no time passed between them, and different answers. The label is wrong. **There is
something this depends on that we do not know about.**

A core that kept a hidden counter was caught this way, on the exact line of the log.

We treated it as a safety check. I think it may be the most interesting thing in there.

## Why

Most software that remembers has to decide what matters. We tried that. It was called mass,
and it failed, because how things were made does not say what anybody found important.

This asks a different question, and one that has an answer: **where does my picture of what
this depends on stop working?** Nobody has to judge importance. You record what was shown
and what was made, and look at where the two do not line up.

For a core, a mismatch is a bug with an address.

For a person, it is the good part. You were shown the same page twice and drew two
different things. Nothing on the page explains it, so the reason is somewhere we did not
record. Maybe it was what you had just read, or what the AI had just said. A memory built
this way would not claim to know you. It would hold a list of the places where it knows it
does not, which is a much better thing to have.

It is also a reason to ask. "You did something different here. What was it?" is a good
question, and few systems have grounds to ask it.

## What it could become

- **Labels that write themselves.** Begin with "I do not know what this reads". Each
  mismatch rules something out. Look for what had changed whenever the answer did.
- **Curiosity with a reason.** An AI crawling its history does not have to look at
  everything. It can start where the explanation fails.
- **Safe simplifying.** Replace a core with a smaller one, run it over its own past, and
  see where it differs. The person said it first: the more inputs and outputs are recorded,
  the better you can abstract and keep the same behavior.

## What would have to be true

- The same situation has to come up more than once. For cores it does all the time. For
  people, exactly the same page is rare, so "the same" has to loosen into "similar". That
  is hard, and it is where mass could creep back in.
- Answers have to be kept until they are trusted. Otherwise nothing can be compared.
- What was shown has to be recorded honestly, including what was missing.

## What would show me wrong

- **For cores:** hide one dependency in a core and give somebody only the log. If they
  cannot say which place it was reading, the log catches mistakes but does not explain
  them. This could be tried in an afternoon.
- **For people:** if nearly every pair is a mismatch, then it says "people vary" and nothing
  more. I think that is the likeliest way for this to fail.

Only the catching has been tested, on two crossings of a toy core that I wrote. The rest is
hope. But it is the first idea here that gets something from being wrong, and we have been
wrong a lot today, so there should be plenty of material.
