# Experiment 91 — Switch Think runtimes in Studio

Build Studio once with `studio/build.sh` from the Skyra repository. Launch
`./skyra-studio` and open a Think conversation. After a completed reply,
the **Runtime** menu shows the active build label. Hover for its SHA-256.

## Try a handoff

1. Ask Think to run `before = runtime.version` and `marker = create("hello")`.
2. From the Skyra repository run `./build-runtime 91b`. This builds just the
   Go worker at `build/runtimes/91b/skyra-node`. The label is arbitrary.
3. Choose **Runtime → Switch runtime…** and select that executable.
   Only run trusted builds. A native worker runs with your user account’s
   permissions and can access the journal. The protocol checks compatibility
   and restoration. It does not sandbox or authenticate the selected code.
4. Ask Think to run `inspect(create(before + " → " + runtime.version + " " + marker.text))`.
   With the bundled worker and the example build, expect `91 → 91b hello`.
5. Choose **Runtime → Roll back to 91** to run the previous binary against
   the latest completed conversation. This preserves turns from 91b.

Switching is scoped to the open Think channel. Reopening history, stopping
a turn or restarting Studio creates a new channel with the bundled runtime.
Keep a compatible build of Studio for histories using new journal formats
or images. Each worker must support replay of every recorded turn.
Human, Act, Plan and the capability catalog continue using bundled helpers.

## Protocol 1

Studio launches `skyra-supervisor` and exchanges newline-delimited JSON on
one private pipe. Each command includes `"protocol":1` and an `op`.

| Operation | Contents | Completion |
| --- | --- | --- |
| open | Think session ID, node, grants and text or resume flag | runtime followed by reply or ready |
| turn | text and optional focus | reply |
| switch | absolute executable path | switched or switch_failed |
| rollback | no arguments | switched or switch_failed |

The supervisor processes one command at a time. It owns the conversation
lock and passes the same open file description to the workers on fd 3.
It takes private copies of the binaries so rebuilding at the original
path preserves the rollback target. A supervised worker receives
`--supervised <catalog-executable>` and emits a protocol and version
greeting before receiving the open request.

For a switch, the current worker remains idle while the candidate reads
the committed journal into memory. Replay supplies recorded responses and
tool results, verifies each exchange and reconstructs the Starlark session.
The recorded runtime label is restored per turn so earlier version reads
keep their original values. The supervisor consumes replay events privately
and compares the ready checkpoint with the active worker’s last checkpoint.
It covers the turn number, frame, focus and inspectable variable bindings.
This checks observable state. It cannot prove equivalent future behavior.

On a mismatch or startup failure the supervisor discards the candidate.
On success it routes future commands to the new process and keeps the last
binary for manual rollback. A crash during a live turn ends the channel.
No in-flight turn is automatically retried.

## Offline checks

From the Go module run `go test ./experiment/91-runtime-supervisor/...`.
The integration test builds two workers, runs a scripted provider, removes
the file that supplied a held result, checks variable reuse, rejects bad
handshakes and mismatched checkpoints, and rolls back after removing the
original executable. To include the Swift handoff test, use the following
from the Skyra repository after building Studio.

```sh
./build-runtime 91b
cd build
SKYRA_SMOKE_RUNTIME="$PWD/runtimes/91b/skyra-node" "Skyra Studio.app/Contents/MacOS/Studio" --smoke
```
