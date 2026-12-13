# 85 · First writes

In Studio, press ⌘O and enable the desired tools under Human. All three start
off. Applying workspace changes starts a new session. Think sees the granted
names through `tools.capabilities()` with `mutates` set to true. Its own REPL
stays read-only. A Think parent can delegate a write to an Act child.

Try this in **Act → Starlark editor → Human · Create** in a scratch folder.

```python
tools.mkdir("notes")
tools.write("notes/hello.txt", "Hello\n")
change = tools.edit("notes/hello.txt", "Hello", "Welcome")
done(change.stdout)
```

- `mkdir(path)` creates one directory under an existing parent.
- `write(path, text)` creates a new file exclusively.
- `edit(path, old, new)` replaces exactly one nonempty match in a regular
  file. It rejects ambiguous matches, including overlapping ones. It replaces
  the directory entry and copies permission bits. Other file metadata such
  as extended attributes may change.

The imperative shell resolves path handles from their origins under the node
root. Successful calls return an ordinary result with a directory receipt or
a display diff of the supplied spans in stdout. Check exit and stderr for
failure. A completed change survives later failure or cancellation.

## Running a proposed tree

Act derives its arguments from handles. Include exact text in the goal or
supply it through child results. Save this example as `tree.yaml` in a
scratch workspace and review the directory and executable grant.

```yaml
goal: Create hello.txt containing Welcome
image: act
directory: .
executables: [write]
```

From the Skyra repository run `./skyra-boot --allow=write /path/to/tree.yaml`.
The CLI defaults to read-only. A saved tree runs under its containing folder.
A tree passed from Think runs under the conversation workspace. The model
chooses the program at runtime. The grant covers the node directory, so a goal
naming one file does not restrict the executable to that filename.

The loader reports each successful change on stderr independently of the
model's final answer. Studio displays both in the run output.
