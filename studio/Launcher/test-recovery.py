"""python3 studio/Launcher/test-recovery.py PATH/Studio PATH/skai3

Run from the repository root. Use isolated drawings and recovery directories.
The launcher child passes its actual pipe ends to this test so it can choose
which frames reach Swift or Go before terminating a process. No sleep-based
crash windows. Use the standalone supervisor, not the app's Skai executable.
"""
from contextlib import contextmanager
import base64
import json
import os
from pathlib import Path
import select
import shlex
import socket
import struct
import subprocess
import sys
import tempfile
import time


class Pipes:
    def __init__(self, reader, writer):
        self.reader, self.writer = reader, writer

    def read(self, size):
        data = bytearray()
        while len(data) < size:
            if not select.select([self.reader], [], [], 9)[0]:
                raise TimeoutError("no frame")
            chunk = os.read(self.reader, size - len(data))
            if not chunk:
                raise EOFError("pipe closed")
            data.extend(chunk)
        return data

    def receive(self, expected):
        kind, length = struct.unpack(">cI", self.read(5))
        body = json.loads(self.read(length))
        assert kind.decode() == expected, (expected, kind, body)
        return body

    def send(self, kind, body):
        data = json.dumps(body).encode()
        frame = struct.pack(">cI", kind.encode(), len(data)) + data
        while frame:
            frame = frame[os.write(self.writer, frame):]


@contextmanager
def supervisor(*flags):
    with socket.socket(socket.AF_UNIX) as listener:
        Path("channel").unlink(missing_ok=True)
        listener.bind("channel")
        listener.listen()
        listener.settimeout(6)
        process = subprocess.Popen([skai, "studio", "-log", "drawing", "-studio", "./peer", *flags])
        try:
            with listener.accept()[0] as channel:
                _, fds, _, _ = socket.recv_fds(channel, 1, 2)
                writer, reader = fds
                try:
                    link = Pipes(reader, writer)
                    first = link.receive("V")
                    assert first["base"] is None
                    yield process, link, first
                    if process.poll() is None:
                        link.send("Q", {})
                finally:
                    os.close(writer)
                    os.close(reader)
            if process.poll() is None:
                assert process.wait(timeout=8) == 0
        finally:
            if process.poll() is None:
                process.kill()
                process.wait()


def environment(mode, failure=""):
    return dict(os.environ, SKAI_STUDIO_TEST=mode, SKAI_RECOVERY_DIR=str(Path.cwd() / "queue"),
                SKAI_RECOVERY_FAILURE=failure)


failures = ("write", "sync", "rename", "dirsync")


def capture(case):
    mode = {"drain": "drain", "surviving": "immediate", "lost-answer": "immediate"}.get(case, "draw")
    with supervisor() as (process, go, first):
        child = subprocess.Popen(
            ["/bin/sh", "-c", 'exec "$1" "$2" 3>&1 4<&0', "probe", studio, first["session"]],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
            env=environment(mode, case if case in failures else ""))
        try:
            swift = Pipes(child.stdout.fileno(), child.stdin.fileno())
            swift.send("V", first)
            receipt = swift.receive("I")
            assert receipt == dict(session=first["session"], delivery=first["delivery"])
            request = swift.receive("A")
            answer = None
            if case == "drain":
                start = time.monotonic()
                assert swift.receive("Q") == {}
                elapsed = time.monotonic() - start
                assert 4.7 < elapsed < 7, elapsed
                print("drain seconds", round(elapsed, 3))
            else:
                if case in ("lost-answer", "receipt"):
                    go.send("I", receipt)
                    go.send("A", request)
                    answer = go.receive("A")
                    assert "landed" in answer["done"], answer
                if case == "receipt":
                    # Deliver the committed view, suppress both its receipt
                    # and the answer. Reopen must still give a fresh full.
                    view = go.receive("V")
                    swift.send("V", view)
                    installed = swift.receive("I")
                    assert installed == dict(session=first["session"], delivery=view["delivery"])
                    assert installed != receipt
                if case == "both":
                    child.kill()
                # For 'both' Swift already installed, but neither its receipt
                # nor the request ever reached the supervisor.
                process.kill()
                process.wait()
                child.stdin.close()
            code = child.wait(timeout=8)
            messages = child.stderr.read().decode()
            assert "Saved" not in messages, messages
            if case == "drain":
                assert code == 0, messages
            if case in failures:
                assert "Recovery write failed" in messages, messages
            if case == "receipt":
                assert not any(r["kind"] == "installed" and r["delivery"] == installed["delivery"]
                               for e in entries() for r in e["records"])
            return request, answer
        finally:
            if child.poll() is None:
                child.kill()
                child.wait()
            for stream in (child.stdin, child.stdout, child.stderr):
                stream.close()


def entries():
    lines = Path("drawing").read_bytes().splitlines()
    return [json.loads(line[65:]) for line in lines[1:]]


def acts():
    return [c for entry in entries() for c in entry["crossings"] if "id" in c]


def verify(unresolved=None):
    result = json.loads(subprocess.check_output([skai, "verify", "drawing"]))
    assert not result["broken"] and not result["differ"], result
    assert result["open"] == ([] if unresolved is None else [unresolved]), result


