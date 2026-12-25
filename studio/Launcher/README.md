# Packaged Studio

On macOS 14 or later with Xcode and Go installed, run `./studio/Launcher/build.sh` from the project root. It prints the path of a new ad hoc signed app under `/private/tmp`. Each build gets a distinct bundle identifier. The existing Studio build is unchanged.

Open the app in Finder or the Dock. Draw, press Command-Q and reopen. Normal launches share `~/Library/Application Support/Skai Studio/Skai3/canvas-v2.log`. The file is locked while open. For disposable testing, run the packaged `Contents/MacOS/Skai` executable with `-log FILE` pointing to a fresh path. With `SKAI_STUDIO_TEST` set, the default changes to `test-v2.log` beside the app. The adjacent `lifecycle.log` contains process diagnostics. Only the drawing log is authoritative.

For a standalone supervisor, build in `skai3` with `go build -o /tmp/skai3 .`, then run `/tmp/skai3 studio -log FILE -studio PATH` where PATH names the packaged Studio child. Use `/tmp/skai3 verify FILE` after closing. Run `go test -race ./cmd/launcher` for headless process checks.

The only child argument is a fresh session. Studio writes requests on fd 3 and reads replies on fd 4. Each frame has one ASCII kind byte, a big-endian uint32 body length and UTF-8 JSON. Studio sends A (act), I (session and delivery), H (echo tick), R (resync), F (focus) and Q (quit). Skai sends V (full), A (answer), H (tick) and S (unresponsive, stalled or recovered). A blocked write never interleaves two frames. Studio must reserve one of 32 answer slots before capture. An overrun disconnects the peer.

A missing receipt triggers one identical retry after two seconds, then a new full at four seconds. That full gets one retry before a stall report. A blocked writer coalesces further work. The supervisor logs heartbeat failure after three missed replies and waits for an actual process exit before considering relaunch. The packaged supervisor shows a macOS alert independently of Studio and dismisses it on recovery or exit. SKAI_STUDIO_TEST suppresses the alert. It never kills Studio on timeout. A crash permits up to three relaunches per boot. Pending gestures can be lost on crash.

The Edit menu offers Undo Last Edit (Command-Z), Redo (Shift-Command-Z), Erase Last Mark (Command-E) and Combine Last Two Marks (Command-G). The last marks are the final visible places in canvas order. Combined marks draw all their parts and count as one target. Undo targets the actor's latest edit, including an undo. Redo targets the latest successful undo in this session. Pending ink cannot be erased or combined until installed. Immediate undo captures its scene when requested and waits for a successful answer before sending. A failure skips the undo and shows the reason in the title.

To exercise the compiled page without a window, set APP to the app path printed by the build and run from the project root.

```sh
base=$(mktemp -d)
(cd skai3 && go build -o "$base/skai3" .)
python3 studio/Launcher/test-page.py "$APP/Contents/MacOS/Studio" "$base/skai3"
```

The first phase drives both delivery orders with a pipe peer and inspects the exact requests. The second uses fresh logs with the real supervisor, worker and canvas, then verifies each log. The probes include a held gesture spanning installation, immediate undo, undo and redo of combine and erase, refused null, numeric zero and reopen.

### Recovering unanswered edits

Quit stops new gestures and gives outstanding answers five seconds. If the timer expires or Skai disconnects, Studio tries to save unanswered requests before closing. A warning appears in the window title and on stderr. A process kill before this write can lose ink. Only a committed success earns Saved.

The first full view selects a queue in `~/Library/Application Support/Skai Studio/Skai3/Recovery`. Set `SKAI_RECOVERY_DIR` to isolate a test. The filename is the SHA-256 of the drawing ID, a zero byte and the actor in UTF-8. A sibling lock serializes writers. The JSON snapshot includes a checksum, the original framed requests in base64, frozen gesture data, overlays and any unresolved undo intent. It contains no authoritative state. Files with bad checksums, unsafe dependencies, conflicting IDs or foreign bindings pause drawing and remain available for inspection. Preserve the snapshot before troubleshooting.

Studio replays in capture order, using each original session, delivery, scene and payload. A covering full view hides pending ink even before the corresponding answer arrives. An immediate undo waits for the original successful act number and retains its request ID dependency. A definitive failure skips the undo. Conflicts and unresolved commands pause submission. On retirement the page writes the remaining queue, including new work, to a sibling temporary file, syncs it, renames it and syncs the directory. A failed replacement can leave an earlier queue for a later retry.

Run the following from the project root with the same binaries as above.

```sh
python3 studio/Launcher/test-queue.py "$APP/Contents/MacOS/Studio"
python3 studio/Launcher/test-recovery.py "$APP/Contents/MacOS/Studio" "$base/skai3"
```

The first test drives the page through repeated restarts, merge, lock contention, damaged snapshots, dependency resolution and write failures. The second uses real supervisor processes. The headless modes `drain`, `merge` and `recover` respectively quit immediately after draw and undo, draw alongside replay and wait for replay to settle. With `SKAI_STUDIO_TEST` set, `SKAI_RECOVERY_FAILURE` can inject `write`, `sync`, `rename` or `dirsync` failure.
