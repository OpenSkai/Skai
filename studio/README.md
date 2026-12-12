# Skyra Studio

A standalone macOS 14+ client for the Think and Act experiments.
The original Skyra desktop app and its data are independent.

Build from this directory with Xcode and Go 1.25 installed.

```sh
./build.sh
open "../build/Skyra Studio.app"
```

The app opens on a bundled sample folder. Use ⌘O to select a workspace and
choose which of the ten read-only commands to grant. A change resets both
sessions. Only grant a folder you are comfortable sharing with your model.

- **Think** (⌘1) sends a message with ⌘Return. It uses the signed-in Claude
  CLI from the Skyra Think harness. The provider receives messages and
  observations, including any file contents the model reads. Suggested
  questions populate the composer for editing before sending.
- **Act** (⌘2) runs a local Starlark program with ⌘Return. Start with an
  example and expand each call to inspect its output. Examples replace the
  editor contents. Program locals reset on each run. A program that reaches
  the end without calling done or give_up reports continue.
- **New session** (⌘N) clears conversation and results while keeping the
  program. Completed Think turns remain available in History. Drafts and
  Act results stay in memory. The Claude CLI keeps its own session records.
- **History** (⌘Y) reopens a saved conversation with its previous folder and
  executable grants. **Restart runtime** (⇧⌘R) replaces the idle Think helper
  and restores the current conversation. Rebuild first to load a new helper.
  Relaunch Studio for changes to the desktop interface.

Each node has a private helper process connected through standard input
and output. Think retains its session when switching to Act. Each Act run
gets a fresh process. Both use the [restricted command dialect](../controller/apprentice/typesys-prototype/experiment/78-think/README.md#read-only-commands).
The satellites in the landscape move with the number of observed calls.

For a local UI smoke test run the following from this directory. It opens
the app, exercises the four Act examples, saves Think and Act previews in
the build directory and quits. It makes no model calls.

```sh
cd ../build
"Skyra Studio.app/Contents/MacOS/Studio" --smoke
```

## Moving within the workspace

Use the Starlark builtin `cd` in Think or Act. In the bundled Sample folder,
set the Act goal to `Read archive` and run the following program.

```python
cd(words(received.goal, "archive"))
tools.pwd()
tools.ls()
cd("..")
```

Use a path handle from a goal or listing. `cd("..")` goes up one level
and `cd()` returns to the granted root. A missing directory or an attempt
to leave the workspace stops that program and preserves the last valid
working directory. Think carries it across messages. Act starts each run
at the root. To change the root itself use ⌘O.

## Progress

Think remembers Starlark variables across requests in the current session.
Act starts fresh. Both support the [notify builtin](../controller/apprentice/typesys-prototype/experiment/78-think/README.md#variables-and-progress).
The latest update in each 300 ms window appears while work is running.
Expand the status updates below a reply or program end to see the full
sequence, including updates from very short runs. The trace keeps up to
20 accepted updates per turn and reports how many more were dropped.

## Reusing a listing after cd

Expand a call to see its working directory and, when different, the origin
of its results. In Sample, this program reads field-notes.md from the
workspace root and previous-night.txt from archive.

```python
r = tools.ls()
folder = r.stdout.lines()[0]
a = tools.ls(folder)
cd(folder)
tools.cat(r.stdout.lines()[1])
cd()
tools.cat(a.stdout.lines()[0])
```

Saved names remain relative to the directory they came from. Joining two
handles uses the left handle's origin. User text follows the current directory.

## Executable flags

In Act, open Examples and select **List all entries with sizes**.
Try `tools.ls(tools.ls.flags.a)` to include hidden entries without adding
metadata to each line. Think sees the same [flag interfaces](../controller/apprentice/typesys-prototype/experiment/78-think/README.md#flags).

## Restart and recovery

Studio saves each completed Think turn before displaying its final reply.
The local journal is in `~/Library/Application Support/Skyra Studio/Think`
under a conversation UUID. **History → Show in Finder** opens that location.
The files are private to your account and unencrypted. They contain conversation
text, program source, executable arguments, observations including file contents,
status traces and provider session metadata. Quit Studio before removing a
conversation directory. Removing it does not remove Claude's own records.

Opening a conversation reconstructs the interpreter from recorded responses
and observations. No provider or workspace calls are made during replay.
If the runtime produces different requests or state, replay stops and leaves
the original journal intact. Old observations reflect their original time.
Ask for a fresh read to see changes to a file.

A compatible session resumes Claude in its original working directory.
After a prompt change, a legacy import or an interrupted turn, the next message
starts a new Claude session with the committed exchanges as context. This
can cost more input tokens. If the provider no longer recognizes the saved
session, retry after the error to start a fresh provider session.
Only completed turns recover. A stopped program cannot resume mid-call.

The desktop helper accepts `--import-legacy PATH` for trusted pre-journal
Studio Claude JSONL transcripts. It reconstructs missing origin metadata and
replays complete turns locally before creating a new copy. Legacy notification
timestamps are unavailable. It never overwrites an existing conversation.
