# Sentences with more than one reading

What each check accepts. "Noted" means the run prints which reading was met and does not fail.

| Sentence in SPEC.md | Smallest example | Accepted |
|---|---|---|
| "a number that is not exactly a binary64 [has] no canonical form" | `0.1` is not exactly a binary64, yet strokes need it | `0.1`, `1e23`, `4.35` must be taken. `1e400` and whole numbers no binary64 equals (`9007199254740993`) must be errors. `0.10000000000000000555…`, `1e-400`: either, noted |
| the same | `18446744073709552000` is how canonical JSON writes 2^64, and is not exactly 2^64 | either, noted. `18446744073709551616` must be taken |
| a command's `output` is "JSON if stdout is JSON, else text" | stdout `1e400`, `9007199254740993`, `"\\ud800"`, bytes that are not UTF-8 | text or `unrun`, noted. Never another number |
| "`parts` never repeats one", against combine's `"parts":[what was there]` | two equal strokes combined | `[A, A]` or `[A]` |
| `"by": the actor` in what `lost/*` gets | | the name, or `{"actor": name}`. Everywhere else (`to`, `by`, `actor`) only the name |
| "what is there now…, in the order named" | an undo names an act, not places | for an undo, any order. For erase and combine, the order named |
| "a place that was read no longer holds what the last read of it said" | read says `[A, 3]`, now it is `[A, 9]` | `put` fails or lands, noted. `[A, 3]` again must land, another handle must fail |
| "`*` stands for `#` and `n` … No other new place may have `#`" | a new place `x#*` | either in the reader; not tried |
| "two names come out the same" | `a*` and `a#17` in act 17 | fails, but also because `a#17` is badly named. No case was found that only this clause forbids |
| "`-lose-unsynced` first cuts the file to what was synced" | a kill while opening, before the first sync of this run | the last entry that was found may go, no earlier one |
| "a torn line is moved to `FILE.cut`", with the above | a kill before it is moved, losing what was not synced | no `FILE.cut` if the torn line went with the cut |
| "A command cannot be called `read` or `change`" | a grant with that name | does not start, or the grant has no effect. Noted |
| "A core that throws …" | a file that does not parse, uses `load`, or has no `run` | does not start, an error, or `failed`. Nothing put |
| "Any other damage … is an error" at opening | a core output altered, checksums right | opens or not, noted. The file is unchanged either way |
| `checked`, `differ`, `broken` | | numbers, or lists of that length. `checked` lies between the crossings that can be run again and all crossings |
| `stats`: `bytes`, `entries`, `crossings` | after a restart: of the file, or of this run? | only differences, and totals on a log begun in the same run |
| "Any … `error`" | a line that is not JSON, or has no usable `id` | one answer with `error`, whatever its `id` |
| "`handles` … stops at a state" | a place holds a state | that state may be listed or not. Nothing under it |

# Read strictly

- A retry while the command runs is answered at once with `unresolved`; the first request is answered once, when it ends. Both have the same `id`, so only the order of arrival tells them apart.
- `frame` in an answer is as of the act. Being shown the earlier state afterwards does not change a retry's answer.
- "First ever filled": a place an act left empty has not been filled.
- `changed nothing` includes an act that is a look, does not exist, is another core's, or was refused.

## Changed by the orchestrator after the first run on the real build

- `failing-cores`: "left out if nothing was returned". The check took a core returning `None` as
  nothing, the build as `"returned": null`. The spec was unclear. It now says "if the core did not get to return", and the check follows.
