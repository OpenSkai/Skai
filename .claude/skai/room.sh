#!/bin/bash
# Makes a room for one worker and prints its path: room.sh <run> <attack|build|check> [file or folder to put in it ...]
set -euo pipefail
rooms=${SKAI_ROOMS:-/private/tmp/skai-rooms}
run=$1 role=$2; shift 2
[[ $run =~ ^[A-Za-z0-9_-]+$ && $role =~ ^(attack|build|check)$ ]] || { echo "usage: room.sh <run> <attack|build|check> [files]" >&2; exit 1; }
room=$rooms/$run/$role
[[ ! -e $room ]] || { echo "$room is taken; use another run name" >&2; exit 1; }
mkdir -p "$room"
for f in "$@"; do cp -R "$f" "$room/"; done
echo "$room"
