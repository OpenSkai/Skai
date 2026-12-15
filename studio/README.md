# Skyra Studio

A standalone macOS 14+ client for the [Skyra system runtime](../system/README.md).
See the [cutover decisions](../ideas/seam.md#studio-cutover--2026-12-15) for the
desktop contracts and compatibility limits.
The original Skyra desktop app and its data are independent.

Build from this directory with Xcode and Go 1.25 installed.

```sh
./build.sh
open "../build/Skyra Studio.app"
```

The local build opens in the Skyra repository. A standalone copy outside the
repository defaults to the bundled Sample folder. Saved conversations reopen
in their original workspaces. Use ⌘O to select a workspace and set the
**Human** and **Think** grants. Human sets the upper bound for executable
trees. Think can call `tools.capabilities()` to see that catalog, and can
directly run only the tools selected for Think. See
[Experiment 84](../controller/apprentice/typesys-prototype/experiment/84-human-capabilities/README.md).
The Human-only tools `write`, `edit`, and `mkdir` start disabled. Enable them
in ⌘O to use them locally or delegate them to Act. Completed changes persist
if a later step fails. See [Experiment 85](../controller/apprentice/typesys-prototype/experiment/85-first-writes/README.md).
Changing access resets both sessions. Only grant a folder you are comfortable
sharing with your model.

- **Think** (⌘1) uses Return or ⌘Return to send and ⇧Return for a new line.
  It uses the signed-in Claude
  CLI from the Skyra Think harness. The provider receives messages and
  observations, including any file contents the model reads. Suggested
  questions populate the composer for editing before sending.
  After a reply, use **Runtime → Switch runtime…** to try a trusted
  replacement worker in this conversation. Build one from the Skyra root
  with `./build-runtime system-test`. The same menu offers rollback. Reopening
  the conversation starts the bundled worker again.
  See [Experiment 91](../controller/apprentice/typesys-prototype/experiment/91-runtime-supervisor/README.md).
  With ls and cat granted, ask Think how far the workspace has progressed
  toward a Skyra program. It can discover the conversion suite,
  inspect gaps and read project evidence across conversations. See
  [Experiment 93](../controller/apprentice/typesys-prototype/experiment/93-conversion/README.md).
  After importing in Plan, ask Think to propose a batch of intents as one
  tree commit. Open **Pending approvals** above the Think composer to compare
  all affected nodes, then choose **Accept all** or **Reject**. Acceptance wakes idle Think.
  Studio reopens the last conversation without making model requests.
  Use **Continue Think** for an acceptance missed before restart.
  See [Experiment 95](../controller/apprentice/typesys-prototype/experiment/95-conversation/README.md)
  and [Experiment 94](../controller/apprentice/typesys-prototype/experiment/94-tree-commits/README.md).
  Choose **Plan → Reconstruction** to find eligible Go functions in focus,
  or ask Think to reconstruct a named function. Click its reference
  in the reply to inspect the candidate beside chat.
  See [Experiment 96](../controller/apprentice/typesys-prototype/experiment/96-think-reconstruction/README.md).
  Enable **Native Go** beside the Think composer for trusted workspaces to let
  Think verify held candidates and build matched runtimes. Native tests run
  with your account permissions. Applying source and switching workers remain
  manual. See [Experiment 97](../controller/apprentice/typesys-prototype/experiment/97-think-verification/README.md).
  In **Plan → Reconstruction → Blocked**, inspect the reason a Go function
  or method is excluded. Open a new verification result to inspect sample
  coverage, intent warnings and the first counterexample on divergence.
  See [Experiment 98](../controller/apprentice/typesys-prototype/experiment/98-verification-evidence/README.md).
  After an unrelated commit on the same branch, verify the existing candidate
  again. Check and build approvals stay tied to the original inputs. See
  [Experiment 99](../controller/apprentice/typesys-prototype/experiment/99-reusable-candidates/README.md).
  Verification includes literal probes and flags constant-output agreement as
  inconclusive. Reverify old candidates before building or applying them.
  See [Experiment 100](../controller/apprentice/typesys-prototype/experiment/100-evidence-gate/README.md).
  With Native Go enabled, ask Think to propose a single implementation commit
  for related candidates. Open the batch in **Pending approvals** to review changes by
  file and **Accept commit** to update source and the Skyra tree after the
  combined checks pass. See [Experiment 101](../controller/apprentice/typesys-prototype/experiment/101-implementation-commits/README.md).
  The conversion summary counts accepted implementations as both applied
  and matched while their evidence is current. Verification works on the
  working tree before a Git commit. See [Experiment 102](../controller/apprentice/typesys-prototype/experiment/102-applied-evidence/README.md).
  If one acceptance changes another batch’s module, enable **Native Go** and
  choose **Reverify** in the remaining review before accepting. Think can
  query `tools.conversion.pending()` to find open reviews across turns.
  See [Experiment 103](../controller/apprentice/typesys-prototype/experiment/103-pending-approvals/README.md).
  Ask Think to challenge a function before verification. A separate Act
  session generates inputs from the signature and intent alone. Inspect
  **Challenger** in the verification details to see expected and actual results.
  See [Experiment 104](../controller/apprentice/typesys-prototype/experiment/104-isolated-challenges/README.md).
  Run the challenge again on an older input-only suite to add predictions.
  See [Experiment 105](../controller/apprentice/typesys-prototype/experiment/105-three-way-verification/README.md)
  for agreement categories, unsure predictions and counterexample sources.
  Ask Think to explore the workspace and draft a tree. The first draft opens
  beside chat when the inspector is closed. Follow `$tree` while revising, then
  select **Review in Act**. A held tree runs relative to the original Think
  workspace. **Run tree** starts execution. See [Experiment 83](../controller/apprentice/typesys-prototype/experiment/83-think-tree/README.md).
  Hover over a citation for a preview or click to read it beside the conversation.
  The inspector stays open while you type and send. Right-click to pin the current version or follow a variable like `$spec`.
  Each reply includes a system-owned `$context` snapshot. Pin `$context` for
  live updates or a numbered snapshot such as `$C4` for that turn. Viewing
  these values stays local. See [Experiment 82](../controller/apprentice/typesys-prototype/experiment/82-think-references/README.md).
  Think can hold and inspect pages of results and call an isolated, tool-free
  Judge for selected data. Each judgment makes a separate Claude request.
  See [Experiment 88](../controller/apprentice/typesys-prototype/experiment/88-selective-context/README.md).
  [Experiment 89](../controller/apprentice/typesys-prototype/experiment/89-repl-ergonomics/README.md)
  adds local search over held text, reasons for uncertain judgments and a
  live call budget. Switch tabs during a run to browse the project. An
  hourglass marks the active tab and replies stay with their conversation.
  Studio runs one task at a time.
  In an imported project, select a node in Plan and choose **Ask Think**.
  Review even a single suggested intent in **Pending approvals** in Think.
  A fresh scan checks the node revision before acceptance. Expand **Identity**
  to inspect the full node and tree revisions.
  See [Experiment 90](../controller/apprentice/typesys-prototype/experiment/90-intent-review/README.md).
- **Plan** (⌘2) opens the workspace tree. To try reconstruction, select
  `lineCount` in an imported Skyra project and choose **Reconstruct…**.
  Review the candidate before running native tests. Building and switching
  Think leave the workspace source intact. See
  [Experiment 92](../controller/apprentice/typesys-prototype/experiment/92-reconstruction/README.md).
  Use the scope icon next to a
  directory to focus the outline, filters and search. Click the workspace
  name to clear focus. **Use in Think** stages the focus for the next
  message when Think has both ls and cat. Go documentation supplies initial intents. Select a
  declaration to review the signature, intent and source. Human intent edits
  survive rescans. Import or save to persist the whole workspace tree in
  `.skyra/project.json`. Commit it with the source to inspect previous revisions.
  See [Experiment 87](../controller/apprentice/typesys-prototype/experiment/87-workspace-plan/README.md).
- **Act** (⌘3) loads a saved tree for review. **Run tree** executes it using
  the tree’s own folder and the subset of Human grants listed on each node. Child answers and Think
  observations can go to Claude. Dropping a file only previews it.
  **Starlark editor** runs a local program with ⌘Return using the sidebar
  workspace. **Human · Create** lets you pass strings to tools and keep variables
  across runs for the same goal. Use the reset arrow to clear them.
  **Act · Derive** starts fresh and requires handles. See
  [Experiment 81](../controller/apprentice/typesys-prototype/experiment/81-image-context/README.md).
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

New Think conversations run on protocol 2. Studio writes the proposed work
before dispatch and commits its outcome before continuing. **History** shows
both generations. Entries labeled **Runtime 110** reopen with their bundled
legacy worker. Starting a new conversation uses the system worker.

**History → Show in Finder** opens `~/Library/Application Support/Skyra Studio`.
New conversations live under `System/<UUID>`. The small history.json header
describes the workspace and grants. The run.jsonl journal contains the pinned
program, inputs, tool requests, observations and provider session metadata.
Older histories stay under `Think/<UUID>`. Plan changes, write-enabled editor
sessions and YAML executions have separate journals under `Plan`, `Editors`
and `Trees`. These files can include source code and file contents. They
are unencrypted. Quit Studio before removing a run. Removing a run does
not remove the provider's own records.

Restoring Think checks each recorded request against the interpreter. The
host refreshes current review decisions for the inspector. No model calls
or workspace mutations are repeated. Historical observations retain their
original values. Ask Think to read again for current contents.

The provider resumes a matching session with only the new input. After
a recorded provider failure, the next message starts a fresh session with
committed exchanges. Mismatched replay or an unresolved intent stops the
worker. Inspect the affected workspace and journal before retrying any
interrupted operation. The desktop app has no automatic reconciliation.

For trusted pre-journal transcripts the legacy helper in
`Contents/MacOS/Legacy/skyra-node` retains `--import-legacy PATH`.
