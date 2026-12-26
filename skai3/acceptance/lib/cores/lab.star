# Does what the act says: {"script": [{"ask", "req"}…, {"done", "put", "parts"} or {"return": anything}]}.
# "seen" in its done is the value of every answer it was given. "quiet" keeps none.
def run(input):
    memory, f, x, z = input["parts"]
    if memory["value"] == None:
        m = {"script": z["value"]["script"], "quiet": z["value"].get("quiet", False), "i": 0, "seen": []}
    else:
        old = memory["value"]
        m = {"script": old["script"], "quiet": old["quiet"], "i": old["i"] + 1, "seen": old["seen"] + ([] if old["quiet"] else [z["value"]])}
    s = m["script"][m["i"]]
    if "return" in s:
        return s["return"]
    if "ask" in s:
        return {"value": {"ask": s["ask"]}, "parts": [{"value": m, "parts": []}, {"value": s["req"], "parts": []}]}
    v = {"done": {"seen": m["seen"]}}
    if "put" in s:
        v["put"] = s["put"]
    return {"value": v, "parts": [{"value": p, "parts": []} for p in s.get("parts", [])]}
