# Journal

## Planned responsibility

The shell persists the run journal. The core emits a commit request with
the proposed transition and intent. Only a matching durable acknowledgement
allows dispatch. Persist the observation and resulting transition before
publishing the result. Reconcile unknown outcomes before retrying.

Record the inputs and ordering needed to reconstruct suspended branches
through replay without repeating external effects.

[Journal transaction](../../../ideas/kernel-image-runtime.md#journal-transaction)

[System layout](../../README.md)
