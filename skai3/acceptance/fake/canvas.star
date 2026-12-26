def out(done, put=None, parts=[]):
    v = {"done": done}
    if put:
        v["put"] = put
    return {"value": v, "parts": parts}

NUMBER = ("int", "float")

def isnum(n):
    return type(n) == "int" or type(n) == "float"

def mark(v):
    p, c, s = v["points"], v["color"], v["size"]
    if type(p) != "list" or len(p) < 2 or type(c) != "string" or not isnum(s) or s <= 0:
        return False
    for q in p:
        if type(q) != "list" or len(q) != 2:
            return False
        a, b = q
        if type(a) not in NUMBER or type(b) not in NUMBER:
            return False
    if len(c) != 7 or c[0] != "#":
        return False
    for ch in c[1:].elems():
        if ch not in "0123456789abcdefABCDEF":
            return False
    return True

def ask(what, req, mem, parts):
    return {"value": {"ask": what}, "parts": [{"value": mem, "parts": parts}, {"value": req, "parts": []}]}

def lost(why, mem, made, now, names):
    parts = [made]
    for n in names:
        i = now["value"][n][0]
        if i != None and now["parts"][i] not in parts[1:]:
            parts.append(now["parts"][i])
    return out({"lost": why}, {"lost/*": 0}, [{"value": {"lost": why, "by": mem["by"]}, "parts": parts}])

def first(f, x, z):
    v = z["value"]
    no = out({"refused": "it makes no sense"})
    if type(v) != "dict":
        return no
    ks = sorted(v.keys())
    if ks == ["color", "points", "size"]:
        return out({"landed": "*"}, {"*": 0}, [z["handle"]]) if mark(v) else no
    mem = {"by": f["value"]["actor"], "made": v}
    if ks == ["undo"]:
        if type(v["undo"]) != "int":
            return no
        return ask("change", {"change": v["undo"]}, mem, [z["handle"]])
    if ks == ["erase"] or ks == ["as", "combine"]:
        l = v["erase"] if "erase" in v else v["combine"]
        if type(l) != "list" or not l or len(l) != len(z["parts"]):
            return no
        seen = {}
        for p in l:
            if type(p) != "string" or p == "" or p in seen or p.startswith("lost/"):
                return no
            seen[p] = 1
        mem["names"] = l
        return ask("seen", {"seen": l}, mem, [z["handle"]] + z["parts"])
    return no

def run(input):
    memory, f, x, z = input["parts"]
    mem = memory["value"]
    if mem == None:
        return first(f, x, z)
    made, named = memory["parts"][0], memory["parts"][1:]
    v = mem["made"]
    if f["value"]["supervisor"] == "change":
        s = z["value"]
        if s == None or s["by"] != mem["by"]:
            return out({"refused": "not yours, or it changed nothing"})
        mem2 = {"by": mem["by"], "made": v, "put": s["put"]}
        return ask("read", {"read": sorted(s["put"].keys())}, mem2, [made] + z["parts"])
    if f["value"]["supervisor"] == "seen":
        for k in range(len(mem["names"])):
            i = z["value"][mem["names"][k]][0]
            if i == None or z["parts"][i] != named[k]: # SEEN
                return out({"refused": "it was not there in the scene"})
        return ask("read", {"read": mem["names"]}, mem, memory["parts"])
    if "put" in mem:
        put, state = mem["put"], named
        parts, back = [], {}
        for p in sorted(put.keys()):
            was, now = put[p]
            i, act = z["value"][p]
            here = None if i == None else z["parts"][i]
            left = None if now[0] == None else state[now[0]]
            if here != left or act != now[1]:
                return lost("changed since", mem, made, z, sorted(put.keys()))
            if was[0] == None:
                back[p] = [None, was[1]]
            else:
                back[p] = [len(parts), was[1]]
                parts.append(state[was[0]])
        return out({"undone": v["undo"]}, back, parts)
    names, held = mem["names"], []
    for k in range(len(names)):
        i = z["value"][names[k]][0]
        if i == None or z["parts"][i] != named[k]: # RACE
            return lost("it changed", mem, made, z, names)
        held.append(z["parts"][i])
    put = {p: None for p in names}
    if "erase" in v:
        return out({"erased": names}, put)
    put["*"] = 0
    return out({"landed": "*"}, put, [{"value": {"as": v["as"], "of": names}, "parts": held}])
