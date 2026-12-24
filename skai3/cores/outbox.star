"""The outbox. It gives a value to a command, and keeps what came back."""

def run(input):
    memory, f, x, z = input["parts"]
    if memory["value"] == None:
        v = z["value"]
        if type(v) != "dict" or sorted(v) != ["send", "to"] or type(v["to"]) != "string":
            return refused("this says neither what to send nor to whom")
        return new({"ask": v["to"]}, [new({"sent": v["send"]}, []), new(v["send"], [])])
    if f["value"] == {"supervisor": "authority"}:
        return refused(z["value"]["denied"])
    kept = new({"sent": memory["value"]["sent"], "answer": z["value"]}, [])
    return new({"done": {"sent": "*"}, "put": {"*": 0}}, [kept])

def new(value, parts):
    return {"value": value, "parts": parts}

def refused(why):
    return new({"done": {"refused": why}}, [])
