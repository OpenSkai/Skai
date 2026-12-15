# Durability

**Studio can recover completed Think turns. An interrupted turn may already have changed the workspace.** If Studio stops during a write, inspect the affected files before trying again.

## What Studio saves

The [worker](../../controller/apprentice/typesys-prototype/experiment/studio/main.go) collects the turn input, settings, image digest, model exchanges, tool requests and observations, progress events and reply. It clears a saved provider session ID before new model work so an interruption cannot silently resume a provider session that saw uncommitted work.

After a successful run, the worker appends the turn and saves the conversation before sending the final reply. The [history store](../../controller/apprentice/typesys-prototype/experiment/studio/history.go) writes a temporary file, syncs and closes it, then renames it to `history.json`.

The conversation directories under `~/Library/Application Support/Skyra Studio/Think` can contain file contents and model exchanges in plaintext. Use **History → Show in Finder** to locate one. The project's `.skyra/` records and the provider's own session history have separate lifetimes.

## What replay checks

The worker reconstructs interpreter state from recorded model responses and tool results. It can select a supported older image by digest. It compares the requested calls, reply, exchange and call counts, and status events. An unknown image or divergence stops restoration. Replay does not reissue writes or refresh a saved file read. Request another read to see the file as it exists now.

## Where recovery stops

A file operation can succeed before `observe` receives the result. The result can also be in memory when the worker stops before saving the turn. In either case, history alone cannot establish whether a write took effect. This is the [durability gap](../../ideas/durability-was-lost-during-experiments.md).

The proposed kernel would persist an intent before dispatching each effect and record its outcome afterward. An intent without an outcome would still require reconciliation. For example, a recovery test should interrupt a file creation after the file appears but before the result is recorded, then verify that restart detects the uncertain outcome without repeating the operation.

See the [earlier storage design](../proposals/durable-storage.md) and [fault model](../proposals/faults.md) for background.
