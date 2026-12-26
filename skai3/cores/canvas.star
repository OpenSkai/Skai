"""The canvas. A place holds a gesture, or what gestures were combined into."""

HEX = "0123456789abcdefABCDEF"
NUMBER = ["int", "float"]

def run(input):
    memory, f, x, z = input["parts"]
    if memory["value"] == None:
        return begin(f["value"]["actor"], z)
    stage = memory["value"]["stage"]
    if stage == "scene":
        return recall(memory, z)
    if stage == "change":
        return found(memory, z)
    return compare(memory, z)

# The first step: does what was made make sense?

def begin(actor, made):
    v, parts = made["value"], made["parts"]
    if type(v) != "dict":
        return refused("this is not a gesture")
    if sorted(v) == ["color", "points", "size"] and not parts:
        why = wrong_mark(v)
        if why:
            return refused(why)
        return done({"landed": "*"}, {"*": 0}, [made["handle"]])
    if sorted(v) == ["undo"] and not parts:
        if type(v["undo"]) != "int":
            return refused("an undo names an act")
        return ask("change", v["undo"], {"stage": "change", "by": actor, "undo": v["undo"]}, [made["handle"]])
    if sorted(v) == ["erase"]:
        places, doing = v["erase"], {}
    elif sorted(v) == ["as", "combine"]:
        places, doing = v["combine"], {"as": v["as"]}
    else:
        return refused("this is not a gesture")
    why = wrong_places(places, parts)
    if why:
        return refused(why)
    doing.update(stage = "scene", by = actor, places = places)
    return ask("seen", places, doing, [made["handle"]] + parts)

def wrong_mark(v):
    points, color, size = v["points"], v["color"], v["size"]
    if type(points) != "list" or len(points) < 2:
        return "a mark has at least two points"
    for p in points:
        if type(p) != "list" or len(p) != 2 or type(p[0]) not in NUMBER or type(p[1]) not in NUMBER:
            return "a point is two numbers"
    if type(color) != "string" or len(color) != 7 or color[0] != "#" or not all([c in HEX for c in color[1:].elems()]):
        return "a color is # and six hex digits"
    if type(size) not in NUMBER or size <= 0:
        return "a size is above 0"
    return None

def wrong_places(places, parts):
    if type(places) != "list" or not places:
        return "it names no places"
    if not all([type(p) == "string" for p in places]):
        return "a place is named by a text"
    if len({p: None for p in places}) != len(places):
        return "it names a place twice"
    if any([p.startswith("lost/") for p in places]):
        return "what was lost can only be undone"
    if len(parts) != len(places):
        return "it does not say what it saw in each place"
    return None

# Was what is named there in the scene? Then: is it there now?

def recall(memory, answer):
    doing, named = memory["value"], memory["parts"][1:]
    for place, handle in zip(doing["places"], named):
        if held(answer, place)[0] != handle:
            return refused("%s did not hold that when this was made" % place)
    doing = dict(doing, stage = "now")
    return ask("read", doing["places"], doing, memory["parts"])

# An undo is told what the act changed, and has to know what is there now.

def found(memory, state):
    doing, made = memory["value"], memory["parts"][0]
    if state["value"] == None:
        return refused("act %d changed nothing here" % doing["undo"])
    if state["value"]["by"] != doing["by"]:
        return refused("act %d is somebody else's" % doing["undo"])
    put = state["value"]["put"]
    return ask("read", list(put), {"stage": "now", "by": doing["by"], "undo": doing["undo"], "put": put}, [made] + state["parts"])

# The last step: does every place still hold what was named?

def compare(memory, answer):
    doing, made, named = memory["value"], memory["parts"][0], memory["parts"][1:]
    undo = "undo" in doing
    places = list(doing["put"]) if undo else doing["places"]
    there, lost = [], None
    for i, place in enumerate(places):
        now, act = held(answer, place)
        if now != None and now not in there + [made]:
            there.append(now)
        if undo:
            _, (left, by) = doing["put"][place]
            same = now == (None if left == None else named[left]) and act == by
        else:
            same = now == named[i]
        if not same and not lost:
            lost = "%s is empty now" % place if now == None else "%s holds something else now" % place
    if lost:
        return done({"lost": lost}, {"lost/*": 0}, [new({"lost": lost, "by": doing["by"]}, [made] + there)])
    if undo:
        return restore(doing, named)
    empty = {place: None for place in places}
    if "as" not in doing:
        return done({"erased": places}, empty, [])
    empty["*"] = 0
    return done({"landed": "*"}, empty, [new({"as": doing["as"], "of": places}, named)])

def restore(doing, named):
    put, parts = {}, []
    for place, (was, _) in doing["put"].items():
        index, act = was
        if index != None:
            parts.append(named[index])
            index = len(parts) - 1
        put[place] = [index, act]
    return done({"undone": doing["undo"]}, put, parts)

# What a place holds, by an answer to "seen" or "read": a handle or None, and whose act left it so.

def held(answer, place):
    index, act = answer["value"][place]
    return (None if index == None else answer["parts"][index], act)

# What a core can return.

def new(value, parts):
    return {"value": value, "parts": parts}

def ask(name, what, memory, parts):
    return new({"ask": name}, [new(memory, parts), new({name: what}, [])])

def done(what, put, parts):
    return new({"done": what, "put": put}, parts)

def refused(why):
    return new({"done": {"refused": why}}, [])
