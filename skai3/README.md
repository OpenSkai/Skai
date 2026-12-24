# Skai 3

One recorded relation, `R(function, input, output)`, a log of them, and what follows from it.
[SPEC.md](SPEC.md) is the contract, [LEARNED.md](LEARNED.md) what building it showed,
[SEAMS.md](SEAMS.md) what is wrong with it, [DECISIONS.md](DECISIONS.md) what was kept from
earlier versions and why.

## Build and check

Go 1.25, Node and Xcode. Nothing here needs the network once Go's modules are there.

```sh
cd skai3
./check.sh            # build, vet, Go tests, 72 independent checks, 11 reserved ones, the viewer's; 45 s
./check.sh race       # the Go tests with the race detector; about 3 min
./check.sh measure    # the numbers in LEARNED.md; 20 to 45 s
```

`check.sh` also puts the logs of all those tests in the viewer. Ten are over 400 kB and stay in
`logs/`, to open by hand, unless `SKAI3_ALL=1`.

## Studio

```sh
studio/build.sh                                                   # from the repository's root
"build/Skai Pencils.app/Contents/MacOS/Studio" -Skai3 YES          # strokes are kept by skai3
scripts/skai3-studio.sh /tmp/skai3-studio                          # the check: draw, reopen, undo, reopen
```

Without `-Skai3 YES` nothing changes. The log is `~/Library/Application Support/Skai Studio/Skai3/canvas.log`,
or `-Skai3Log PATH`. Undo is Command-Z or `/undo`. To keep it on: `defaults write local.skai.pencils Skai3 -bool YES`.

The check opens a real window four times, for a few seconds each, with a copy of the app and a
log of its own.

## See what happened

Open `skai3/viewer/index.html` in a browser. No server is needed.

- **Recorded executions**: choose a test, or open any `.log` file, Studio's too. Left and right
  step through it. Everything shown is worked out from that log.
- **Architecture map**: drawn by hand, with links to the source. It explains and proves nothing.

A link can open one: `viewer/index.html#case=studio-strokes`, `#case=accept-erase-race&n=12`, `#view=map`.
Good ones to start with: `studio-strokes`, `accept-erase-race`,
`reserved-combine-across-actors-then-undo`, `accept-put-after-command`,
`reserved-killed-in-a-command`, `built-s13-the-whole-story`.

```sh
skai3/skai3 verify FILE.log     # run again all that can be, and compare
skai3/skai3 index FILE.log      # each function and input, and what was observed of it
```

## By hand

```sh
printf '%s\n' '{"id":"1","op":"look","by":"human","core":"canvas"}' | skai3/skai3 -log /tmp/a.log
```

The answer has a `state`. An act sends it back as its `frame`:
`{"id":"2","op":"act","by":"human","core":"canvas","frame":"h/…","made":{"value":{"points":[[1,2],[3,4]],"color":"#2159b3","size":4}}}`.
