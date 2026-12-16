# Skyra Studio

A macOS 14+ desktop for the [system runtime](../system/README.md). Its Go
side is the [bridge](../system/host/studio/bridge.go): each channel is one
kernel run with an approval written when it opens.

```sh
./build.sh
open "../build/Skyra Studio.app"
```

The local build opens on this repository. A copy outside it opens on the
bundled Sample folder. Use ⌘O to choose a workspace and toggle the
**Human** and **Think** commands. Each command maps to one descriptor right
(read, list, write, edit or mkdir). Think only reads. Human holds the upper
bound and starts without writes. Changing access starts a new session. Only
grant a folder you are comfortable sharing with your model.

- **Think** (⌘1) is a conversation with Claude through the signed-in Claude
  CLI. Each turn the model writes a program or a reply. Programs run on the
  kernel against the workspace, bound read-only as fd 3. Each model call
  and tool request streams into the status line as it commits. A `$n` in
  a reply opens that handle in a drawer: its value, the request or program
  that made it, and whether a file it read has changed. **Context** shows
  the model's window exactly as the Claude CLI last sent it, read from the
  CLI's own transcript, including the text the CLI adds.
- **Plan** (⌘2) scans the workspace into a tree of slots with intents and
  implementations, saved in `.skyra/project.json`. For a Go function with a
  saved intent, **Reconstruct…** generates a candidate, then verifies,
  builds or applies it. Each button press is one kernel run through
  [cmd/project](../system/cmd/project/main.go). Challenge generation has no
  button yet: run `go run ./cmd/project challenge DIR` from `system/` with
  the request on stdin.
- **Act** (⌘3) is a Starlark editor with the Human's rights.
  **Human · Create** keeps variables across programs and allows literal
  strings. **Act · Derive** runs one program fresh. The workspace is fd 3:
  `tools.ls(3)`, `tools.cat(3, "notes.md")`.
- **History** (⌘Y) reopens a Think conversation by replaying its journal.
  **New session** (⌘N) starts over.

## Storage and recovery

Conversations live under `~/Library/Application Support/Skyra Studio/System/<UUID>`:
`program.json` and `approval.json` (fixed when the conversation opens),
`history.json` (the header History lists) and `run.jsonl` (the journal).
Write-enabled editors keep theirs under `Editors`, Plan runs under `Plan`.
They hold file contents unencrypted. Quit Studio before removing one.

Reopening replays the journal without calling the model. An interrupted
model call repeats in a fresh session. An interrupted write asks whether
to keep the file, retry or abandon.

## Smoke test

From any directory, run `"…/build/Skyra Studio.app/Contents/MacOS/Studio" --smoke`.
It drives the composer, the editor examples, Human writes and Plan
reconstruction against the bundled workers, saves screenshots in the
current directory and quits. It makes no model calls.
