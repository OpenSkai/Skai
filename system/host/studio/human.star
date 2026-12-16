def main(program):
    fresh()
    for i in range(10000):
        if not program:
            return ""
        exec("reply", value=evaluate(program))
        program = receive("user")
    fail("program limit")
