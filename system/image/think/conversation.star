def main(message):
    for i in range(10000):
        if not message:
            return ""
        exec("reply", value=turn(message))
        message = receive("user")
    fail("conversation limit")
