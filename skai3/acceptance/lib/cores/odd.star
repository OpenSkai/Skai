# Misbehaves as asked, in ways JSON cannot say.
def run(input):
    k = input["parts"][3]["value"]["odd"]
    if k == "throw":
        fail("on purpose")
    if k == "divide":
        return 1 // 0
    if k == "loop":
        for i in range(1000000):
            for j in range(1000000):
                pass
    if k == "long enough":
        n = 0
        for i in range(20000):
            n += i
        return {"value": {"done": n}, "parts": []}
    if k == "nothing":
        return None
    if k == "function":
        return run
    if k == "cycle":
        a = []
        a.append(a)
        return a
    if k == "print":
        print('{"id":"x","error":"printed"}')
        return {"value": {"done": "printed"}, "parts": []}
    if k == "types":
        v = input["parts"][3]["value"]["v"]
        return {"value": {"done": [type(e) for e in v]}, "parts": []}
    if k == "deep":
        d = 1
        for i in range(1100):
            d = [d]
        return {"value": {"done": d}, "parts": []}
    bad = {
        "infinite": float("inf"),
        "nan": float("nan"),
        "big": (1 << 53) + 1,
        "half": "é"[0:1],
    }
    good = {
        "exact": 1 << 70,
        "whole": 3.0,
        "minus zero": -0.0,
        "tuple": [1, 2],
    }
    return {"value": {"done": bad[k] if k in bad else good[k], "put": {"*": 0}}, "parts": [{"value": k, "parts": []}]}
