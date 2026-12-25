"""Exercise the compiled page's recovery writer and replay with an isolated peer."""
import hashlib
import json
import os
from pathlib import Path
import struct
import subprocess
import sys
import tempfile


class Page:
    def __init__(self, directory, mode, session, fault="", history=()):
        self.session = session
        self.child = subprocess.Popen(
            ["/bin/sh", "-c", 'exec "$1" "$2" 3>&1 4<&0', "probe", sys.argv[1], session],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
            env=dict(os.environ, SKAI_STUDIO_TEST=mode, SKAI_RECOVERY_DIR=directory,
                     SKAI_RECOVERY_FAILURE=fault))
        self.send("V", dict(session=session, drawing="d", by=("foreign" if session == "foreign" else "human"), delivery=1,
                            core="canvas", base=None, seq=1, projection=1, state=session,
                            history=history, mine=[x["act"] for x in history], places=[], handles={}))
        assert self.receive("I") == dict(session=session, delivery=1)

    def send(self, tag, obj):
        msg = json.dumps(obj).encode()
        self.child.stdin.write(struct.pack(">cI", tag.encode(), len(msg)) + msg)
        self.child.stdin.flush()

    def receive(self, tag):
        kind, size = struct.unpack(">cI", self.child.stdout.read(5))
        assert kind.decode() == tag
        return json.loads(self.child.stdout.read(size))

    def answer(self, request, **fields):
        self.send("A", dict(session=self.session, drawing="d", id=request["id"],
                            delivery=request["delivery"], **fields))

    def close(self, clean=False):
        if clean:
            self.receive("Q")
        self.child.stdin.close()
        assert self.child.wait(timeout=8) == (0 if clean else 2)
        return self.child.stderr.read().decode()


with tempfile.TemporaryDirectory(dir=".") as directory:
    first = Page(directory, "immediate", "old")
    draw = first.receive("A")
    assert "Lost connection" in first.close()
    queue, = Path(directory).glob("*.json")
    original = queue.read_bytes()
    undo_id = json.loads(original)["items"][1]["id"]

    def replace(items):
        def encode(obj):
            return json.dumps(obj, sort_keys=True, separators=(",", ":")).encode()
        checksum = hashlib.sha256(encode(items)).hexdigest()
        queue.write_bytes(encode(dict(items=items, checksum=checksum)))

    items = json.loads(original)["items"]
    replace(items)
    assert queue.read_bytes() == original
    # An exact duplicate merges once. Reversing the dependency, changing
    # a duplicate, or changing data without updating the checksum fails closed.
    replace([items[0], *items])
    page = Page(directory, "recover", "duplicate")
    assert page.receive("A") == draw
    page.close()
    assert queue.read_bytes() == original
    for invalid in (items[::-1], [dict(items[0], isRedo=True), *items], None):
        if invalid:
            replace(invalid)
        else:
            queue.write_bytes(original.replace(b'"size":3', b'"size":4'))
        before = queue.read_bytes()
        assert "paused" in Page(directory, "recover", "bad").close(clean=True)
        assert queue.read_bytes() == before
    queue.write_bytes(original)
    foreign = Path(directory) / (hashlib.sha256(b"d\0foreign").hexdigest() + ".json")
    foreign.write_bytes(original)
    assert "paused" in Page(directory, "recover", "foreign").close(clean=True)
    assert foreign.read_bytes() == original

    for fault in ("write", "sync", "rename", "dirsync"):
        page = Page(directory, "merge", "new", fault)
        assert page.receive("A") == draw
        assert "paused" in Page(directory, "recover", "second").close(clean=True)
        assert "Recovery write failed" in page.close()
        if fault != "dirsync":
            assert queue.read_bytes() == original
    merged = queue.read_bytes()
    assert len(json.loads(merged)["items"]) == 3

    for fields in (dict(conflict=True, error="collision"), dict(unresolved=5, act=2)):
        page = Page(directory, "recover", "blocked")
        assert page.receive("A") == draw
        page.answer(draw, **fields)
        page.send("H", dict(tick=1))
        assert page.receive("H") == dict(tick=1)
        assert "paused" in page.close()
        assert queue.read_bytes() == merged

    page = Page(directory, "recover", "resolve", history=[dict(id=draw["id"], act=2)])
    assert page.receive("A") == draw
    page.answer(draw, act=2, done=dict(landed="*"))
    undo = page.receive("A")
    assert undo["id"] == undo_id and undo["dependencies"] == [draw["id"]]
    assert undo["session"] == "old" and undo["made"]["value"] == dict(undo=2)
    assert undo["scene"]["parts"] == ["old"]
    # The full view covered draw. Only the new local stroke remains visible.
    assert "overlays=1" in page.close()
    assert len(json.loads(queue.read_bytes())["items"]) == 2
    page = Page(directory, "recover", "again")
    assert page.receive("A") == undo
    page.answer(undo, failed="worker timeout")
    fresh = page.receive("A")
    assert fresh["session"] == "new" and fresh["scene"]["parts"] == ["new"]
    assert fresh["scene"]["value"]["pending"] == [draw["id"]]
    page.answer(fresh, done=dict(refused="test"))
    page.close(clean=True)
    assert json.loads(queue.read_bytes())["items"] == []
    print("PASS recovery integrity, exclusion, write failures, merge and repeated replay")
