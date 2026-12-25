"""Use the compiled Studio as a child. No window server or real drawing."""
import json
import os
import struct
import subprocess
import sys
import tempfile

recovery = tempfile.TemporaryDirectory()
os.environ["SKAI_RECOVERY_DIR"] = recovery.name

def check(mode, view_first):
    with subprocess.Popen(
        ["/bin/sh", "-c", 'exec "$1" test 3>&1 4<&0', "test", sys.argv[1]],
        env=dict(os.environ, SKAI_STUDIO_TEST=mode),
        stdin=subprocess.PIPE, stdout=subprocess.PIPE
    ) as child:
        def send(kind, body):
            data = json.dumps(body).encode()
            child.stdin.write(struct.pack(">cI", kind.encode(), len(data)) + data)
            child.stdin.flush()

        def receive(kind):
            tag, length = struct.unpack(">cI", child.stdout.read(5))
            assert tag == kind.encode(), tag
            return json.loads(child.stdout.read(length))

        first = dict(session="test", drawing="d", delivery=1, by="human", core="canvas",
                     base=None, projection=1, seq=0, state="H", mine=[], history=[], places=[], handles={})
        send("V", dict(first, session="other"))
        receive("R")
        send("V", first)
        assert receive("I") == dict(session="test", delivery=1)
        request = receive("A")
        assert request["delivery"] == 1 and request["scene"]["parts"] == ["H"]
        assert request["scene"]["value"] == dict(scene=dict(view={}, brush=dict(size=3,color="#5856D6")), pending=[])
        assert request["made"]["value"]["points"] == [[None if mode == "null" else 0, 1], [2, 3]]
        if mode == "mid":
            two = receive("A")
            assert two["scene"]["value"]["pending"] == [request["id"]]
        send("V", first)
        assert receive("I")["delivery"] == 1
        send("H", {"tick":1})
        assert receive("H") == {"tick":1}
        answer = dict(session="test", drawing="d", delivery=1, id=request["id"], act=2, frame="H")
        if mode == "skip":
            send("A", dict(answer, failed="worker timeout"))
        elif mode == "null":
            send("A", dict(answer, done={"refused":"a point is two numbers"}))
        else:
            second = dict(first, delivery=2, state="J", seq=1, mine=[2],
                          history=[dict(act=2,id=request["id"])], places=[["p","m"]])
            send("V", second)
            receive("R")
            second["handles"] = {"m":request["made"]}
            answer.update(done={"landed":"*"}, state="J")
            if not view_first:
                send("A", answer)
                if mode == "immediate":
                    undo = receive("A")
            send("V", second)
            assert receive("I")["delivery"] == 2
            if view_first:
                send("A", answer)
            if mode == "immediate":
                if view_first:
                    undo = receive("A")
                assert undo["dependencies"] == [request["id"]]
                assert undo["made"] == dict(value={"undo":2},parts=[])
                assert undo["delivery"] == 1 and undo["scene"]["parts"] == ["H"]
                assert undo["scene"]["value"]["pending"] == [request["id"]]
                assert undo["scene"]["value"]["scene"] == request["scene"]["value"]["scene"]
                send("A", dict(answer, id=undo["id"], act=3, done=dict(undone=2)))
                send("V", dict(first,delivery=3,state="K",seq=2,mine=[2,3],
                               history=second["history"]+[dict(act=3,id=undo["id"])]))
                assert receive("I")["delivery"] == 3
            if mode == "mid":
                three = receive("A")
                assert three["scene"]["value"]["pending"] == [request["id"],two["id"]]
                assert three["scene"]["value"]["scene"]["view"] == {"scale":1}
                assert three["scene"]["value"]["scene"]["brush"]["size"] == 3
                assert three["delivery"] == 1 and three["scene"]["parts"] == ["H"]
                assert three["made"] == request["made"]
                send("A", dict(answer,id=two["id"],act=3))
                send("A", dict(answer,id=three["id"],act=4))
                send("V", dict(second,delivery=3,state="L",seq=3,mine=[2,3,4],
                               places=[["p","m"],["q","m"],["r","m"]],
                               history=second["history"]+[dict(act=3,id=two["id"]),dict(act=4,id=three["id"])]))
                assert receive("I")["delivery"] == 3
        receive("Q")
        assert child.wait(timeout=3) == 0

check("draw", True)
check("draw", False)
check("null", False)

for mode in ("mid", "immediate"):
    check(mode, True)
    check(mode, False)
check("skip", False)

# Optional second argument runs the same page through the live worker and core.
if len(sys.argv) == 3:
    with tempfile.TemporaryDirectory() as root:
        for mode in ("mid", "immediate", "edits", "null", "draw", "reopen"):
            log = os.path.join(root, ("draw" if mode == "reopen" else mode) + ".log")
            run = subprocess.run(
                [sys.argv[2], "studio", "-log", log, "-studio", sys.argv[1]],
                env=dict(os.environ, SKAI_STUDIO_TEST=mode),
                check=True, timeout=20, stderr=subprocess.PIPE, text=True)
            if mode == "null":
                assert "a point is two numbers" in run.stderr and "Saved" not in run.stderr
            result = json.loads(subprocess.check_output([sys.argv[2], "verify", log]))
            assert not any(result[key] for key in ("broken", "differ", "open")), result
            print(mode, result)
