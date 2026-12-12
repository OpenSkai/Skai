# 78 — Think

From the typesys-prototype module root, with a signed-in Claude CLI, run

```sh
go run ./experiment/78-think/cmd/think -dir ./experiment/77-act-bootloader \
  -exec 'ls cat' 'How does this experiment work?'
```

The goal opens the conversation. Enter a follow-up on each line. EOF exits.
The CLI uses the existing Claude model default and accepts a model override
with `-model`. The provider receives the goal, user messages and observations
including file contents. Choose the directory accordingly.

## One conversation

Think and [Act](../77-act-bootloader/README.md) have separate entry points.
They share the three node fields and the Starlark library. A Think turn
can run several programs before returning a message. Top-level variables persist across programs and turns. Earlier arrivals remain available by name or handle. For example,
if the first program calls `tools.ls()` and the update shows its arrival
at level 4, the next program can use `tools.cat(held(4).stdout.lines()[0])`.

The core derives a new frame for each transition. The driver supplies
observations, asks the model and commits the turn on a message. A turn
allows up to 16 model replies. A provider error ends the CLI session.

The system prompt holds stable instructions, the library and the initial
node. One Claude session resumes with only the newly held values and the
program outcome. The active user level and next free level come last.
Earlier state lines are historical. This preserves a reusable prefix.
The tests verify the request sequence with a local stand-in for Claude.
They do not measure provider cache hits.

## Read-only commands

The default grants are all ten commands. Use `-exec` to narrow them.
The driver opens files relative to the node directory with Go's os.Root.
It supplies regular files on stdin to fixed executables. No shell parses
the arguments. Command syntax is intentionally limited.

| Call | Result |
| --- | --- |
| ls([directory]) | Sorted names, excluding hidden entries by default |
| pwd() | Configured node directory |
| stat(path) | Mode, bytes and modification time |
| du([path]) | Sum of regular file lengths in bytes |
| cat(path), head(path), tail(path) | Contents, first or last ten lines |
| grep(pattern, path) | Matching lines |
| wc(path), file(path) | Counts or format |

The four directory and metadata commands run in Go. The six file readers
use system executables with a five-second timeout. Supported switches are listed below.
Each output stream and directory listing is limited to 32 KiB. Large
outputs return an error. Use on local, stable directories. The reader
is not a general process sandbox.

Run `go test -race ./...` from the module root for both experiments.

## Working directory

The Starlark builtin `cd(path_handle)` changes the frame's working directory.
`cd("..")` goes up one level and `cd()` returns to the original grant.
The shell checks the directory through the opened root before the core
commits it. Failure stops the program without moving the frame. The
latest cwd travels in the active state at the end of each update.

## Variables and progress

Think keeps one Starlark environment for the conversation. A second
program can reuse a name assigned by the first, even after a user reply.

```python
listing = tools.ls()
files = listing.stdout.lines()
```

```python
notify("reading", "Checking the text files", listing)
for name in files:
    if name.text.endswith(".txt"):
        tools.head(name)
```

Globals are in memory and reset with the conversation. Assignments made
before a program stops remain available. The active state includes variable
names. Values stay inside the interpreter. Act creates a fresh environment
per run.

The builtin `notify(kind, text, ref=None)` sends a status to the person
using the app. Kinds are reading, searching, running, planning, waiting
and note. The second argument must be a one-line literal of at most 80
Unicode code points. A reference is displayed as a level such as $6.
No file contents are interpolated. The returned receipt exposes ok, seq,
dropped and reason. Invalid messages and calls over the 20-event turn
limit return ok=False without stopping the program. A receipt is not a
tool argument. No status or receipt is inserted into the held observations.
The CLI prints accepted updates on stderr.

## Paths from earlier observations

Every result records the original arguments in `.argv`, the working directory
at invocation in `.cwd`, and the base for relative paths in `.origin`.
For a successful listing the base is the directory listed. Other results
use the call's working directory. Fields, lines, slices, words and handles
recovered through `held(n)` keep that origin. Joins use the left operand.

Only path arguments use this metadata. A grep pattern stays literal.
User input has no origin and resolves against the current directory.
The workspace root still bounds reads and changes of directory.

## Flags

Each executable supplies its own flag handles. Put them before the operands.
The stable prompt lists only the flags of granted executables. A value
such as a filename starting with a dash is always an operand.

```python
listing = tools.ls(tools.ls.flags.a)
pattern = words(received.goal, "meteor")
for name in listing.stdout.lines():
    if name.text.endswith(".txt"):
        tools.grep(tools.grep.flags.i, tools.grep.flags.n, pattern, name)
```

| Executable | Supported flags |
| --- | --- |
| ls | a includes hidden entries, l adds mode, size and modification time, h formats sizes in long listings |
| grep | i ignores case, n numbers lines, v inverts selection, c counts matches, F matches fixed strings |
| cat | n numbers lines |
| wc | l counts lines, w words, c bytes |
| du | h formats sizes in binary units |
| file | b omits the input label |

Use plain ls or ls with a for names you will pass to another command.
Long listings are formatted for display. Flags are switches only. Pass
each separately. They require no extra node fields or grants.
