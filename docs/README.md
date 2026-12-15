# Skyra documentation

Skyra Studio lets you investigate a workspace, propose an implementation, and review the evidence for a change. To run it, start with the [build instructions](../README.md) and [Studio guide](../studio/README.md). For a local test bundle, see [packaging](PUBLISHING.md).

## Follow a Think turn

Suppose you ask Think to read a Go function and explain it. Studio sends your request to a worker. A trusted Starlark program decides when to ask the model for a program or a reply. The worker evaluates that program under the workspace grants. The file read returns an observation that Think can inspect. Studio saves the completed turn before showing the final reply.

| Question | Guide |
| --- | --- |
| What keeps a program's values and checks its requests? | [Kernel](architecture/kernel.md) |
| Who decides whether the turn should continue? | [Image](architecture/image.md) |
| Which code reads the file or tests a candidate? | [Runtime](architecture/runtime.md) |
| What can Think do with a tool it discovers? | [Capabilities](architecture/capabilities.md) |
| What survives a crash or a worker switch? | [Durability](architecture/durability.md) |

These guides describe **runtime 110**. The [proposed separation of kernel, image and runtime](../ideas/kernel-image-runtime.md) supplies the vocabulary. The implementation still spans the Go packages in [typesys-prototype](../controller/apprentice/typesys-prototype/). Each guide identifies the changes still under discussion.

## Design history

- [Grips and invariants](grips-and-invariants.md) explains the motivation for Skyra.
- [History](HISTORY.md) traces the project through October 2026.
- [Proposals](proposals/README.md) collects earlier specifications and research, including the documents cited by Go code.
- [Open questions](../ideas/README.md) tracks the next experiments.
