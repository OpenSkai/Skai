# 81 · Context rules in images

The trusted Starlark image selects `context = "create"` (Human, Think)
or `context = "derive"` (Act, including the Plan node). Older images
default to derive. A program or YAML document cannot change this rule.

In Human and Think, local strings become held text at the point a handle
is needed by a tool, cd, words or done. Use create to bind one immediately.

```python
filename = "spec.md"
tools.cat(filename)
path = create("notes.md")
tools.head(path)
```

Each implicit conversion allocates a new level. Reusing a handle preserves
its level, source and path origin. Authored strings use the current directory.
The frame tracks authors by level and Think receives the new authors in its
delta. A tool observation retains its own level. Strings are operands, never
executable flags. Undefined Starlark names and missing held levels remain
errors. Executable grants and directory confinement still apply.

Studio uses the shared runtime. The Starlark editor starts on Human and
keeps its variables until the goal or image changes, a reset or a runtime
disconnect. Act starts fresh for each program. Think journals record the
image hash per turn. Older turns replay with creation disabled before the
current Think policy takes effect. Provider sessions restart when the system
prompt changes.

From the module root run `go test -race ./...` to check the images, Studio
bridge, planner and earlier experiments.
