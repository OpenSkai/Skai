# Skyra

read the code

## Build

Use macOS 14 or later, full Xcode, Node.js with npm, and Go 1.25 or newer. For Think, install
and sign in to the Claude CLI.

```sh
./studio/build.sh
./skyra
```

For the separate [Pencils studio](studio/README.md#skyra-pencils), run
`./studio/build.sh --pencils` and `open "build/Skyra Pencils.app"`.
The default launcher still opens Planets.

`./install.sh` builds the app and links the launcher at `~/.local/bin/skyra`.
`./scripts/check.sh` tests the system module and builds and verifies the app.

[License](LICENSE)
