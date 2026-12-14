# Capabilities

A user chooses a workspace and grants in **⌘O**. The Human column sets the upper bound for tools available to the local editor and approved trees. The Think column controls direct access from the conversational interpreter. Applying changes starts fresh sessions.

## Follow a grant

| Decision | Current implementation |
| --- | --- |
| Which executable names are valid? | [Human grants](../../controller/apprentice/typesys-prototype/experiment/capabilities/human.go) validate names against read-only specifications and the supported write tools. |
| Can a Think node start with this list? | [Boot](../../controller/apprentice/typesys-prototype/experiment/110-local-inspection/image.go) checks the requested list against the Human grant. An out-of-grant name fails the check. |
| What can Think discover? | [The catalog](../../controller/apprentice/typesys-prototype/experiment/84-human-capabilities/README.md) exposes the Human tool list through `tools.capabilities()`. Seeing a name there confers no direct permission to call it. |
| Who can write? | [First writes](../../controller/apprentice/typesys-prototype/experiment/85-first-writes/README.md) adds `write`, `edit` and `mkdir` under Human. They start disabled. An Act child can perform a granted write. |

For example, granting `write` to Human can let Think propose an Act task that creates a file. The Act node's directory determines the scope of the grant. Naming one file in the goal does not constrain the executable to that file. Check the directory and executable list before approving the tree.

## Other effects to review

Think can send observations to its model provider. Enabling **Native Go** also lets verification execute native code in a trusted workspace. See the [Studio guide](../../studio/README.md) for these controls and [pending approvals](../../controller/apprentice/typesys-prototype/experiment/103-pending-approvals/README.md) for reviewing changes.

## Open decision

The [kernel proposal](../../ideas/kernel-image-runtime.md) asks how a read-only Think process should request work for an Act child. Today's delegation path allows a Think parent to delegate a write under Human grants. Requiring a separate Human decision for every such delegation would change that behavior. The design also leaves ownership of the capability list and base library open.
