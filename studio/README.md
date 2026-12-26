# Skai Pencils

A macOS 14+ desktop for the [system runtime](../system/README.md). Its Go
side is the [bridge](../system/host/studio/bridge.go): each channel is one
kernel run with an approval written when it opens.

Build from this directory with Node.js 20 or newer and the
[repository prerequisites](../README.md#build). The build bundles Marked
for Markdown and Three.js for the Galaxy view in `/plan`. The app renders
locally in WebKit and needs no server.

```sh
./build.sh
open "../build/Skai Pencils.app"
```

Pencils opens in Think with a **System prompt for humans** on the paper.
Hover or use Option + arrows to place the caret. Your draft floats at the spot
where you started typing. Move and type again to create another draft in
the same conversation. Click a floating draft to edit it. Escape clears
all drafts in the current conversation. Return sends them together as
separate handles in one turn. The last draft anchors the default reply.
To try placement locally, type `/md A note` and press Return. Move the
caret and write another. Replies appear under their requests without
moving the camera. Different locations can share a conversation. Shift-Return adds a line. Use `//` for
a literal leading slash. Use `/access` before the first message to review
the workspace. The local build starts in this repository. Think can read
the workspace by default and send observations to Claude.

| Command | Effect |
| --- | --- |
| `/guide`, `/help` | Toggle the persistent human guide or draw the command list. |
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

## Point by writing

The guide stays in the right margin while you write and when answers arrive.
Start a new Think session and send “Reply 320 units to the right of $2.”
Your message is $2 because $1 holds the intent. Think’s reply gets the next
available number after any tool results or program values. Use Tab and Return
to inspect a message, or write near it and ask “What did you mean here?”

When you send, Think receives your starting coordinates and the 40 closest
handles in this session. Each has horizontal and vertical offsets, distance
and slope. Positive x points right and positive y points down. The session
heading anchors the coordinate system, so panning, zooming and moving the
session leave the measurements unchanged. Proximity adds no permissions.
Local notes, sketches and other conversations stay out of this observation.

The experimental Think provider rebuilds the model window on each call.
It places a cache breakpoint after the latest message or tool result and
appends one current location snapshot. A new send replaces that snapshot.
The snapshot ends with up to five recent changes, oldest first. Each
message includes its settled position. A rejected placement includes the
attempted spot. A collision or resize groups up to five displaced handles
and counts any others. Pin changes and inspections also appear. These
coordinates describe the event at the time. The current map takes
precedence. Tool calls within a turn reuse the same snapshot. The journal keeps the original observations
for replay. The window keeps up to 20 exchanges and drops four at a time,
so cache reuse can fall when the window rolls over. Held values remain
accessible by number.

Values start at their reply or inline reference. Opening a handle puts its
position at the inspection card. Think can request an offset from a handle.
Try “Write a long reply between $6 and $7.” Think can name two handles and
Pencils measures the reply, opens a gap and slides neighbors aside. When
both handles have the same reference count, they share the movement.
Otherwise the more frequently referenced handle holds its edge. If both
are pinned and the reply cannot fit, it moves to a free spot.

Without a placement request, the reply opens a row directly below the last
message and pushes the stack down, even if a note has many references.
Pinned notes stay fixed. When a reply displaces notes, it writes in open
space and lands with a puff of graphite. If a heavier note blocks an
explicit target, the reply strikes it, rebounds and settles elsewhere.
Pinned notes stay still on impact. Reduce Motion skips the jump and fade
transitions.

The **Working set** slider in the guide sets a soft budget for visible
characters. Drag it to All to turn fading off. The latest four entries in
each conversation, recently referenced handles and pins stay dark. A
reference resets a note’s age. Doubling one plus its lifetime reference
count gives it six extra entries of prominence. Age and crowding dim
older writing to a minimum of 28% opacity. Hover or focus a faded note
to read it. Fading leaves layout, handles and model context unchanged.

Drafts float over existing writing. Only Return commits the text and moves
neighbors. Each explicit $n mention in a committed message or local note
and each successful inspection adds weight for later collisions. Headings,
code samples and proximity do not count. New writing wins a tie. When two openings are similar, a displaced
message favors moving with its partner. The next message uses the settled positions even if the animation is still running.

Select a handle with Tab and press P to pin or release it. You can also
use `/pin $6` and `/unpin $6`. A red pin marks the fixed entry. Pins keep
their position within the conversation until released or the window closes.
Moving the entire conversation still moves the paper underneath it.
History replays the original message coordinates and placement requests.
Local inspection cards last only for this window. Freehand marks are saved.

## Moving around the page

With no draft, use the arrow keys to visit nearby exchanges. Option + arrows
move in 24-point steps. Tab selects a nearby handle, Tab and Shift + Tab
cycle through references, and Return inspects the selected value. Escape
clears the selection. While typing, ordinary arrows edit the draft.

Command + arrows switch conversations. Shift + arrows move the active
conversation 16 screen points. Each session keeps its own drafts, editor
variables and Think handles. The number in the dock identifies the current
conversation. Draw a short line and press Command + Shift + I to extend it
into a divider and start a conversation on the other side.

Choose **Click** to reveal frame grips. Drag a session to move it, a side
to rewrap it or a corner to resize it. Drag empty paper to pan. Choose a
colored pencil to return to hover placement and sketching.

Pick a pencil and drag to sketch. The minus and plus controls or `/size 6`
set the pencil width from 2 to 14. Scroll or Option-drag to pan. Pinch or
Command-scroll to zoom. Session numbers and local command output last until you
close the window. Drawings are saved, and `/undo` works on earlier ones too.

## Plan

Open `/plan` to browse the workspace. **Galaxy** shows each workspace branch as a star with its child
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

## Workspace access

The local build opens on this repository. A copy outside it opens on the
bundled Sample folder. Use `/access` to choose a workspace and toggle the
**Human** and **Think** commands. Each command maps to one descriptor right
(read, list, write, edit or mkdir). Think only reads. Human holds the upper
bound and starts without writes. Changing access starts a new session. Only
grant a folder you are comfortable sharing with your model.

## Storage and recovery

Conversations live under `~/Library/Application Support/Skai Studio/System/<UUID>`:
`program.json` and `approval.json` (fixed when the conversation opens),
`history.json` (the header History lists) and `run.jsonl` (the journal).
Write-enabled editors keep theirs under `Editors`, Plan runs under `Plan`.
They hold file contents unencrypted. Quit Studio before removing one.

Reopening replays the journal without calling the model. An interrupted
model call repeats in a fresh session. An interrupted write asks whether
to keep the file, retry or abandon.

Freehand marks are in `~/Library/Application Support/Skai Studio/Skai3/canvas-v2.log`.
The app starts `skai3`, which owns that log and starts Studio. What Studio could not get
an answer for when it ended is in `recovery.json` beside it, and is sent at the next
start. `skai3.stderr` has what the last `skai3` had to say. `Contents/MacOS/Studio`, run
by itself, has no log, and its marks last until you close the window. `scripts/skai4-launcher.sh`
and `scripts/skai4-studio.sh` check all of this on a copy of the built app.

## Smoke test

Run `"../build/Skai Pencils.app/Contents/MacOS/Studio" --smoke` to exercise
draft placement, a simulated delayed reply, keyboard navigation, session
switching, the sample REPL and handle insertion without calling a model.
It also tests project import, Galaxy navigation and Go reconstruction in a
temporary workspace. The test writes twelve PNG files in the current directory.
