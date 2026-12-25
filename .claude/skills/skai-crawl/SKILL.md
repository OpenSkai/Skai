---
name: skai-crawl
description: Ask an independent reader one question about code, a build or the project's history, answered with quoted lines. Use instead of asking a worker about its own work, and before trusting a claim about what code does.
argument-hint: <question> [where to start]
---
Find out: $ARGUMENTS

Start the `skai-crawler` agent with the question, where to start, and how many things it
may open. Several questions about the same thing can go in one message.

- Ask something a line can answer. "What decides that an answer is not cached?" and not "Is
  the caching correct?"
- Do not tell it what you expect or hope.
- When it is back, open a few of the lines it quotes. Then decide what they mean, and tell
  the user which part is a quoted line and which is your judgement.
