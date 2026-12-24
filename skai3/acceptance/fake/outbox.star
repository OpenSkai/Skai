def run(input):
    memory, f, x, z = input["parts"]
    if memory["value"] == None:
        v = z["value"]
        if type(v) != "dict" or sorted(v.keys()) != ["send", "to"] or type(v["to"]) != "string":
            return {"value": {"done": {"refused": "no sense"}}, "parts": []}
        return {"value": {"ask": v["to"]}, "parts": [{"value": {"sent": v["send"]}, "parts": []}, {"value": v["send"], "parts": []}]}
    if type(z["value"]) == "dict" and "denied" in z["value"]:
        return {"value": {"done": {"refused": z["value"]["denied"]}}, "parts": []}
    return {"value": {"done": {"sent": "*"}, "put": {"*": 0}}, "parts": [{"value": {"sent": memory["value"]["sent"], "answer": z["value"]}, "parts": []}]}
