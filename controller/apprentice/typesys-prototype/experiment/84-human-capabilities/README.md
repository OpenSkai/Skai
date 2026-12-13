# 84 · Human capabilities

Studio's workspace settings (⌘O) give each read-only executable two checkboxes.
Human controls what the local editor and approved trees can run. Think controls
what the conversational REPL can call directly. Turning off a Human grant also
removes it from Think. Both start with the ten existing read-only tools.

Think can inspect the human's catalog in a Starlark program.

```python
caps = tools.capabilities()
```

The host invokes the bundled `skyra-capabilities` binary with the session's
human grant list. The tool takes no model arguments. Its stdout is a JSON
array containing executable names and supported flags. The result is a
normal held observation. No executable in that list becomes callable through
the observation. The listing tool itself is unavailable inside proposed trees.

For example, grant Human both ls and grep, and grant Think only ls. Think
can list the workspace and propose grep in a draft, but cannot run grep.
The proposal validator checks the root against Human. The loader checks it
again when the user runs a held or saved tree. The tree validator checks
every child against its parent. A rejected tree starts no nodes.

Saved conversations retain their Human and Think lists. Older conversations
use their original list for both. Replay reads recorded observations instead
of invoking the catalog again.

## Shell

From the Skyra repository root, the standalone commands use all registered
read-only executables by default. Pass a comma-separated list to narrow that
invocation. An explicit empty list grants none. These commands are independent
of the active Studio session.

```sh
./skyra-capabilities --allow=ls,grep
./skyra-boot --allow=ls,grep tree.yaml
```

The catalog is built from Skyra's executable declarations. It never scans
the host PATH or accepts user-supplied executable paths.
