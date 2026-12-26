# OLD and NEW, measured in turn

Apple M1 Pro, 10 cores, Darwin 24.6.0, Node v26.0.0. OLD is 858cf377b8ee84f0, NEW is efa37627f06139d5 (SHA-256).

## strokes-small

2026-12-25T04:58:25.701Z, 8 s. Load average before: 5.9 6.8 7.2, after: 5.7 6.8 7.2.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
|  | sync | plain sync | append 3500 bytes and sync, ms | 3.98 | 5.22 | 200 |
| 10 | OLD | first stroke after a start | request written → answer read, ms | 4.99 | 5.58 | 20 |
| 10 | OLD | stroke | request written → answer read, ms | 4.75 | 5.12 | 200 |
| 10 | OLD | stroke | bytes of the answer | 231 | 231 | 200 |
| 10 | OLD | stroke | bytes of the request(s) | 1177 | 1233 | 200 |
| 10 | OLD | stroke | syncs | 1 | 1 | 200 |
| 10 | OLD | stroke | bytes of log | 2696 | 2752 | 200 |
| 10 | OLD | stroke | entries in the log | 1 | 1 | 200 |
| 10 | NEW | first stroke after a start | request written → answer read, ms | 5.71 | 6.30 | 20 |
| 10 | NEW | first stroke after a start | request written → view or full look that has it read, ms | 5.71 | 6.30 | 20 |
| 10 | NEW | stroke | request written → answer read, ms | 4.70 | 5.64 | 200 |
| 10 | NEW | stroke | bytes of the answer | 154 | 154 | 200 |
| 10 | NEW | stroke | request written → view or full look that has it read, ms | 4.70 | 5.64 | 200 |
| 10 | NEW | stroke | bytes of the view or full look | 1333 | 1389 | 200 |
| 10 | NEW | stroke | bytes of the request(s) | 1322 | 1378 | 200 |
| 10 | NEW | stroke | syncs | 1 | 1 | 200 |
| 10 | NEW | stroke | bytes of log | 3363 | 3419 | 200 |
| 10 | NEW | stroke | entries in the log | 1 | 1 | 200 |
| 10 | OLD | first stroke after a start, then a full look | request written → answer read, ms | 5.01 | 5.48 | 20 |
| 10 | OLD | first stroke after a start, then a full look | request written → view or full look that has it read, ms | 10.11 | 11.61 | 20 |
| 10 | OLD | stroke, then a full look | request written → answer read, ms | 4.77 | 5.38 | 200 |
| 10 | OLD | stroke, then a full look | bytes of the answer | 231 | 231 | 200 |
| 10 | OLD | stroke, then a full look | request written → view or full look that has it read, ms | 8.88 | 10.83 | 200 |
| 10 | OLD | stroke, then a full look | full look alone, request → read, ms | 4.04 | 5.46 | 200 |
| 10 | OLD | stroke, then a full look | bytes of the view or full look | 20833.5 | 26112 | 200 |
| 10 | OLD | stroke, then a full look | bytes of the request(s) | 1177 | 1233 | 200 |
| 10 | OLD | stroke, then a full look | syncs | 2 | 2 | 200 |
| 10 | OLD | stroke, then a full look | bytes of log | 3130 | 3186 | 200 |
| 10 | OLD | stroke, then a full look | entries in the log | 2 | 2 | 200 |

## strokes-large

