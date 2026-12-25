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

## Studio v2

Build the [packaged Studio child](../studio/Launcher/README.md). In `skai3`, build the standalone supervisor and launch that child with a fresh drawing.

```sh
go build -o /tmp/skai3 .
/tmp/skai3 studio -log drawing.log -studio "$APP/Contents/MacOS/Studio"
/tmp/skai3 verify drawing.log
/tmp/skai3 index drawing.log
```

The default grants only `local` access to `canvas`. The supervisor accepts `-actor NAME`, `-core NAME`, `-cores DIR` for additional or replacement Starlark files, and `-grants FILE` for a v2 policy. Supply an explicit policy when selecting another actor or core and on every subsequent boot of a drawing using explicit grants. Here is a policy that lets local edit other actors’ marks and lets an outbox peer echo a message.

```json
{
  "grants": {
    "local": {"canvas": {"edit-others": true}},
    "assistant": {"canvas": {}, "outbox": {"commands": ["echo"]}}
  },
  "commands": {"echo": ["/bin/cat"]}
}
```

An actor's entry for a core permits a session. An empty scope allows fresh and own writes. Command bindings are argument arrays, invoked directly with the canonical request handle on stdin. A binding alone grants nothing. Only trust policies and executables you control. The launcher chooses the identity, with no operating system authentication or filesystem sandbox. A boot records command arguments and source text, so keep secrets out of both. Closing and reopening with a new policy changes grants. Old operations keep their original bindings.

The packaged UI uses canvas. A custom pipe peer can run with `/tmp/skai3 studio -log drawing.log -studio "$PEER" -actor assistant -core outbox -grants policy.json`. The child receives its session as the only argument. Read full views (`V`) on fd 4 and write acts (`A`) on fd 3 using the [frame format](../studio/Launcher/README.md). At gesture start copy drawing, session, delivery, by and core from the installed view. Freeze its state as the sole part of the scene, together with the private view, brush and ordered pending request IDs. Here is an AI request with abbreviated identities.

```json
{"op":"act","id":"send-1","drawing":"D","session":"S","delivery":1,"by":"assistant","core":"outbox","scene":{"value":{"scene":{"view":null,"brush":{}},"pending":[]},"parts":["h/…"]},"made":{"value":{"to":"echo","send":"hello"},"parts":[]}}
```

Use objects for the brush and view. A view can also be null. Finish `made` at gesture completion. Submit pending predecessors first, in capture order. Each ID must identify a distinct earlier act on this drawing by this actor in this core. The supervisor checks these references and the delivery. Only the actor can attest to the private details. Retry with the same original request. Changing the scene or delivery conflicts even if the payload is identical.

New boots record `"scenes":1`. Earlier v2 boots retain their recorded state inputs. Each new act gives the core a scene handle as x. A core can ask `seen` with `{"value":{"seen":["#7"]},"parts":[]}` for the same answer format as `read` at the installed state. The supervisor records the operation with input `{"value":"seen","parts":[installedState,request]}`. Only `read` contributes to put conflicts. Canvas refuses erase or combine when an original place lacked the named handle, then checks current handles for lost edits. Undo checks current handles and producers.

On a completed act, `frame` names the original state and `state` names the result or is null for a refusal. Advance the installed view only from a view delivery. Correlate answers (`A`) by ID because another act can finish while a command waits. Acknowledge installed views with `I` carrying `{"session":"S","delivery":1}` and echo heartbeat frames. A valid act also acknowledges its delivery. Send `Q` with `{}` and exit to quit. The current transport uses full views.

### Recovery across Studio sessions

After installing the first full view, resubmit the original act unchanged. The supervisor authenticates the receiving pipe against the historical session, actor, drawing, core and prepared delivery. A retry uses the original scene and never acknowledges a different session’s delivery. The answer carries the receiving session, original delivery and original outcome. Only a separate live full view advances the page. If one is outstanding, acknowledge it to release the coalesced update.

Request IDs are drawing-wide. Canonical JSON permits changes to key order and equivalent number spellings. All request fields must match, including the presence of `made.parts` and the optional ordered top-level `dependencies` array of earlier state-changing request IDs. For immediate undo, wait for the stroke to succeed and retain its ID in `dependencies` when sending the resolved undo. Missing, foreign or out-of-order predecessors cannot execute. A binding or ID conflict returns `error` with `conflict:true`. Keep that request for inspection.

A surviving request absent from the log runs under current grants. An identical retry during an active command waits for the same result. A surviving command start without a recorded outcome returns its crossing number in `unresolved`. Keep the request and block dependents. The supervisor never repeats that command. A failed write or sync ends service without publishing speculative answers. Reopening syncs the accepted prefix before deciding whether an act survived. Fatal protocol and pipe errors close both directions and leave relaunch contingent on process exit. A missed heartbeat alone leaves the process running. See [V2.md](V2.md) for the crash cases.

## Studio v1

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
