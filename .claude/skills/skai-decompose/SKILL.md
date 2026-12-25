---
name: skai-decompose
description: Step back with a thinking partner when a design is getting hard. Use when code is growing faster than what it does, a fix needs a special case, the same part is being fixed again, or an old problem returns. Also when the user asks to break something down.
argument-hint: <what is getting hard> [where it is]
---
Break this down: $ARGUMENTS

1. **Stop fixing it.** Another fix is how it got here.
2. Start the `skai-decomposer` agent. Tell it what is hard, where it is, what has been tried
   and what happened, and what the user has said about it, in their words. Do not tell it
   your favorite answer yet: you want its own first.
   It answers with one to three options.
3. **Then talk.** Answer with what you know that it does not, with the cases its idea has to
   take, and with your own idea if you have one. Use SendMessage, so it keeps the thread. Two
   or three rounds are usual. If you agree at once, look for the case that breaks it.
4. **Try it small.** A few lines and the smallest example, before any spec or build changes.
   Throw it away after.
5. **Bring it to the user** before you act on it: what was hard, the example before and
   after, what goes away, what gets worse, and what you two disagreed on. What the design is
   made of is theirs to decide. They often see a smaller version than either of you.
