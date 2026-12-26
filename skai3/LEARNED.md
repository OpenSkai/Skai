# What building version 4 showed

Written by the orchestrator, who wrote the spec and the glue between the parts, and judged. Isolated workers attacked the spec, built the engine and
Studio's side, and wrote a suite for each without seeing the build (the engine's began from version 3's suite). [DIRECTIONS.md](DIRECTIONS.md) has what they were told. What version 3 showed is in
[LEARNED-v3.md](LEARNED-v3.md); its engine is in git: see [HISTORY.md](../HISTORY.md).

## Does it do what the spec says?

| | First time on the real build | Now |
|---|---|---|
| Engine, independent suite | 140 of 143 | 147 of 147 |
| Page (`ink.js`), independent suite | 244 of 296 | 302 of 302 |
| Situations kept from version 3's builders, rewritten | 11 of 11 | 11 of 11 |
| Engine's own Go tests; with the race detector | pass | 89 pass, 3 skipped on purpose; 76 with the race detector |
| Viewer | 26 of 28, 2 skipped for want of logs | 28 of 28 |
| Real window, real engine (`scripts/skai4-studio.sh`) | Studio did not know it was supervised | 29 of 29 |
| Launcher (`scripts/skai4-launcher.sh`), 11 through `open` and 6 started directly | counted three processes, there are four | 17 of 17 |

Of the 55 failures in the first two rows, one was the build's: `verify` blamed crossing 41 for a fault in 49. The rest came from the spec. It did not say that an answer comes before a view that has the act,
what `unresolved` does to the paper, what `busy` counts, or what answer a line gets that is nested too deep to read. For the last two the spec was made to say what the engine did.

## Measured

`measure/`, Apple M1 Pro, version 3's engine and this one in turn on the same strokes of 60 points; [RESULTS.md](measure/RESULTS.md) has all of it. An audio program was open, and other work
raised the load from 6 to over 30 during the later parts. Medians, with the 95th percentile in brackets.

| At 2,000 strokes | Version 3 | Version 4 | Target |
|---|---|---|---|
| Request to answer, without the page | 4.71 ms (6.03) | 4.70 ms (7.06) | under 10 ms, from pen up |
| Request to a view that has it | 16.4 ms (22.3), by asking for a full look | 4.70 ms (7.06) | |
| Bytes of that view | 2.4 MB | 1.3 kB | |
| Syncs for a stroke | 1, and 1 more for the look | 1, view and report counted in | 1 |
| Log for a stroke | 2.7 kB | 3.4 kB | under 4.5 kB |
| Start to first full look | 197 ms | 262 ms | |
| Peak memory | 69 MiB, or 85 with a full look after each stroke | 85 MiB, and 8 for the worker | |

- Syncs are the engine's own count. Recovery writes, which happen only when Studio ends with something unanswered, are not in it.
- 50 acts at once: 51 syncs and 2 views. The target was one for each act and at most one for each installed view.
- Undo of one place sends 195 bytes, or 1.3 kB if a stroke comes back; of 100 places, 119 kB.
- A core that never ends is stopped after 2.01 s, and a stroke waiting behind it is answered 9 ms later. Starting the next worker adds 4 to 10 ms. (On 10 strokes, as is the next line.)
- Waiting behind another act costs what that act takes and by the medians nothing on top. The 95th percentile behind an act of 200 ms was 41 ms more.
- A plain sync took 4.0 ms beside these strokes, so most of an answer is still the disk.
- **In the real window**, 24 strokes with simulated mouse events, pen up to answer: 6, 10 and 6 ms median in three runs (p95 11, 18 and 8). The 10 was with other work running, and does
  not meet the target of under 10. Pen up was not measured on 2,000 strokes, nor for version 3, so the plan's comparison is complete only for the engine. Frames while drawing came every 10 to 17 ms.

## What held

- **One kind of record.** Sessions, views, reports, decisions, the configuration and Studio's own process went into the same log as crossings.
- **Configuration as an input** made decisions repeatable. `verify` now runs `authority` again. Version 3 had to believe it.
- **An act names the view it was made from.** That is also the report that the view was installed, so a page that keeps up costs one sync.
- **The page's rules in one part without a window or clock** (`ink.js`). That is why 302 checks could go through hundreds of thousands of orders of events.

## What I had to reconsider

- **Two suites that pass do not make a system.** `SKAI_SUPERVISED=1` was in Studio's contract and not in the engine's. Both sides passed everything, since Studio's stand-in set it.
  The first real start failed. A sentence about two parts has to be in both contracts, or in one that both have.
- **A stand-in hides what it lacks.** It had no worker process, so a test of processes expected three.
- **"Saved" had two meanings**: may Studio quit, and is it all in the log. The page could say it with a stroke kept only in the recovery file.
- **The viewer found what the tests passed.** Some strokes in the window runs had one stray point. The checks compare what was drawn with what was saved, and it was in both. With the mouse left
  alone there was none in 34 strokes. The likely cause is the person's own mouse over the test window. It is not proven.

- **The first whole run of `check.sh` failed**, on time: the viewer's deliberately slow second version takes minutes on a log of 6,500 crossings. Two such logs are now compared with the
  engine instead, and the test names them.

## Simpler and more complicated than expected

The engine is 4,160 lines of Go without tests; version 3 was 2,364. Studio's side is 967 lines of Swift and JavaScript, and the script that checks it 469. What was added is process ownership, sessions,
views and patches, a worker, recorded authority and a `verify` that checks that each step follows. Again there are few concepts and much code.

## Not tested

- Real power loss, a full disk, a disk that lies about a sync.
- A pen or trackpad held by a person, a logout, and starting the app from Finder or the Dock by hand. `open` was used.
- A real AI as an actor. The second actor was a script.
- The note for strokes kept for the next start, in a real window.
- The attackers' programs were judged from what they recorded and not run again.
- The checkers' runs name requirements in their own words, so that link to SPEC.md was read by a person's stand-in, the orchestrator, and not checked by a program.

## Checked by a reader
An independent reader went through this file, SEAMS.md, README.md and DIRECTIONS.md with the code, the runs and the plan. It found 8 statements wrong, 8 that said too much and 5 without
saved evidence, of about 100. They are corrected, and `evidence/` was filled up. What the first runs of the situations, the Go tests and the viewer gave is from the orchestrator's notes only.

## Still open
`scripts/skai4.js` has three cases that were not run on the real app yet: a mark of `[[null,1],[2,3]]` through Studio, and the supervisor and Studio killed together, with and without a stroke on its
way. They passed with Studio's stand-in only. The check now also fails if the real mouse gets into a stroke. The 29 of 29 above is from before this.
