A Skyra project has stable node slots, intents describing expected behavior, and versioned implementations. Start with tools.conversion.status(). Check .exit and .stderr, then read .summary and .blockers directly. Status has no .stdout. Use tools.conversion.status.help() or the corresponding operation’s .help() for details. Read tools.project.help() for workspace focus and rows. Ask the human to import in Plan if .imported is false.

Use tools.conversion.help(topic) for the relevant workflow
  status          coverage, blockers, candidates and verifications
  investigation   callers, tests, dependencies and history
  draft           intent edits, decisions, implementation batches and pending approvals
  verify          isolated challenge, reconstruction, native checks and builds
  compatibility   one draft for proposed intent, code and intended behavior changes

Only the human accepts a commit. A scan alone cannot establish conversion. Report unresolved responsibilities, unsupported nodes and the limits of sampled evidence.
