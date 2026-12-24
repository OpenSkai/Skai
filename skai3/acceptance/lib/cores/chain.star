# One place, "last". Every act puts what it made there, on top of what was there.
def run(input):
    memory, f, x, z = input["parts"]
    if memory["value"] == None:
        return {"value": {"ask": "read"}, "parts": [{"value": {"say": z["value"]["say"]}, "parts": []}, {"value": {"read": ["last"]}, "parts": []}]}
    i = z["value"]["last"][0]
    before = [] if i == None else [z["parts"][i]]
    return {"value": {"done": len(before), "put": {"last": 0}}, "parts": [{"value": memory["value"], "parts": before}]}
