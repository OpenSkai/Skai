# Kernel

The proposed kernel owns the rules that must hold regardless of which image runs. Today those rules are spread across the image loader, node evaluator and Act interpreter.

## From a node to a running program

1. A [node](../../controller/apprentice/typesys-prototype/experiment/node/node.go) describes the work, directory, requested executables and results. The descriptor can be serialized and used again.
2. [Boot](../../controller/apprentice/typesys-prototype/experiment/79-runtime-images/runtime.go) checks the requested image name and executable names, copies the node's lists and hashes the image source. It creates a frame and an interpreter session. The trusted image initializes without a live driver.
3. When the image calls `evaluate`, the node evaluator runs the supplied program in the [Act session](../../controller/apprentice/typesys-prototype/act/session.go). The image and evaluated program have separate interpreters. The session retains program globals across evaluations.
4. The [frame](../../controller/apprentice/typesys-prototype/act/lib.go) tracks held values, tools and execution context. [Handles](../../controller/apprentice/typesys-prototype/act/handle.go) let later programs refer to earlier values. The driver receives executable requests and returns observations.

The current Go type `images.Runtime` owns much of this state. An interrupted evaluation may have advanced the interpreter. Reboot and [replay](durability.md) reconstruct the last committed state.

## Proposed split

Use **process** for one running instance of a node. Move the session, working directory, author credentials and exit value into the process. Split the handle table out of the frame so it owns held values, tool handles and allocation. Keep conversion settings such as focus and Native Go with the runtime.

A useful test for a new kernel operation is whether every image needs the same enforcement. Checking a grant qualifies. Choosing how often to retry a task belongs to the [image](image.md). The [capabilities guide](capabilities.md) describes the remaining ownership questions.
