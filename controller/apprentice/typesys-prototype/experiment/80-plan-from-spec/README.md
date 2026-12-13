# 80 · Human-held bootloader

From the Skyra repository root, boot the registered Plan node with a spec.

```sh
tree=$(./skyra-boot plan /path/to/spec.md)
echo "$tree"
cat "$tree"
```

The command saves a new private `tree-*.yaml` beside the spec and prints
its absolute path. Keep the path and review or edit the file. Planning stops
here. To run the saved work, invoke the bootloader again.

```sh
./skyra-boot "$tree"
```

Each invocation loads the current file. The reference is a path, so edits
change what will run. Moving the file changes the workspace. The second
invocation needs only the tree and the files it works on.

## What runs

- The trusted `plan` reference resolves to [planner.yaml](planner.yaml) and
  [planner.star](planner.star) on the Act image. Its read-only shell reads
  `spec.md` (32 KiB maximum). Its local `plan` executable asks Claude for
  one YAML tree. Invalid responses fail before the loader saves a file.
- A YAML reference resolves to a tree. Every node declares its goal, image,
  directory and executable list. Directories are relative to the tree file.
  A child stays inside its parent directory and can use a subset of its
  parent's read-only executables. The loader checks the whole document
  before running any node and opens each directory under its parent root.
- Children run in listed order before their parent. The parent receives
  their returned answers as `received.results`, in order. A failed child
  stops the run. Act asks for one Starlark program and returns the answer
  handles from `done`, or the evidence when there are no answer pairs.
  Think runs one conversational turn and returns its message. The root
  answer goes to stdout.

Both invocations use the signed-in Claude CLI. Planning sends the spec.
Running a tree sends node definitions and child answers, and Think can
send read-only tool observations. Review the tree and workspace before
running it. The YAML cannot register new executables or supply image source.

## Build and verify

From the Skyra repository root with Go installed, rebuild the binary
used by the `skyra-boot` symlink.

```sh
cd controller/apprentice/typesys-prototype
go build -o ../../../build/skyra-boot ./experiment/80-plan-from-spec/cmd/boot
go test -race ./...
cd experiment/80-plan-from-spec
go run ./cmd/plan -check example/tree.yaml
```

The offline check validates [the sample tree](example/tree.yaml) and
initializes its root without opening proposed directories or running work.
The original `go run ./cmd/plan example/spec.md` still prints YAML directly.
