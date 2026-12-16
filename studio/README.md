# Skyra Studio

A macOS 14+ desktop for the [system runtime](../system/README.md). Its Go
side is the [bridge](../system/host/studio/bridge.go): each channel is one
kernel run with an approval written when it opens.

The Planets build uses Node and npm to bundle Three.js from the Continuum lockfile.
The app renders locally in WebKit and needs no server.

```sh
./build.sh
open "../build/Skyra Planets.app"
```

Planets uses the same workers, saved conversations and project files. It
keeps its own app preferences. In Think, click a `$n` link to inspect its
value and provenance. **Insert $n** adds the reference to your draft in
that conversation. **Copy** copies the displayed value. Handle numbers
belong to the conversation and do not grant access in the Act editor.

In Plan, **Galaxy** shows each workspace branch as a star with its child
slots in orbit. Hover or use Tab to reveal names. Click to inspect, scroll
or pinch into a system, then zoom further to focus on a planet. Drag in any
direction to rotate through 360°. **Reset view** restores the original angle.
Scroll out to return to the galaxy. **Explore branch** opens
the selected branch as its own galaxy. The page arrows handle groups of
more than six slots. **Tree** keeps search, filters and the wider editor.

**Dynamic overlay** simulates a walk through the visible slots. Play, scrub,
step through visits and returns, or follow the active planet. All systems
share a cursor across zoom levels. The simulation runs locally and does
not execute project code or read the runtime journal.

## Skyra Pencils

Build the second app from this directory with Node.js 20 or newer. The build bundles the Markdown lexer from the Pencils lockfile. The Planets bundle, launcher and
preferences stay in place.

```sh
./build.sh --pencils
open "../build/Skyra Pencils.app"
```

Pencils opens on fresh paper in Think. Type a message and press Return to
start a conversation with Claude. Shift-Return adds a line. Use `//` for
a literal leading slash. Use `/access` before the first message to review
the workspace. The local build starts in this repository. Think can read
the workspace by default and send observations to Claude.

| Command | Effect |
| --- | --- |
| `/help` | Draw the command list. |
| `/md` | Draw a sample note. Add Markdown after the command to make your own local note. |
| `/show-programs` | Draw the modes, selected commands and most recent Think steps. Click a mode to open it. |
| `/handle $3`, `/insert $3` | Inspect or reference a Think value. Click an underlined handle to inspect it, then click Insert to add it to the Think draft. |
| `/context`, `/runtime` | Draw Claude's last context or open the runtime menu between turns. |
| `/human` | Start a persistent Starlark editor. Try `names = tools.ls(3)` then `names.stdout`. |
| `/act` | Run each program fresh. Try `done(tools.ls(3).stdout)`. Switching between Human and Act resets editor variables. |
| `/think.new` or `/new` | Start a numbered conversation near the current view. The first message opens its worker. |
| `/think.session` | Pick a session on the paper or open History. Use `/think.session 2` to jump to Think #2. |
| `/think` | Return to the current conversation. Think handles stay in that conversation. |
| `/plan` | Open the existing Galaxy and Tree project tools. |
| `/access`, `/history` | Review permissions or reopen shared history. |
| `/stop`, `/home`, `/undo` | Stop the active run, recenter on the latest entry or undo a freehand stroke. |

Think messages and replies use pencil lettering for Markdown. Try this
with Shift-Return between lines, or paste the whole example and press Return.

```markdown
/md # The night shift
Bring a **red torch** and a *warm jacket*.

- [x] Pack the telescope
- [ ] Check the forecast
```

Click a checkbox to mark it on this canvas. Local notes and checkbox edits
stay in the window and are never sent to Claude. Fenced code has a Copy
button. Web links show the destination before opening. Images appear as
labeled links. Raw HTML, runtime results and handle values stay literal.

Gray pencil dots mark the top and upper half of each conversation’s sides. Choose **Click** beside the
pencils and click inside a frame to direct the composer to that conversation.
Hold and drag inside a session to move it. Drag a side mark to rewrap the
conversation at the same lettering size or a corner to change both dimensions.
Drag empty paper to pan.

The message box has its own pencil grips. Drag either side to change the
line length or any corner to resize in both directions. Double-click a grip
to restore automatic sizing. The size applies across sessions in this window.

With an empty composer, press an arrow key to select the nearest session in
that direction. Use Command-Option plus an arrow to switch while drafting.
Shift-Arrow moves the active session 16 screen points, even with a draft.
Hold the keys to keep moving.
The red pencil arrow points to the active heading, and the composer shows
the same session number. Each session keeps
its drafts, editor variables and Think handles. Choose a colored pencil to
sketch again. Click the message line to place the caret after drawing.

Pick a pencil and drag to sketch. The minus and plus controls or `/size 6`
set the pencil width from 2 to 14. Scroll or Option-drag to pan. Pinch or
Command-scroll to zoom. Drawings, session numbers and local command output last until you
close the window. Think history uses the same journals as Planets.
Close the conversation in one app before resuming it in the other.

Run `"../build/Skyra Pencils.app/Contents/MacOS/Studio" --smoke` to exercise
composer focus, session switching, the sample REPL and handle insertion without calling a model.
The test writes five PNG files in the current directory.

## Using Studio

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

From any directory, run `"…/build/Skyra Planets.app/Contents/MacOS/Studio" --smoke`.
It drives the composer, the editor examples, Human writes and Plan
reconstruction against the bundled workers, saves screenshots in the
current directory and quits. It makes no model calls.
