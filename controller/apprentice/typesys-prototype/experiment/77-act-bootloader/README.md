# 77 — Boot one act node

Can a single node run a Starlark program with only its named executables,
pausing at each call until the runtime returns an observation?

```json
{
  "goal": "Read the first file",
  "directory": "/example",
  "executables": ["ls", "cat"]
}
```

`Boot` takes this node. `Prompt` renders it with the Skyra library generated
from the same bindings used for execution. The caller supplies one program.

```python
listing = tools.ls()
if listing.exit.text != "0":
    give_up()
r = tools.cat(listing.stdout.lines()[0])
done(r.stdout, received.goal, r.stdout)
```

`Run` evaluates Starlark in a fresh act frame. Each executable emits the
same request, `Exec{Directory, Argv}`. Directory is the working directory.
The interpreter waits on the Go call stack while the driver supplies
`Observation{Exit, Stdout, Stderr}`. The library also records argv.
The result contains the frame and the program's final step or refusal.

The driver in the tests supplies fixed observations. Repeating a run with
the same observations reconstructs the result. The suspended stack lives
only for the duration of the call. The optional CLI supplies the same [read-only commands](../78-think/README.md#read-only-commands)
as Think. It prints the resulting frame and program end as JSON.

From the module root, run

```sh
go run ./experiment/77-act-bootloader/cmd/act \
  experiment/77-act-bootloader/example.json experiment/77-act-bootloader/example.star
```

Run from the module root with `go test ./experiment/77-act-bootloader`.
