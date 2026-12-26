# Takes more than it may, as asked. Few Starlark steps each, so that it is the worker's limits that are met.
def run(input):
    memory, f, x, z = input["parts"]
    k = memory["value"] if memory["value"] != None else z["value"]["heavy"]
    if k == "double":
        l = [1.5, 2.5]
        for i in range(22):
            l = l + l
        return {"value": {"done": l}, "parts": []}
    if k == "steps":
        n = 0
        for i in range(100000000):
            n += i
        return {"value": {"done": n}, "parts": []}
    if k == "spin":
        for i in range(100000):
            sorted(range(300000))
        return {"value": {"done": "spun"}, "parts": []}
    if k == "hold":
        l = []
        for i in range(40):
            l.append(list(range(i, i + 1000000)))
        for i in range(100000):
            sorted(range(300000))
        return {"value": {"done": len(l)}, "parts": []}
    if k == "size":
        return {"value": {"done": "y" * 5000000}, "parts": []}
    if k == "many":
        for i in range(6):
            sorted(range(300000))
        return {"value": {"ask": "read"}, "parts": [{"value": "many", "parts": []}, {"value": {"read": ["p"]}, "parts": []}]}
    if k == "some":
        for i in range(2):
            sorted(range(300000))
        return {"value": {"done": "some", "put": {"*": 0}}, "parts": [{"value": "some", "parts": []}]}
    fail("no such heavy")
