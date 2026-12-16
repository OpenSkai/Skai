# Skyra

Skyra 2 treats intents as source. Reconstruction reads existing code into
intents and compiles them back, with a differential check against the
original. Construction, building from intents first, comes later. Both run
on one capability kernel.

- [system](system/README.md): the kernel, images and runtime, plus the
  workers Studio launches
- [studio](studio/README.md): the macOS desktop
- [ideas](ideas/README.md): design decisions and open questions, starting
  with [Studio on the kernel](ideas/studio-on-the-kernel.md)

Skyra 1, the ocap agent runtime, is on `main`.

## Build

Use macOS 14 or later, full Xcode, and Go 1.25 or newer. For Think, install
and sign in to the Claude CLI.

```sh
./studio/build.sh
./skyra
```

`./install.sh` builds the app and links the launcher at `~/.local/bin/skyra`.
`./scripts/check.sh` tests the system module and builds and verifies the app.

[License](LICENSE)