2026-12-25T04:58:33.620Z, 27 s. Load average before: 5.7 6.8 7.2, after: 6.3 6.8 7.2.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
|  | sync | plain sync | append 3500 bytes and sync, ms | 4.00 | 5.21 | 200 |
| 2000 | OLD | first stroke after a start | request written → answer read, ms | 5.50 | 6.74 | 20 |
| 2000 | OLD | stroke | request written → answer read, ms | 4.71 | 6.03 | 200 |
| 2000 | OLD | stroke | bytes of the answer | 233 | 233 | 200 |
| 2000 | OLD | stroke | bytes of the request(s) | 1177 | 1233 | 200 |
| 2000 | OLD | stroke | syncs | 1 | 1 | 200 |
| 2000 | OLD | stroke | bytes of log | 2716 | 2772 | 200 |
| 2000 | OLD | stroke | entries in the log | 1 | 1 | 200 |
| 2000 | NEW | first stroke after a start | request written → answer read, ms | 6.03 | 8.56 | 20 |
| 2000 | NEW | first stroke after a start | request written → view or full look that has it read, ms | 6.05 | 8.56 | 20 |
| 2000 | NEW | stroke | request written → answer read, ms | 4.70 | 7.06 | 200 |
| 2000 | NEW | stroke | bytes of the answer | 156 | 156 | 200 |
| 2000 | NEW | stroke | request written → view or full look that has it read, ms | 4.70 | 7.06 | 200 |
| 2000 | NEW | stroke | bytes of the view or full look | 1345 | 1401 | 200 |
| 2000 | NEW | stroke | bytes of the request(s) | 1326 | 1382 | 200 |
| 2000 | NEW | stroke | syncs | 1 | 1 | 200 |
| 2000 | NEW | stroke | bytes of log | 3393 | 3449 | 200 |
| 2000 | NEW | stroke | entries in the log | 1 | 1 | 200 |
| 2000 | OLD | first stroke after a start, then a full look | request written → answer read, ms | 5.52 | 8.48 | 20 |
| 2000 | OLD | first stroke after a start, then a full look | request written → view or full look that has it read, ms | 17.22 | 25.80 | 20 |
| 2000 | OLD | stroke, then a full look | request written → answer read, ms | 4.92 | 8.16 | 200 |
| 2000 | OLD | stroke, then a full look | bytes of the answer | 233 | 233 | 200 |
| 2000 | OLD | stroke, then a full look | request written → view or full look that has it read, ms | 16.43 | 22.32 | 200 |
| 2000 | OLD | stroke, then a full look | full look alone, request → read, ms | 11.22 | 15.88 | 200 |
| 2000 | OLD | stroke, then a full look | bytes of the view or full look | 2377851.5 | 2383148 | 200 |
| 2000 | OLD | stroke, then a full look | bytes of the request(s) | 1177 | 1233 | 200 |
| 2000 | OLD | stroke, then a full look | syncs | 2 | 2 | 200 |
| 2000 | OLD | stroke, then a full look | bytes of log | 3154 | 3210 | 200 |
| 2000 | OLD | stroke, then a full look | entries in the log | 2 | 2 | 200 |

## open-small

2026-12-25T04:59:05.041Z, 12 s. Load average before: 6.0 6.7 7.2, after: 7.5 7.0 7.3.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
|  | sync | plain sync | append 3500 bytes and sync, ms | 4.32 | 5.42 | 200 |
| 10 | OLD | open | start → first answer (stats), ms | 4.89 | 15.29 | 200 |
| 10 | OLD | open | full look alone, request → read, ms | 4.57 | 5.68 | 200 |
| 10 | OLD | open | start → first full look read, ms | 9.54 | 20.59 | 200 |
| 10 | OLD | open | bytes of the full look | 11978 | 11978 | 200 |
| 10 | NEW | open | start → first answer (stats), ms | 10.65 | 19.94 | 200 |
| 10 | NEW | open | opening a session, ms | 4.49 | 6.57 | 200 |
| 10 | NEW | open | full look alone, request → read, ms | 4.79 | 6.52 | 200 |
| 10 | NEW | open | start → first full look read, ms | 20.45 | 30.42 | 200 |
| 10 | NEW | open | bytes of the full look | 12054 | 12054 | 200 |

## open-large

2026-12-25T04:59:16.872Z, 45 s. Load average before: 7.5 7.0 7.3, after: 17.3 9.8 8.3.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
|  | sync | plain sync | append 3500 bytes and sync, ms | 5.43 | 23.47 | 74 |
| 2000 | OLD | open | start → first answer (stats), ms | 178.81 | 228.99 | 74 |
| 2000 | OLD | open | full look alone, request → read, ms | 16.29 | 33.56 | 74 |
| 2000 | OLD | open | start → first full look read, ms | 197.37 | 258.09 | 74 |
| 2000 | OLD | open | bytes of the full look | 2368966 | 2368966 | 74 |
| 2000 | NEW | open | start → first answer (stats), ms | 241.61 | 298.70 | 74 |
| 2000 | NEW | open | opening a session, ms | 5.50 | 23.81 | 74 |
| 2000 | NEW | open | full look alone, request → read, ms | 13.83 | 32.30 | 74 |
| 2000 | NEW | open | start → first full look read, ms | 261.64 | 344.77 | 74 |
| 2000 | NEW | open | bytes of the full look | 2378102 | 2378102 | 74 |

