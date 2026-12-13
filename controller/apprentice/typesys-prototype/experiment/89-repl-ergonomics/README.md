# Experiment 89 — Think REPL ergonomics

Think can search held text without running another executable. This example
reads a file once and sends only the first matching passage to Judge.

```python
r = hold(tools.cat("README.md"))
hits = find(r.stdout, "install", context=2, ignore_case=True)
inspect(hits)
if hits and runtime.remaining_calls:
    v = judge(hits[0].context, goal="Does this explain how to install the app?")
    if v.verdict.text == "unsure":
        inspect(v.reason)
```

- Search matches literal substrings within lines. Each hit has a one-based
  `.line`, zero-based `.index`, the original `.match` line and a `.context`
  handle including up to the requested number of lines on either side.
  Both handles preserve the original source address and directory. Search
  hides the source from the next model update. Inspect the results to see them.
- A page contains up to 100 matches. Continue with
  `find(r.stdout, "install", context=2, ignore_case=True, start=int(hits[-1].index.text)+1)`.
- For an exact span, `r.stdout[33:50]` selects lines 34 through 50 as one
  handle. Calling `.lines()` first produces a list. Filter tree records with
  `inspect([n for n in t.nodes if n.kind.text == "function" and "restore" in n.intent.text.lower()])`.
- Judge reports insufficient evidence, conflicting evidence or an ambiguous
  goal. The runtime distinguishes malformed replies from execution errors.
  A decisive verdict still requires a verified quote.
- The 32-call budget resets each program. Test `runtime.remaining_calls`
  before the next call in a loop. Persist the cursor in a variable.
- Equal implicit string operands reuse their first reference across programs
  and turns. Explicit `create()` values and observations keep distinct IDs.
  Experiment 88 retains its original Think image for replay.
