# Keeps things that already have a name: what was made, its parts, the scene, the actor, or a name from nowhere.
def run(input):
    memory, f, x, z = input["parts"]
    want = z["value"]["keep"]
    if want == "made":
        parts = [z["handle"]]
    if want == "under":
        parts = z["parts"]
    if want == "frame":
        parts = [x["handle"]]
    if want == "actor":
        parts = [f["handle"]]
    if want == "deep":
        parts = [{"value": "outer", "parts": [{"value": "inner", "parts": [z["handle"]]}, f["handle"]]}]
    if want == "nowhere":
        parts = [z["value"]["name"]]
    return {"value": {"done": want, "put": {"*": 0}}, "parts": parts}
