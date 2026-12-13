context = "derive"
# A supplied program gets an independent frame on every invocation.
system = "Write one Starlark program.\nreceived = " + received_json + "\n" + library

def main(program):
    fresh()
    evaluate(program)
