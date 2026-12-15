# Process

## Planned responsibility

Provide an isolated memory environment, a resource table and a cactus stack
within a run. Concurrent branches can share ancestor frames. Each invocation
holds its own credentials, descriptor bindings and working directory.

The core schedules frames according to program policy. A call stays within
the process. A spawn creates another process with its own cactus stack.
Sharing interpreter globals across branches remains an open question.

[System layout](../../README.md)
