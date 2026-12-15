# Capabilities

## Responsibility

Check invocation rights and node declarations against Human approval, program policy and workspace limits. Enforce the active frame’s grants on calls, handle access and communication.

Descriptor rights are a closed vocabulary: `read`, `list`, `write`, `edit`
and `mkdir`. The operation table maps each file operation, including
composite runtime tools, to the descriptor rights it needs and any non-file
capability such as `native_go`. Tools don't get their own right names.

[System layout](../../README.md)