## memory-small

2026-12-25T05:00:01.908Z, 32 s. Load average before: 17.3 9.8 8.3, after: 32.2 14.5 10.1.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
|  | sync | plain sync | append 3500 bytes and sync, ms | 10.26 | 34.71 | 200 |
| 10 | OLD | 50 strokes | peak of the supervisor after the first full look, MiB | 3.9 | max 4.0 | 10 |
| 10 | OLD | 50 strokes | peak of the supervisor after the strokes, MiB | 8.3 | max 8.5 | 10 |
| 10 | NEW | 50 strokes | peak of the supervisor after the first full look, MiB | 4.5 | max 4.7 | 10 |
| 10 | NEW | 50 strokes | peak of the supervisor after the strokes, MiB | 8.7 | max 8.9 | 10 |
| 10 | NEW | 50 strokes | peak of the worker after the first full look, MiB | 2.7 | max 2.8 | 10 |
| 10 | NEW | 50 strokes | peak of the worker after the strokes, MiB | 8.5 | max 8.8 | 10 |
| 10 | OLD | 50 strokes, a full look after each | peak of the supervisor after the first full look, MiB | 3.9 | max 3.9 | 5 |
| 10 | OLD | 50 strokes, a full look after each | peak of the supervisor after the strokes, MiB | 9.1 | max 9.7 | 5 |

## memory-large

2026-12-25T05:00:34.200Z, 31 s. Load average before: 32.2 14.5 10.1, after: 36.5 17.1 11.2.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
|  | sync | plain sync | append 3500 bytes and sync, ms | 5.14 | 9.46 | 200 |
| 2000 | OLD | 50 strokes | peak of the supervisor after the first full look, MiB | 68.8 | max 72.0 | 10 |
| 2000 | OLD | 50 strokes | peak of the supervisor after the strokes, MiB | 69.4 | max 73.2 | 10 |
| 2000 | NEW | 50 strokes | peak of the supervisor after the first full look, MiB | 84.9 | max 85.8 | 10 |
| 2000 | NEW | 50 strokes | peak of the supervisor after the strokes, MiB | 85.1 | max 86.4 | 10 |
| 2000 | NEW | 50 strokes | peak of the worker after the first full look, MiB | 2.6 | max 2.8 | 10 |
| 2000 | NEW | 50 strokes | peak of the worker after the strokes, MiB | 8.4 | max 9.0 | 10 |
| 2000 | OLD | 50 strokes, a full look after each | peak of the supervisor after the first full look, MiB | 68.8 | max 71.7 | 5 |
| 2000 | OLD | 50 strokes, a full look after each | peak of the supervisor after the strokes, MiB | 85.3 | max 88.7 | 5 |

## burst

