# Experiment 92 — Reconstruct a Go function

The first target is `lineCount` in `act/pages.go`. It counts LF-delimited
lines for Think's held-value summaries. Empty text, blank lines and trailing
line endings exercise different parts of its contract.

1. Open the Skyra workspace in Studio. Start or restore a Think conversation.
2. In **Plan**, import the project if needed. Find **lineCount** and read
   its saved intent. Select **Reconstruct… → Generate with Act**.
3. Review the two declarations. Choose **Verify** to compile and run native
   Go tests in a temporary copy of the module. Only run trusted projects.
   Expand a result to see diagnostics or a counterexample.
4. **Accept and build runtime** creates a versioned binary under
   `build/runtimes/92-<hash>/skyra-node`. **Switch Think** asks the
   supervisor to validate the conversation and hand over the next turn.
   Without an open Think channel, use the Runtime menu after opening one.
5. Ask Think to compare `runtime.version` with its previous value and
   inspect the summary of a held multi-line tool result. The Runtime menu
   supports rolling back the binary.
6. **Apply to source…** separately replaces the declaration in the working
   file after confirmation. Plan rescans the project. Use **Save tree** to
   persist the new implementation digest. Runtime rollback leaves source
   edits in place. Rejecting an unbuilt draft discards it.

## Boundaries

- The Act image runs in a fresh temporary directory with a single write
  grant. Its trusted Starlark program writes the model response as data.
  The tool-free Claude session receives the intent, exact signature and
  allowed dependency interfaces. The original body, repository, test inputs
  and Think transcript are excluded from the prompt.
- This version handles non-method, non-generic Go leaves with one string
  input and one int, bool or string output. A standalone Go type check
  excludes workspace symbols and allows a small set of strings functions
  when that package is already imported. The candidate must preserve the
  signature and compile in the existing file without changing imports.
- Verification stages Go sources, module files, Starlark, YAML and testdata.
  It uses the local Go toolchain and cached modules. Tests run with the
  user's native permissions. The staging directory isolates files for review
  but provides no OS security sandbox. Tests requiring other assets may fail.
- A generated package test compares the candidate to the original on 5,470
  inputs including short byte sequences, Unicode, invalid UTF-8, empty
  input and a long string. Agreement is evidence over those cases. Both
  implementations can still violate the intent.
- Build and source approval recompute the staged input fingerprint and check
  the target node, project, branch and commit. A change requires fresh
  verification. The runtime build additionally checks that the target is
  compiled into Skyra's Studio worker.

From the Go module, run `go test ./experiment/92-reconstruction` for the
offline Act, mismatched behavior, stale input and source replacement tests.
