# Ambiguities, contradictions and gaps in SPEC.md

Found while writing black-box checks from the spec alone. "Checked" means `ambiguous.test.js`, or a note in another file, accepts each reading and prints the one it saw.

## Contradictions and gaps that affect correctness

| Topic | Problem | Checked |
|---|---|---|
| Damage near the end of the journal | Damage before the last completed flush must be refused, but damage after it must be dropped. If the record proving that flush completed is itself damaged or cut off, the two cases look the same from the journal alone. Checks for refusal therefore only damage bytes covered by an earlier flush. | yes |
| Journal cut at an earlier flush | It looks like a valid shorter journal, though saved work is gone. The project file may be the only evidence. The spec does not say whether to refuse, report a conflict or keep the newer file. | yes |
| Result when only the change was recorded | The retry gives "a result with the original revision". A counter's `total` and a pencils `committed` status come from the core, so the supervisor cannot rebuild them. Checks require only a non-failure status and the revision. | yes |
| Core state after a throw | A core that persists, then throws, has a recorded change its returned state never included. The spec does not say to restore it again. If it is not restored, every later persist has a stale base until a restart. | yes |
| Retrying a finished `mount` | "Return the original result" conflicts with "the host mounts again after each start". A replayed `mounted` reply could leave nothing mounted. The other checks use a new id for each mount. | yes |
| Retrying a finished `flush` or `save` | Returning the original result says `flushed` with `saved:true`, though changes made since then are not flushed. | yes |
| A model answer recorded without its reply | The table has no row for it. Checks require the answer once it was delivered, and accept `ok` or `interrupted` before that. | in `crash.test.js` |

## Smaller readings

| Topic | Problem | Checked |
|---|---|---|
| `saved` on replies with no changes | `search`, `mount` and `unmount` do not say what they depend on, or whether their own log records count. | yes |
| `saved` after a later flush | A retry, or a read of flushed state, could be true (now durable) or false (as first reported, or because its own request is not flushed). Only a false claim of `saved:true` is treated as a failure there. | yes |
| Handle of a retried reply | "Every reply has its own handle" could mean a new one, or the original one again. | yes |
| Retry before mounting | A finished request whose instance is not mounted could get its result or a denial. Once mounted, checks require the result. | yes |
| Denied requests | It is unclear whether a denial is a finished result for that id, or whether the id can run once the cause is fixed. | yes |
| "Same content" | Reordered JSON keys may or may not be the same content. | yes |
| Overlapping retry lines | Two lines with one id could get two replies or one. | in `retries.test.js`, `think.test.js` |
| Mounting twice, unmounting nothing | The answers are not given. | yes |
| Reply, then a second reply later | The first may already have gone out before the core breaks the rule. | yes |
| Refusal status | Invalid strokes, bad `by` values, bad Human text and unknown views could be `denied` or `failed`. Checks accept both. | in place |
| `needs` beyond storage | `needs` names programs, but calls reach instances. How a core with `needs:["think"]` addresses one, and who mounts it, is not defined. | yes |
| Denied call from a core | The core could receive a denied result, or the whole request could be denied. Checks accept both. | in place |
| Unknown storage operations | The answer is not given. | yes |
| Human and Think as targets | Checks mount them like any program, because "`dispatch` reaches a mounted instance". Whether `search` must list them is inferred from "the same table". | in `wire.test.js` |
| `references` and `dependencies` | The element format is not given, nor whether dependencies may hold more than the view's handles. Checks accept a string or `{handle}`, an `@n` suffix, and extra dependencies. | in `think.test.js` |
| No `view` | The `revision` is not defined. Checks require `ok` and no references. | in `think.test.js` |
| "Open" for project files | It could mean process start or mount. Checks look after mount. An instance nobody mounts may or may not be refreshed. | yes |
| Reformatted project file | The same JSON with different spacing may or may not count as something Skai did not write. | yes |
| Directories added while running | A new program may need a restart. | yes |
| Instance names | Allowed characters are not given, but the name becomes a file name. Checks only require that nothing is written outside the project. | yes |
| Two supervisors, one journal | "Single-writer" does not say whether a second process must be refused. | yes |

## Not covered by the spec or the checks

- A project file with no journal. Importing is out of scope, but the mount result is not defined.
- A journal placed inside the project.
- A core stuck in a loop when the supervisor dies. Programs must exit, but limits on such a core are out of scope.
- Broken `program.json` files, and a directory name that differs from the program's name.
- An `id` that is a string but not a UUID.
- Whether a program that changes version keeps its instance.
