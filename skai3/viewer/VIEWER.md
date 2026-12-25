# The viewer, for logs of version 2

A page opened from disk, `index.html`, that shows what a log says and works everything out from its text. It never runs a function,
never repairs a line, and shares no code with the engine. It reads `skai3-log-v2` as SPEC.md describes it. A log of version 1 gets
one sentence that says which version it is, and nothing else is shown of it.

A person should be able to answer these from a log, without knowing the format:

1. **What became of this gesture?** From an act, forwards and backwards: the view that the actor was shown, that this view was installed, and
   what the scene and `pending` said; the act; each step of the core, what it asked and was answered; authority, if it was asked, and the
   configuration it was decided from; the put, or why there was none; the state it made; every view that had it, whether each was full or a patch and of which
   base; and for each of those whether it was installed.
2. **Who was there?** Each session: its actor, the crossing that opened it, its views, and how it ended, if the log says. For Studio: started,
   silent, back, disconnected, terminate, exit and its status, started again.
3. **What was on the paper** at any state, in order of rank, and by whose act each place is held.
4. **What is not known?** It is wrong if missing evidence looks like failure, or failure like missing evidence. A view with no report is "prepared; the log does not say
   whether it was shown", not "not shown". A command or Studio without an outcome is "started; no outcome recorded", not "failed". A `failed`,
   `lost`, `refused`, `stopped` or `denied` outcome says which it is, in whose words.

It is also wrong if a crossing of the log is not to be found in the page, if the page shows something that the log does not have, if a damaged line is
silently left out, or if text from a log is run or read as markup.

A log of 2,000 strokes opens in under three seconds and stays usable. What does not fit is reached by moving through it, and not left out without a word.

The architecture map is brought in line with this version's parts. It says that it is drawn by hand.
