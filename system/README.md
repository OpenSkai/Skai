# Skyra system

This is the target layout for the `skyra/system` Go module. It contains no executable packages yet. Studio still builds the [existing implementation](../controller/apprentice/typesys-prototype/).

The [architecture guides](../docs/README.md) describe runtime 110 and the [restructure proposal](../ideas/kernel-image-runtime.md) explains the intended boundaries.

## Kernel

Enforce the rules shared by all images.

- [Node](kernel/node/README.md)
- [Process](kernel/process/README.md)
- [Handles](kernel/handles/README.md)
- [Capabilities](kernel/capabilities/README.md)
- [Journal](kernel/journal/README.md)

## Image

Define the policy for each kind of turn.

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