def recover(mode="recover"):
    result = subprocess.run(
        [skai, "studio", "-log", "drawing", "-studio", studio],
        env=environment(mode), timeout=20, check=True, capture_output=True, text=True)
    assert "studio_exit=0" in result.stderr, result.stderr
    assert result.stderr.count(" started") == 1, result.stderr
    return result.stderr


def canvas(case):
    original, answer = capture(case)
    assert len(acts()) == int(case in ("lost-answer", "receipt"))
    if case == "both":
        assert not any(r["kind"] == "installed" for entry in entries() for r in entry["records"])
    if case in ("both", "write", "sync", "rename"):
        assert not list(Path("queue").glob("*.json"))
        expected = 0
    else:
        snapshot, = Path("queue").glob("*.json")
        items = json.loads(snapshot.read_bytes())["items"]
        assert json.loads(base64.b64decode(items[0]["request"])[5:]) == original
        if case in ("surviving", "lost-answer", "drain"):
            assert items[1]["undoOf"] == original["id"]
        if case == "conflict":
            # Bind this ID to a different valid stroke before Studio reopens.
            with supervisor() as (_, go, _):
                value = dict(original["made"]["value"], size=9)
                go.send("A", dict(original, made=dict(original["made"], value=value)))
                assert "landed" in go.receive("A")["done"]
        if case in ("conflict", "corrupt"):
            if case == "corrupt":
                snapshot.write_bytes(snapshot.read_bytes()[:-2])
            previous = snapshot.read_bytes()
            messages = recover()
            assert "paused" in messages and "Saved" not in messages, messages
            assert snapshot.read_bytes() == previous
            assert len(acts()) == int(case == "conflict")
            verify()
            return
        expected = 1 if case in ("dirsync", "receipt") else 2
    messages = recover("merge" if case == "merge" else "recover")
    assert "paused" not in messages, messages
    if expected:
        assert json.loads(snapshot.read_bytes())["items"] == []
        assert "Saved" in messages, messages
    recorded = acts()
    assert len(recorded) == expected, recorded
    if recorded:
        draw = recorded[0]
        assert draw["id"] == original["id"] and draw["session"] == original["session"]
        assert draw["delivery"] == original["delivery"]
        if expected == 2 and case != "merge":
            undo = recorded[1]
            assert undo["session"] == original["session"] != undo["receiving"]
            assert undo["dependencies"] == [draw["id"]], undo
    with supervisor() as (_, go, first):
        assert original["session"] != first["session"]
        assert [h["id"] for h in first["history"]] == [c["id"] for c in recorded]
        assert len(first["places"]) == (2 if case == "merge" else int(expected == 1)), first
        if answer:
            go.send("A", dict(original, made=dict(value=False, parts=[])))
            refusal = go.receive("A")
            assert refusal.get("conflict") and "act" not in refusal, refusal
            go.send("A", original)
            retried = go.receive("A")
            assert retried == dict(answer, session=first["session"]), (retried, answer)
    assert acts() == recorded
    verify()


def command():
    # Keep the command alive until the supervisor is dead. A second dispatch
    # would append another line, including during verification.
    Path("policy").write_text(json.dumps(dict(
        grants={"local": {"outbox": {"commands": ["send"]}}},
        commands={"send": [sys.executable, "-c", """
import pathlib, time
with open('count', 'a') as f:
    print('sent', file=f)
for i in range(500):
    if pathlib.Path('release').exists():
        break
    time.sleep(.02)
print('1')
"""]})))
    flags = ("-core", "outbox", "-grants", "policy")
    with supervisor(*flags) as (process, go, first):
        original = {k: first[k] for k in ("session", "drawing", "delivery", "by", "core")}
        original.update(id="send-1", op="act", made=dict(value=dict(to="send", send=1), parts=[]),
                        scene=dict(parts=[first["state"]], value=dict(
                            pending=[], scene=dict(view=None, brush={}))))
        go.send("A", original)
        deadline = time.monotonic() + 4
        while not Path("count").exists():
            assert time.monotonic() < deadline
            time.sleep(.01)
        process.kill()
        process.wait()
        Path("release").touch()
    with supervisor(*flags) as (_, go, first):
        go.send("A", original)
        answer = go.receive("A")
        assert answer["unresolved"] and answer["act"] == acts()[0]["n"], answer
    verify(answer["unresolved"])
    assert Path("count").read_text() == "sent\n"


def run(case):
    cwd = Path.cwd()
    with tempfile.TemporaryDirectory(dir=".") as root:
        os.chdir(root)
        try:
            # Keep the child alive until both pipe ends have been closed.
            Path("peer").write_text(f"""#!/bin/sh
exec {shlex.quote(sys.executable)} -c '
import socket
s = socket.socket(socket.AF_UNIX)
s.connect("channel")
socket.send_fds(s, [b"x"], [3, 4])
s.recv(1)'
""")
            Path("peer").chmod(0o700)
            if case == "command":
                command()
            else:
                canvas(case)
            print("PASS", case, flush=True)
        finally:
            os.chdir(cwd)


if __name__ == "__main__":
    studio, skai = [str(Path(path).resolve(strict=True)) for path in sys.argv[1:3]]
    for scenario in sys.argv[3:] or [
        "both", "surviving", "lost-answer", "receipt", "merge", "corrupt", "conflict", *failures, "drain", "command"
    ]:
        run(scenario)
