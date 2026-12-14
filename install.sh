#!/bin/bash
# Build in place and add a per-user launcher without replacing other installations.
set -euo pipefail
cd "$(dirname "$0")"
root=$(pwd -P)
if [[ $(uname -s) != Darwin ]]; then
  echo "Skyra Studio requires macOS 14 or later." >&2
  exit 1
fi
for tool in go xcode-select; do
  command -v "$tool" >/dev/null || { echo "Missing $tool. Install Go 1.25+ and Xcode." >&2; exit 1; }
done
bin="$HOME/.local/bin"
link="$bin/skyra"
if [[ -e "$link" || -L "$link" ]]; then
  if [[ ! "$link" -ef "$root/skyra" ]]; then
    echo "Leaving existing $link untouched. Run ./studio/build.sh and ./skyra instead." >&2
    exit 1
  fi
fi
./studio/build.sh
mkdir -p "$bin"
if [[ ! -L "$link" && ! -e "$link" ]]; then
  ln -s "$root/skyra" "$link"
fi
printf 'Launch Studio with %s\n' "$link"
case ":$PATH:" in
  *":$bin:"*) ;;
  *) echo 'To use skyra by name, add $HOME/.local/bin to your PATH.' ;;
esac
