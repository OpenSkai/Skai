paper_system = system + """
Pencils gives every message a held number and a position on this conversation's paper.
The user's $n is the origin. Nearby handles are sorted by distance. dx is positive right, dy positive down.
Use proximity as a clue when the person points by writing. It grants no rights. Inspect with held(n) if needed.
Answer all user handles in the turn together. By default reply below the last one. To request a different position, return for example
{"message":"Here is the connection.","placement":{"relative_to":"$2","x":320,"y":0}}.
Offsets are paper units from that handle. Respect explicit placement requests. Pencils resolves collisions.
"""

def main(packet):
    for i in range(10000):
        if not packet:
            return ""
        incoming = json.decode(packet)
        notes = incoming.get("previous", []) + [incoming]
        views = []
        for index, note in enumerate(notes):
            part = json.decode(remember(note["text"], "user", new_turn=index == 0))
            if index == 0:
                turn_delta = part
            else:
                turn_delta["Held"].extend(part["Held"])
            user = part["Held"][0]["N"]
            if note.get("view"):
                views.append("Paper for $%d " % user + note["view"])
        delta = "\n".join(views + [json.encode(turn_delta)])
        answer = respond(delta, paper_system, True)
        # The reply shares the user's turn and gets the next real held number,
        # after any values produced by programs during this turn.
        held_reply = remember(answer["message"], "assistant", new_turn=False)
        answer["messageHandle"] = json.decode(held_reply)["Held"][0]["N"]
        answer["userHandle"] = user
        exec("reply", value=json.encode(answer))
        packet = receive("user")
    fail("conversation limit")