2026-12-25T05:01:05.630Z, 22 s. Load average before: 36.5 17.1 11.2, after: 43.5 20.0 12.3.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
|  | sync | plain sync | append 3500 bytes and sync, ms | 4.92 | 10.88 | 200 |
| 10 | NEW | first stroke after a start | request written → answer read, ms | 6.24 | 9.94 | 20 |
| 10 | NEW | first stroke after a start | request written → view or full look that has it read, ms | 6.24 | 9.94 | 20 |
| 10 | NEW | burst of 50 acts | written → last answer read, ms | 284.87 | 377.19 | 20 |
| 10 | NEW | burst of 50 acts | written → view with all of it read, ms | 289.97 | 383.91 | 20 |
| 10 | NEW | burst of 50 acts | views | 2 | 2 | 20 |
| 10 | NEW | burst of 50 acts | bytes of all views | 59620 | 59620 | 20 |
| 10 | NEW | burst of 50 acts | bytes of the request(s) | 114547 | 114547 | 20 |
| 10 | NEW | burst of 50 acts | syncs | 51 | 51 | 20 |
| 10 | NEW | burst of 50 acts | bytes of log | 195539 | 195539 | 20 |
| 10 | NEW | burst of 50 acts | entries in the log | 51 | 51 | 20 |
| 2000 | NEW | first stroke after a start | request written → answer read, ms | 7.36 | 13.43 | 20 |
| 2000 | NEW | first stroke after a start | request written → view or full look that has it read, ms | 7.36 | 13.43 | 20 |
| 2000 | NEW | burst of 50 acts | written → last answer read, ms | 286.71 | 562.07 | 20 |
| 2000 | NEW | burst of 50 acts | written → view with all of it read, ms | 291.67 | 576.40 | 20 |
| 2000 | NEW | burst of 50 acts | views | 2 | 2 | 20 |
| 2000 | NEW | burst of 50 acts | bytes of all views | 59859 | 59859 | 20 |
| 2000 | NEW | burst of 50 acts | bytes of the request(s) | 114747 | 114747 | 20 |
| 2000 | NEW | burst of 50 acts | syncs | 51 | 51 | 20 |
| 2000 | NEW | burst of 50 acts | bytes of log | 196433 | 196433 | 20 |
| 2000 | NEW | burst of 50 acts | entries in the log | 51 | 51 | 20 |

## undo

2026-12-25T05:01:28.256Z, 21 s. Load average before: 43.7 20.5 12.5, after: 38.1 20.7 12.8.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
|  | sync | plain sync | append 3500 bytes and sync, ms | 5.04 | 13.20 | 200 |
| 2000 | NEW | first stroke after a start | request written → answer read, ms | 6.22 | 19.34 | 20 |
| 2000 | NEW | first stroke after a start | request written → view or full look that has it read, ms | 6.22 | 19.34 | 20 |
| 2000 | NEW | undo of a stroke (1 place) | request written → answer read, ms | 5.77 | 13.49 | 200 |
| 2000 | NEW | undo of a stroke (1 place) | bytes of the answer | 157 | 157 | 200 |
| 2000 | NEW | undo of a stroke (1 place) | request written → view or full look that has it read, ms | 5.77 | 13.49 | 200 |
| 2000 | NEW | undo of a stroke (1 place) | bytes of the view or full look | 195 | 195 | 200 |
| 2000 | NEW | undo of a stroke (1 place) | bytes of the request(s) | 343 | 343 | 200 |
| 2000 | NEW | undo of a stroke (1 place) | syncs | 1 | 1 | 200 |
| 2000 | NEW | undo of a stroke (1 place) | bytes of log | 5299 | 5387 | 200 |
| 2000 | NEW | undo of a stroke (1 place) | entries in the log | 1 | 1 | 200 |
| 2000 | NEW | undo of an erase of 1 | request written → answer read, ms | 5.86 | 14.74 | 200 |
| 2000 | NEW | undo of an erase of 1 | bytes of the answer | 157 | 157 | 200 |
| 2000 | NEW | undo of an erase of 1 | request written → view or full look that has it read, ms | 5.86 | 14.90 | 200 |
| 2000 | NEW | undo of an erase of 1 | bytes of the view or full look | 1337 | 1399 | 200 |
| 2000 | NEW | undo of an erase of 1 | bytes of the request(s) | 343 | 343 | 200 |
| 2000 | NEW | undo of an erase of 1 | syncs | 1 | 1 | 200 |
| 2000 | NEW | undo of an erase of 1 | bytes of log | 5261 | 5261 | 200 |
| 2000 | NEW | undo of an erase of 1 | entries in the log | 1 | 1 | 200 |
| 2000 | NEW | undo of an erase of 100 | request written → answer read, ms | 7.67 | 18.23 | 200 |
| 2000 | NEW | undo of an erase of 100 | bytes of the answer | 157 | 157 | 200 |
| 2000 | NEW | undo of an erase of 100 | request written → view or full look that has it read, ms | 7.99 | 18.50 | 200 |
| 2000 | NEW | undo of an erase of 100 | bytes of the view or full look | 118628.5 | 119039 | 200 |
| 2000 | NEW | undo of an erase of 100 | bytes of the request(s) | 343 | 343 | 200 |
| 2000 | NEW | undo of an erase of 100 | syncs | 1 | 1 | 200 |
| 2000 | NEW | undo of an erase of 100 | bytes of log | 36564 | 36564 | 200 |
| 2000 | NEW | undo of an erase of 100 | entries in the log | 1 | 1 | 200 |

