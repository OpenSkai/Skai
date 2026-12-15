# Skyra system

This is the target layout for the `skyra/system` Go module. It contains no executable packages yet. Studio still builds the [existing implementation](../controller/apprentice/typesys-prototype/).

The [architecture guides](../docs/README.md) describe runtime 110 and the [restructure proposal](../ideas/kernel-image-runtime.md) explains the intended boundaries.

## Kernel

The [functional core](../ideas/kernel-image-runtime.md#functional-core-and-imperative-shell)
computes the next run state and effects from a pinned program, the current
run and an event. The imperative shell drives the loop, writes the journal,
dispatches authorized work and returns responses. Each process has a cactus
stack of node invocations.

- [Run](kernel/run/README.md)
- [Node](kernel/node/README.md)
- [Process](kernel/process/README.md)
- [Handles](kernel/handles/README.md)
- [Capabilities](kernel/capabilities/README.md)
- [Journal](kernel/journal/README.md)

## Image

Direct evaluation and context construction within a turn. The core applies
the program’s coordination and resource policies.

- [Think](image/think/README.md)
- [Act](image/act/README.md)

## Runtime

Carry out authorized operations and collect evidence.

- [Executables](runtime/executables/README.md)
- [Conversion](runtime/conversion/README.md)
- [Reconstruction](runtime/reconstruction/README.md)

## Host

Start and supervise workers and connect them to providers.

- [Supervisor](host/supervisor/README.md)
- [Provider](host/provider/README.md)
- [Boot](host/boot/README.md)
