# 79 — One runtime, two Starlark images

Can [77's Act](../77-act-bootloader/README.md) and [78's Think](../78-think/README.md)
use the same runtime, with a trusted program choosing how each node runs?

The node still carries only goal, directory and executables. The caller chooses
an image separately. Studio remains on its original implementations.

```go
r, err := images.Boot(n, images.Think()) // or images.Act()
if err != nil {
    return err
}
result, err := r.Run(input, driver)
```

[act.star](images/act.star) starts fresh and evaluates the supplied program.
[think.star](images/think.star) remembers each message, interprets model
responses, retries malformed replies and decides when to run a program or
return text. Its top-level variables persist between calls to Run. The image
sets the 16-response turn limit. Each Run corresponds to one user turn or
one supplied program. The host decides when to supply the next input.

## Running it

Run these commands from `skyra/controller/apprentice/typesys-prototype`.
The Act example uses the real read-only directory listing and no provider.

```sh
go test -race ./experiment/79-runtime-images/...
go build -o /tmp/skyra79 ./experiment/79-runtime-images/cmd/run
demo=$(mktemp -d)
/tmp/skyra79 -image act -record "$demo/act.json" \
  experiment/77-act-bootloader/example.json experiment/77-act-bootloader/example.star
/tmp/skyra79 -image act -replay "$demo/act.json"
```

The following starts live Think through the signed-in Claude CLI. The node
goal opens the conversation. Send one message per line and use EOF to exit.
Claude receives messages, programs and observations including file contents.

```sh
/tmp/skyra79 -image think experiment/77-act-bootloader/example.json
```

Offline Think replay accepts version 1 Studio journals and version 2 traces.

```sh
/tmp/skyra79 -image think -replay /path/to/history.json
```

Recording is opt-in. Choose a new file outside the workspace. Traces contain
unencrypted inputs, responses and file observations. The writer publishes
completed turns atomically. The CLI replay command verifies and exits. In Go,
Trace.Replay returns the reconstructed runtime. Continuing with a live model
also requires the caller to restore or seed its provider session.

## Boundary

The runtime loads the trusted image once and freezes its globals. Each image
defines a stable system string and main(input). Both see the node JSON, the
library description, command usage, JSON helpers and five operations.

| Primitive | Effect |
| --- | --- |
| fresh() | Reset the working frame and user program environment |
| remember(text) | Store a user message and return the new prompt segment |
| state() | Render the current state without repeating observations |
| ask(delta) | Request a raw response from the driver |
| evaluate(source) | Run a Skyra program and return new observations and its outcome |

Only the driver invokes the provider, executes commands and delivers status
events. Evaluation still suspends on the Go call stack. Programs run through
the existing Skyra library in a separate Starlark environment. They cannot
call image primitives, load files, or add executable grants. The CLI embeds
the two trusted images. Never use a model response as image source.

## Evidence

On 2026-12-12, the Think image replayed four local Studio journals offline.
It matched 41 completed turns, 67 model input deltas, 80 executable requests
and 16 notifications. No live requests or workspace reads took place during
replay. The original journals remain private. These counts demonstrate
compatibility on recorded runs. They do not measure live model quality or cost.

The tests compare Act frames and returns against 77, and Think prompts,
deltas and effects against 78. They also exercise a third image, failed
turns, isolation, replay continuation and mismatched calls. New traces pin
the SHA-256 of the image source and check the system prompt. Version 1 logs
predate image hashes and are checked by replaying their recorded behavior.
