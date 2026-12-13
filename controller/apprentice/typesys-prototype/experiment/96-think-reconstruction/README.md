# Experiment 96 · Find and review reconstruction

In Plan, choose **Reconstruction** beside **Save tree**. Search by function or file path within the current directory focus. Eligibility uses the same Go contract checks as candidate generation. Clear the focus to see the entire imported project.

In Think, ask “Reconstruct lineCount in act/pages.go and show me the candidate.” With ls and cat granted, Think can discover the conversion suite, find a node and request a single isolated Act generation.

```python
options = tools.conversion.candidates()
inspect(options.nodes)
# After checking the requested name and path
candidate = tools.conversion.reconstruct(options.nodes[0])
```

The generation call sends Act only the intent, signature and allowed interfaces. The runtime attaches the original implementation to the review after isolating the model input. A generated candidate records evidence under .skyra/conversion. The conversation stores the review handle. Reopening it replays the saved observation without regenerating the function.

Select **View reconstruction** below the reply or open the cited variable. **Review and verify** checks the current project and opens the same review used in Plan. Verification runs native code only on human request. Building, applying and switching a runtime remain separate human actions.
