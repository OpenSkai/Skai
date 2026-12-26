# Asks what it is asked to, and is done with the f, x and z it is then told of.
def run(input):
    memory, f, x, z = input["parts"]
    if memory["value"] == None:
        a = z["value"]["ask"]
        return {"value": {"ask": a}, "parts": [{"value": "asked", "parts": []}, {"value": {"want": a}, "parts": []}]}
    return {"value": {"done": [f["value"], x["value"], z["value"]]}, "parts": []}
