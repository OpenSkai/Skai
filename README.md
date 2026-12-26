# Skai

read the code

- [skai3](skai3/README.md) is the engine that keeps what you draw, and [studio](studio/README.md) the app.
- [MODEL.md](MODEL.md) is what Skai is made of, in a few words. It is proposed, not built.
- [SUPERVISOR.md](SUPERVISOR.md) is where the engine is going next. It is proposed, not built.
- [HISTORY.md](HISTORY.md) is what the earlier experiments tried, and what they taught us.

## Build

Use macOS 14 or later, full Xcode, Node.js 20+ with npm, and Go 1.25 or newer. For Think, install
and sign in to the Claude CLI.

```sh
./studio/build.sh
./skai
```

The launcher opens [Skai Pencils](studio/README.md).

`./install.sh` builds the app and links the launcher at `~/.local/bin/skai`.
`./scripts/check.sh` tests the system module and builds and verifies the app.

[License](LICENSE)
