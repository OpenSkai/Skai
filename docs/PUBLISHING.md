# Packaging Skyra Studio

Run these commands from the repository root on macOS with full Xcode and Go 1.25+.

```sh
./scripts/check.sh
./scripts/package-studio.sh
```

The first command builds and checks the app. The second verifies the signature
and creates `build/Skyra-Studio.zip` with the app bundle at its root. It checks
the ZIP for corruption. Unpack it outside the repository to test the bundled
Sample workspace.

The manual [Package Skyra Studio workflow](../.github/workflows/release.yml)
runs the same commands and saves a GitHub Actions artifact. The app uses an
ad hoc signature and targets the build machine's architecture. It has no Apple
notarization. The workflow does not publish releases or change the Homebrew tap.

The [previous distribution process](https://github.com/skyraOS/skyra/blob/4e60092717a1a61285ea4c836085188187a7b821/docs/PUBLISHING.md)
applied to the original desktop client.
