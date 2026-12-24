# One stroke through Skai

From the repository root on macOS with Xcode, Go (1.24 for first, 1.25 for the existing system), Node and npm. The optional helper is already built in this worktree. To rebuild and launch it on a separate drawing journal, run

```sh
SKAI_BUILD_FIRST=1 ./studio/build.sh
SKAI_FIRST_JOURNAL="$PWD/build/paper.jsonl" "build/Skai Pencils.app/Contents/MacOS/Studio"
```

Draw, let “Saving ink…” clear, quit and repeat the second command with the same path. Use Command-Z with an empty composer or /undo. Choose a path in an existing private directory. Each file has one writer. A new path starts a new canvas. The paper spans conversations. The brush and world coordinates are saved per stroke. The current viewport, picker, dividers and conversations are outside this journal. Pan back to remote ink if necessary. Launch without SKAI_FIRST_JOURNAL for ordinary Studio.

## Inspect

```sh
python3 -m http.server 8765 --bind 127.0.0.1
```

Open [Relations](http://127.0.0.1:8765/first/viewer/) in a recent Chrome. The local static server exposes this checkout to local clients until Ctrl-C. For offline inspection open [index.html](viewer/index.html) directly and choose **Open journal**. No running Skai or server is required for that mode. Use the server for the automatic case list and source links. Choose your own paper.jsonl to see live work as of file selection. Reselect to refresh.

**Architecture** opens the static tree. **Execution** shows journal order. Click an occurrence, follow its incoming and outgoing buttons, inspect JSON and parts, or step with arrows. Locate in architecture highlights the nearest known component. Matching input or output buttons compare recorded values only. Exact number comparisons require a browser supporting JSON.rawJSON. Raw lines remain available. The frame disclosure shows the recorded prefix. Intent and completion have separate positions linked by of. A batch status describes publication, not the outcome of each individual computation.

| File in [logs](logs/) | What to inspect |
|---|---|
| studio.jsonl | #1–3 are a green drag, #4–6 a tap, #7–9 remove the tap, #10–12 remove the restored drag. Cancellation and application launches produce no action. |
| origins.jsonl | #1 and #4 repeat exactly. #7 differs by actor. Follow #14 through #3 and #12 to the gestures making an i. Batch 6 refuses foreign undo. |
| changed-back.jsonl | #15 rejects the slow proposal after A → B → A. Follow both dependencies. |
| TestEffectABA.jsonl | Intent #6, completion #13 and conflict #15. The effect happened even though the proposed write lost. |
| kill-observe-before-effect-1.jsonl and kill-observe-after-effect-1.jsonl | Byte-identical logs. The test's independent external file distinguishes the two worlds. The viewer cannot. |
| drift.jsonl | Same core and input, different recorded outputs. Verify reports both disagreements without modifying the log. |
| corrupt.jsonl | Deliberate damage. Expect a warning and zero accepted entries. |

See [SPEC](SPEC.md), [measurements](RESULTS.md), [LEARNED](LEARNED.md) and [SEAMS](SEAMS.md). This is a trusted local prototype. Journals contain full inputs and outputs in plaintext.
