# Measuring version 1 and version 2 alike

`measure.js` (Node, no packages) compares two builds of skai3 over their pipes. `OLD` is the engine of version 1, which [HISTORY.md](../../HISTORY.md) says how to build, `NEW` that of SPEC.md. It checks nothing and
decides nothing: it prints numbers, the raw samples go to a file, and it says what it did.

The same trace for both: a canvas of 2,000 strokes, then ordinary strokes of 60 points each, one actor, sent one at a time by a page that keeps up. The points are the
same bytes for both. The two are measured in turn, in short blocks (old, new, new, old, …), so that whatever else the computer does meets both alike.

For each program, at 10 and at 2,000 strokes:

- from the request being written to the answer being read; and to the view that has it being read, where there is one (OLD has none: say what a page did instead, and measure that);
- syncs and bytes of log for each stroke, the reports of installed views counted in;
- time to open, from start to the first answer; time to the first full look, and its size;
- peak memory of the supervisor and, for NEW, of the worker, each by itself.

For NEW also:

- a burst of 50 acts sent without waiting: syncs, views, bytes;
- undo of an act that changed 1 place, and of one that changed 100, on 2,000 strokes: bytes of its patch and of its log entries;
- a core that runs until it is stopped: when its answer comes, when the next act of somebody else is answered, and how long starting the next worker takes;
- queue delay: how long an act waits behind another that takes a known time, measured apart from the time it takes itself.

And a plain sync of 3,500 bytes to a file, in turn with the rest, since most of an answer's time is that.

Medians and 95th percentiles of at least 200 samples where one takes under 20 ms, and what fits in the time where it takes longer, with the number of samples. The whole of
it fits in parts of about a minute that can be run one after the other. Logs go to a folder that is removed at the end.
