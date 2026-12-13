# Experiment 97 · Think verification

In Think, click **Native Go off** beside the composer to enable native checks for a trusted workspace. This allows Think to run package tests with your account's permissions and build replacement workers. The temporary module copy keeps candidate edits separate from working source. It is not a security sandbox. Test output is visible to the model. The setting resets on reopening a conversation.

Think can use an existing Act reconstruction handle, including one saved in experiment 96. For example, given the variable `candidate`,

```python
check = tools.conversion.verify(candidate)
if check.exit.text == "0":
    inspect(check.checks)
    if check.status.text == "matched":
        built = tools.conversion.build(check)
```

Verification runs compilation, package tests and the sample comparison. The handle keeps the candidate, original, check details and outcome. The model can inspect the counterexample, request another isolated reconstruction or propose an intent revision. It cannot substitute arbitrary source text for a reconstruction handle. A matched result is required to build and the build rechecks the module fingerprint.

Open the result in chat to inspect checks and review next steps. A build adds a binary under build/runtimes. Only the human can apply source or switch the active worker. Replaying the journal restores the recorded observations without rerunning native commands.
