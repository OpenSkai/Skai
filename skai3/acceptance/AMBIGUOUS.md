# Sentences with more than one reading, and what is accepted

| Sentence in SPEC.md | For example | Accepted |
|---|---|---|
| "a number that a binary64 cannot give back (`0.1` it can, `9007199254740993` it cannot)" | `0.1000000000000000055511151231257827`, `1e-400`, `18446744073709551616` | taken, or an error |
| "values nested more than 1,000 deep" | exactly 1,000 or 1,001 brackets | taken, or an error |
| "output is JSON if stdout is JSON that a handle can hold, else text" | stdout that is not UTF-8 | text, or `unrun` |
| "A command cannot be called `read`, `seen` or `change`" | a grant with that name | the start is an error, or the grant has no effect |
| "A core that throws, runs too long, or returns anything else" | a file that does not parse, uses `load`, or has no `run` | the start is an error, the act is an error, or its output is `failed` |
| "`returned` is JSON if it can be" and "stopped" for a core that is both slow and large | the heavy cores of situation 28 that use up their steps | `failed` by its steps, or `stopped` |
| the parts of the configuration, its commands and its edits | their order | any order |
| "`{"lost": why, "by": the actor}`" | `by` | the name, or `{"actor": name}` |
| "what is there now…, in the order named" | an undo, which names an act and no places | any order |
| "`*` … No other new place may have `#` in it" | a new place `x#*` | `put` lands, or fails |
| "when a report arrives and the state had moved on meanwhile, in an entry of its own", and "at the end of the entry that ends an action" | an act that starts a command and names the outstanding view, when the state had moved on | the view at once, alone; or at the end of the entry that ends a later action |
| "`handles` has everything under what `places` names, but stops at a state. In a patch the page may have some of it already" | a handle that the page has; a place that holds a state | left out or listed; that state listed or not |
| "Any other damage … is an error" | a core output altered, checksums made right | opens, or an error |
| "`-lose-unsynced` first cuts the file to what was synced" | a kill while opening, before the first sync of this run | the last entry found is there or not, and no earlier one is gone; no `FILE.cut` if the torn line went with the cut |
| "`{"checked","differ","broken","stopped","inconclusive","open"}`" | `checked`, `differ`, `broken`, `stopped`, `inconclusive` | numbers, or lists of that length |
| "While they do, one more request of this actor is answered with the error `busy`" | a look, an `open`, or a retry, while 64 acts of this actor wait for commands | `busy`, or answered as at any other time |
| "`{"signal": name}`" | the name of a signal | any text |
| "anything it cannot do: `{"id","error": why}`", and "A line that is not JSON … is answered with `id` `null` too" | JSON that is not an object, or has no usable `id`; a line with bytes that are not UTF-8 | any `id` |
| "`{"id","syncs","bytes","entries","crossings","open"}`" | after a restart | counted over the file, or over this run |
