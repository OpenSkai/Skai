# Image

An image is the trusted program that directs a turn. Its Starlark source defines how to ask for work, evaluate a response, and decide when to return. The worker stores the running state separately.

## How Think starts

[Runtime 110](../../controller/apprentice/typesys-prototype/experiment/110-local-inspection/image.go) checks the node's requested executables against the Human grant. It takes [109's image](../../controller/apprentice/typesys-prototype/experiment/109-on-demand-help/image.go), enables local inspection in the source and adds the capability catalog command. [Boot](../../controller/apprentice/typesys-prototype/experiment/79-runtime-images/runtime.go) computes the SHA-256 digest of that source.

The [Think program](../../controller/apprentice/typesys-prototype/experiment/109-on-demand-help/think.star) asks for one response at a time. A program can investigate and leave observations for another step. A tree proposes a plan. A message finishes the turn. For example, Think can read a file in one step and inspect a held result in another without reading the file again.

## Interface and identity

Boot installs `declare`, `remember`, `fresh`, `state`, `ask` and `evaluate` as Starlark builtins. A live `ask` needs a model driver. The proposed interface would version these operations and make provider access an explicit [capability](capabilities.md).

The image digest identifies the source. The worker version identifies a build label. A worker can support multiple historical images. During [replay](durability.md), Studio uses the recorded image digest to select compatible behavior.

## Changing policy

Keep a replay path for older conversations when changing the turn loop. Test that a saved turn still produces the same requests and reply. An unknown image or a changed request can prevent the conversation from reopening. A [worker switch](runtime.md) also changes native code, so use a trusted build.
