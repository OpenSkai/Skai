# Runtime

Studio calls the versioned Go worker a runtime. The [proposed architecture](../../ideas/kernel-image-runtime.md) uses the word more narrowly for the executables that interact with the outside world. Today the worker also contains the interpreter and trusted images.

## Trace a tool call

In the [Studio worker](../../controller/apprentice/typesys-prototype/experiment/studio/main.go), `core.Run` receives a driver with three callbacks. `Ask` exchanges messages with the provider, `Exec` handles a tool request, and `Notify` emits progress.

The worker's `observe` function routes a request according to the current mode and command. In Think, help, capabilities, conversion, judge and tree requests go through the effects adapter. Other Think calls use the shell's held-value path. Human and Act use the shell directly. The worker fills in a missing origin, records the result when a turn is being captured, and sends an event to Studio.

For a code change, follow [reconstruction](../../controller/apprentice/typesys-prototype/experiment/92-reconstruction/README.md) into [verification](../../controller/apprentice/typesys-prototype/experiment/105-three-way-verification/README.md) and [behavior review](../../controller/apprentice/typesys-prototype/experiment/107-behavior-revisions/README.md). A sampled match describes the tested inputs. [Implementation state](../../controller/apprentice/typesys-prototype/experiment/108-implementation-state/README.md) tracks separately whether the exact source is installed and whether its evidence is current.

## Switch a Think worker

1. From the repository root run `./build-runtime local-1`. This produces `build/runtimes/local-1/skyra-node`.
2. After a completed Think reply, use **Runtime → Switch runtime…** and select that executable. Only select builds you trust. A native worker has your account's permissions.
3. Check that the replacement can [replay](durability.md) the conversation. Use the Runtime menu to roll back if needed. The prior worker must understand any turns recorded since the switch.

The [supervisor](../../controller/apprentice/typesys-prototype/experiment/91-runtime-supervisor/README.md) manages the open Think channel. Restarting Studio returns to the bundled worker. The other helpers in the [app bundle](../../studio/build.sh) stay in place. Rolling back a worker leaves workspace changes on disk.
