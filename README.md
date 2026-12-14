# Skyra Studio

Skyra Studio is a macOS workbench for investigating code, describing what a
function should do, and reviewing a reconstructed implementation against the
original. Think can propose a change. You can inspect the evidence, ask for a
revision, or accept it.

## Start here

Use macOS 14 or later, full Xcode with Swift 5.10 or newer, and Go 1.25 or
newer. For Think, install and sign in to the Claude CLI. The bundled smoke
test runs without a model.

```sh
./studio/build.sh
./skyra
```

To build and link the launcher at `~/.local/bin/skyra`, run `./install.sh`
instead. Keep the checkout in place. The launcher opens the local Studio app.

The local build starts in this repository. Use ⌘O to select another folder
and review grants before sending a prompt. Files read during a Think session
may be sent to the provider. Read the [Studio guide](studio/README.md) for
permissions, native Go execution, conversation storage and replay limits.

## Explore the runtime

Start with the [architecture guides](docs/README.md) for a walkthrough of a Think turn and the decisions still open after runtime 110.

- [Studio worker](controller/apprentice/typesys-prototype/experiment/studio/) connects the UI to versioned experiments.
- [Runtime images](controller/apprentice/typesys-prototype/experiment/79-runtime-images/) define the interpreter and trace machinery.
- [Reconstruction](controller/apprentice/typesys-prototype/experiment/92-reconstruction/) compares candidate behavior on sampled inputs.
- [Behavior revisions](controller/apprentice/typesys-prototype/experiment/107-behavior-revisions/) record intentional differences for review.
- [Implementation state](controller/apprentice/typesys-prototype/experiment/108-implementation-state/) distinguishes installed code from current verification evidence.
- [Kernel, image, runtime](ideas/kernel-image-runtime.md) describes a proposed restructure.

## Verify a checkout

Run `./scripts/check.sh` on macOS to test and vet both Go modules, build the
app and verify its local signature. For the UI smoke test, run
`"build/Skyra Studio.app/Contents/MacOS/Studio" --smoke` from the repository
root. The [verification workflow](.github/workflows/verify.yml) runs the same
check script on macOS. The Go tests for `tree` and `model` replay the
[recorded JSON vectors](controller/apprentice/typesys-prototype/invariants/vectors/) as regression fixtures.

See [Studio packaging](docs/PUBLISHING.md) for a local test archive.

## Earlier work

The [pre-cleanup snapshot](https://github.com/skyraOS/skyra/tree/4e60092717a1a61285ea4c836085188187a7b821) preserves experiments 65–76, the
original desktop and browser clients, controller-era packaging, demo media,
and historical reports. The old controller had already been removed from
that snapshot. Earlier design notes in `docs/` and `ideas/` describe the
versions they were written against. The terminal renderer remains under
test in [tui](tui/). The former `skyra tui` and `skyra demo` commands are
retired on this branch.

[License](LICENSE)
