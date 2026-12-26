# Skai 3, version 4 of the work

One recorded relation, `R(function, input, output)`, a log of them, and what follows from it. A supervisor owns the log, starts Studio and a worker for the
cores, and prepares what each page is shown.

[SPEC.md](SPEC.md) is the engine's contract and [STUDIO.md](STUDIO.md) the page's. [LEARNED.md](LEARNED.md) is what building it showed, [SEAMS.md](SEAMS.md) what is
wrong with it, [DIRECTIONS.md](DIRECTIONS.md) what the workers were told, [DECISIONS.md](DECISIONS.md) what version 3 kept from earlier ones.

## Studio

```sh
studio/build.sh                      # from the repository's root
open "build/Skai Pencils.app"
```

In the app, strokes are always kept by skai3. `Studio` run by itself keeps nothing. The log is `~/Library/Application Support/Skai Studio/Skai3/canvas-v2.log`, with `recovery.json` beside it if something had no answer when Studio
ended. Logs of version 1 are left alone and not opened.

## Check

Go 1.25, Node and Xcode.

```sh
skai3/check.sh                       # what opens no window: engine, suites, viewer, page
skai3/check.sh race A                # Go tests with the race detector, in two halves, A and B. 13 of 89 are in neither: check.sh says why
scripts/skai4-studio.sh              # the real window, a minute. Keep the mouse still
scripts/skai4-launcher.sh            # through `open` and directly: one Dock icon, Cmd-Q, crashes
node skai3/measure/measure.js OLD NEW OUT        # against version 3, about 6 minutes. HISTORY.md says how to build OLD
```

The two window checks work on a copy of the app with its own name, log and recovery file. `tests/recovery.sh` and `tests/limit.test.sh` are run by hand. `check.sh` keeps each run in `logs/`, and never deletes one.

## See what happened

Open `skai3/viewer/index.html` in a browser, and choose a log there. Select an act to see what became of it.

```sh
skai3/skai3 verify FILE.log          # run again all that can be, and compare
skai3/skai3 index FILE.log           # each function and input, and what was observed of it
```