## runaway

2026-12-25T05:01:49.229Z, 44 s. Load average before: 38.1 20.7 12.8, after: 40.8 24.0 14.4.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
|  | sync | plain sync | append 3500 bytes and sync, ms | 4.84 | 6.71 | 270 |
| 10 | NEW | first stroke after a start | request written → answer read, ms | 6.53 | max 12.08 | 9 |
| 10 | NEW | stroke, the worker being there | request written → answer read, ms | 4.79 | 6.27 | 216 |
| 10 | NEW | stroke, the worker being there | bytes of log | 2721.5 | 2784 | 216 |
| 10 | NEW | stroke, the worker being there | syncs | 1 | 1 | 216 |
| 10 | NEW | a core that is stopped, and a stroke of somebody else sent with it | request written → answer that it was stopped, ms | 2009.40 | max 2012.95 | 9 |
| 10 | NEW | a core that is stopped, and a stroke of somebody else sent with it | both written → answer to the stroke, ms | 2019.03 | max 2022.05 | 9 |
| 10 | NEW | a core that is stopped, and a stroke of somebody else sent with it | answer that it was stopped → answer to the stroke, ms | 9.10 | max 9.63 | 9 |
| 10 | NEW | a core that is stopped, alone | request written → answer that it was stopped, ms | 2007.09 | max 2010.09 | 9 |
| 10 | NEW | stroke, half a second after a core was stopped | request written → answer read, ms | 14.79 | max 20.57 | 9 |
| 10 | NEW | stroke, half a second after a core was stopped | bytes of log | 2776 | max 2776 | 9 |
| 10 | NEW | stroke, half a second after a core was stopped | syncs | 1 | max 1 | 9 |
| 10 | NEW | a core that is stopped, and a stroke of somebody else sent with it | more than with a worker that was there, by the medians, ms | 4.31 | | |
| 10 | NEW | stroke, half a second after a core was stopped | more than with a worker that was there, by the medians, ms | 10.00 | | |

## queue

2026-12-25T05:02:33.521Z, 37 s. Load average before: 40.8 24.0 14.4, after: 32.7 24.0 14.8.

| canvas | program | what | number | median | p95 | samples |
|--:|---|---|---|--:|--:|--:|
| 10 | NEW | first stroke after a start | request written → answer read, ms | 5.51 | max 5.51 | 1 |
|  | sync | plain sync | append 3500 bytes and sync, ms | 4.20 | 8.45 | 200 |
| 10 | NEW | a stroke behind an act of about 10 ms | the act ahead, when alone, ms | 14.37 | 18.03 | 200 |
| 10 | NEW | a stroke behind an act of about 10 ms | the stroke, when alone, ms | 4.74 | 7.58 | 200 |
| 10 | NEW | a stroke behind an act of about 10 ms | both written → answer to the stroke, ms | 19.43 | 24.75 | 200 |
| 10 | NEW | a stroke behind an act of about 10 ms | queue delay: the stroke behind less the stroke alone, ms | 14.50 | 19.27 | 200 |
| 10 | NEW | a stroke behind an act of about 10 ms | queue delay less the act ahead when alone, ms | 0.03 | 4.47 | 200 |
| 10 | NEW | a stroke behind an act of about 10 ms | answer to the act ahead → answer to the stroke, ms | 4.91 | 7.96 | 200 |
| 10 | NEW | a stroke behind an act of about 50 ms | the act ahead, when alone, ms | 52.82 | 55.23 | 60 |
| 10 | NEW | a stroke behind an act of about 50 ms | the stroke, when alone, ms | 4.69 | 7.91 | 60 |
| 10 | NEW | a stroke behind an act of about 50 ms | both written → answer to the stroke, ms | 57.42 | 63.97 | 60 |
| 10 | NEW | a stroke behind an act of about 50 ms | queue delay: the stroke behind less the stroke alone, ms | 52.51 | 58.35 | 60 |
| 10 | NEW | a stroke behind an act of about 50 ms | queue delay less the act ahead when alone, ms | 0.05 | 5.28 | 60 |
| 10 | NEW | a stroke behind an act of about 50 ms | answer to the act ahead → answer to the stroke, ms | 4.91 | 9.01 | 60 |
| 10 | NEW | a stroke behind an act of about 200 ms | the act ahead, when alone, ms | 196.10 | 204.61 | 20 |
| 10 | NEW | a stroke behind an act of about 200 ms | the stroke, when alone, ms | 4.63 | 6.52 | 20 |
| 10 | NEW | a stroke behind an act of about 200 ms | both written → answer to the stroke, ms | 200.70 | 248.82 | 20 |
| 10 | NEW | a stroke behind an act of about 200 ms | queue delay: the stroke behind less the stroke alone, ms | 196.01 | 244.35 | 20 |
| 10 | NEW | a stroke behind an act of about 200 ms | queue delay less the act ahead when alone, ms | -0.01 | 40.60 | 20 |
| 10 | NEW | a stroke behind an act of about 200 ms | answer to the act ahead → answer to the stroke, ms | 4.91 | 5.91 | 20 |

