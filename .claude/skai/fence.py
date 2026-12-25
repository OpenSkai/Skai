#!/usr/bin/env python3
"""Keeps a Skai worker in its room. Runs before each tool call: fence.py <role>

Files are checked by path. Shell commands are rewritten to run inside the macOS sandbox,
so the limits hold for whatever they start. Anything unexpected is refused.
"""
import json, os, re, shlex, sys

ROOMS = os.path.realpath(os.environ.get("SKAI_ROOMS", "/private/tmp/skai-rooms"))
HOME = os.path.realpath(os.path.expanduser("~"))
REPO = os.path.realpath(os.environ.get("CLAUDE_PROJECT_DIR") or os.path.join(os.path.dirname(__file__), "../.."))
ROLES = ("attack", "build", "check", "crawl")


def inside(path, root):
    return path == root or path.startswith(root + os.sep)


def main():
    role = sys.argv[1]
    if role not in ROLES:
        raise ValueError(f"no role {role}")
    call = json.load(sys.stdin)
    tool, given = call["tool_name"], call["tool_input"]
    own = os.path.join(ROOMS, ".own", role)  # for caches and temporary files
    os.makedirs(os.path.join(own, "tmp"), exist_ok=True)
    room = re.compile("^" + re.escape(ROOMS) + "/[^/.][^/]*/" + role + "(/|$)")

    if tool in ("Read", "Write", "Edit"):
        path = os.path.realpath(given["file_path"])
        mine = room.match(path) or inside(path, own)
        if role == "crawl":
            mine = tool == "Read" and (inside(path, REPO) or inside(path, ROOMS))
        if not mine:
            raise PermissionError(f"{role} cannot {tool.lower()} {path}")
        return
    if tool == "SubagentHandback":  # how a worker hands its report back
        return
    if tool != "Bash":
        raise PermissionError(f"{role} has no use for {tool}")
    if given.get("dangerouslyDisableSandbox"):
        raise PermissionError("the room cannot be left")

    q = json.dumps
    rooms = f'(regex #"^{re.escape(ROOMS)}/[^/.][^/]*/{role}(/|$)")'
    reads = f"(subpath {q(REPO)}) (subpath {q(ROOMS)})" if role == "crawl" else rooms
    writes = "" if role == "crawl" else rooms
    profile = f"""(version 1) (allow default)
(deny network*) (allow network* (local ip "localhost:*")) (allow network-outbound (remote ip "localhost:*"))
(deny signal) (allow signal (target same-sandbox))
(deny file-write*) (allow file-write* {writes} (subpath {q(own)}) (regex #"^/dev/(null|zero|tty|stdout|stderr|fd/.*)$"))
(deny file-read-data (subpath {q(HOME)}) (subpath "/private/tmp") (subpath "/private/var/folders"))
(allow file-read-data {reads} (subpath {q(own)}) (subpath {q(HOME + "/go/pkg/mod")}))"""
    start = REPO if role == "crawl" else own
    env = f"TMPDIR={shlex.quote(own + '/tmp')} GOCACHE={shlex.quote(own + '/go')} GOFLAGS=-mod=mod GOPROXY=off GIT_OPTIONAL_LOCKS=0 GIT_CONFIG_GLOBAL=/dev/null"
    given["command"] = (f"cd {shlex.quote(start)} && {env} /usr/bin/sandbox-exec -p {shlex.quote(profile)} "
                        f"/bin/bash -c {shlex.quote(given['command'])}")
    print(json.dumps({"hookSpecificOutput": {"hookEventName": "PreToolUse", "updatedInput": given}}))


try:
    main()
except Exception as e:
    print(f"Refused: {e}", file=sys.stderr)
    sys.exit(2)
