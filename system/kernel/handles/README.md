# Handles

## Responsibility

Bind frame-local descriptors to resources in the process table. A binding
names a workspace file or directory, and rights on a directory apply beneath
it. Resolve each reference in the issuing frame and check its rights and
scope. `Open` derives a descriptor beneath an existing one with a subset of
its rights. It is logical, so replay derives the same table. The shell
manages live resources. The core tracks their logical identities and bindings.

[Authority and frame descriptors](../../../ideas/kernel-image-runtime.md#authority-and-frame-descriptors)
and [directory descriptors](../../../ideas/directory-descriptors.md)

[System layout](../../README.md)