## What the numbers leave out

- OLD sends no views. A page of OLD can draw its own stroke from the answer alone: that is the row "stroke", one sync. To be shown a state, whoever made it, it can only ask for a full look: that is "stroke, then a full look", and that look is a crossing that OLD syncs too. NEW sends its view without being asked.
- Times are from just before the request is handed to the pipe until Node has read the chunk with the end of the line. Making the request, and parsing and checking what came, are not in them. Node's own reading of the pipe is, and for a large look that is part of the number. Node's pipes are local sockets, which hold less than an ordinary pipe. Nothing here is drawn on a screen.
- The next stroke is sent when the one before was answered, shown and reported. A person draws one in a second or so, when the processor may have slowed down or its caches be cold. That is not in the numbers.
- Syncs are what each program says of itself. The bytes were compared with the size of the file. `stats` is asked between acts, of both, outside of the times.
- NEW's bytes and syncs for a stroke have one report in them, the one for the view before: it is written with the next act. OLD has no reports.
- NEW's act has the scene in it, with a small view and brush and no pending requests, except in the burst, where each act names those before it. OLD's act has none of this.
- The strokes at 10 are drawn with 12 to 21 on the canvas. Every block starts the program anew on a copy of the same log. The first stroke after a start is listed by itself, and the second is not listed, for both.
- Opening: the log was just written, so it is in memory. Reading it from a cold disk is not in the numbers. Making the process is. NEW writes a `boot` when it opens, and a session after that. The first full look is asked for after the first answer, and for NEW after its session was opened.
- Memory is `phys_footprint_peak`, the kernel's record for the life of a process, as `footprint` prints it. It leaves out the program's own code and other clean pages of files. OLD runs its cores in its one process, so its number has in it what is in the worker's in NEW. When Go collects garbage changes it from run to run.
- A burst is one write on one connection. NEW takes its requests in order, so a report of the first view waits behind the acts. The report of the last view is not in its bytes; that of the view before the burst is.
- Undo: the bytes of log are the whole entry, with the report of the view before in it.
- Starting a worker cannot be seen from outside. What is shown is how much longer a stroke takes than with a worker that was there, and compiling the canvas again is in it. For the stroke sent with the stopped core it is counted from the answer that says so. What NEW does before that answer is in the time until that answer, and a worker that is started at once is not waited for by the stroke half a second later. Both actors are on one connection.
- Queue delay is the wait behind one act on the same connection. The act ahead takes its time in the worker and in a sync of its own. It was measured alone just before and after, as was the stroke.
- The canvas of `queue` begins with 10 strokes and gets three more for each sample. That of `runaway` begins with 10 and gets about thirty.
- p95 is the smallest sample that 95 in 100 are not above. With fewer than 20 samples the largest is shown instead.

## About this file

- The logs are still in raw.logs. The part `clean` removes them

