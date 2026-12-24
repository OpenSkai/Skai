# What is kept, changed, dropped and left open

Written before the spec, from the code and notes of V4 to V9, the prototype, Studio, and
`SKAI-STATE.md` read again beside it. "Evidence" is where to look, not proof.

## Kept, because it held under testing

| What | Evidence |
|---|---|
| A handle is a value and its parts, named by the hash of both | V8 `SPEC.md`; V6 `LEARNED.md` "Handles do not need an owner" |
| People and AIs are functions whose uses are recorded, never replayed | `SKAI-STATE.md` "Neither a human nor an LLM is a core"; `writeup/RELATIONS.md` |
| A crossing `R(function, input, output)` is what the log stores | `writeup/time/prototype/loop.js`, 11,044 cuts, 0 wrong. In memory only, tested by its author |
| A core asks and is run again with the answer | `loop.js` `{run:[x,y]}`; `SKAI-STATE.md` "The core and runtime loop" |
| One line per action, one sync per saved stroke | V4 `LEARNED.md`; V8 journal |
| Checksummed lines, refusing damage before a known sync, crash-step injection | V4 to V8 `journal.go`, reused here |
| State is built one way, live and on recovery | V6 `LEARNED.md` |
| Losing is an ordinary outcome and not an error | V8 `LEARNED.md` "There is no error system" |
| Each actor undoes only its own work, restoring exactly what was there | V8 |
| No process per piece | V5: 12 processes, 644 MB |
| Save before an external effect | `SKAI-STATE.md`; V5 |

## Changed

| Was | Now | Why |
|---|---|---|
| Runs, frames, work and acts are special handles; actors are kept from forging them (V8 `reserved`) | A crossing is a log record, not a handle | Nothing an actor sends can look like one, so there is nothing to reserve |
| A frame says whose it is (V8) | A frame is the state handle. Whose it was is the function of the crossing | It was in two places. Two actors shown the same thing now get the same handle |
| Cores are JavaScript files in a trusted process (V4 `SEAMS`: "Purity is trusted, not enforced"; V6 seam 4) | Cores are Starlark source kept in their own handle, run in the supervisor with a step limit | Starlark has no clock, files, network or chance. The language `system/` already uses. No process boundary and no Node at run time |
| A core may read any handle while running (V8 `{read}`), or walk its state (`SKAI-STATE.md`) | It gets its input opened one level, and asks for the rest | This task's rule: a core never looks anything up while it runs |
| A state is the versions added up, by the application's `add` (V8) | State is places, each with a handle. A new state handle holds the one before and what changed | No application code is needed to know the state |
| `last`, `from`, `gone`, `in frame` decide a race (V8) | A place must still hold the handle the actor named | One comparison, but an undo needs a second one: who left it so. The attack on the spec showed that without it an undo can reverse what somebody else did since |
| Replies are kept in a table by request id (V4 to V8) | The id is on the actor's crossing, and the reply is worked out from the log | Derived |
| Log arrival, sync, then intent, sync, then outcome, sync (`SKAI-STATE.md`, `SKAI-IMPLEMENTATION.md`) | The arrival and everything that followed from it are one line and one sync, unless something external is called | Nothing leaves Skai before the sync, so an earlier one protects nothing. V4 measured ten syncs against one |
| Path starts at `[0,0]`, brush belongs to the projection (`SKAI-CANVAS.md`) | A mark is what Studio draws: points on the paper, color, size | Subtracting an origin and adding it back changes the numbers. The brush has to be saved somewhere, and that document leaves where open |
| Every canceled gesture stays on the paper (`pencil.js`, today) | With the switch on, a canceled preview is dropped | `SKAI-IMPLEMENTATION.md` "Discard a canceled preview". **This conflicts with "preserve canceled gestures".** Off, nothing changes |

## Dropped

- **Mass, distance, link-counted time.** V7's rule failed.
- **Things hanging on other things, and `move`.** Cause of six of V8's seven worst seams, and
  Studio cannot do either to a stroke.
- **`search`, `mount`, `unmount`, needs, bindings, children.** One canvas needs none.
- **Producer, dependencies, Register, Process, Dispatch, Revision as private cores.** What
  they recorded is in the crossing. `current` is the last state.
- **Cores calling cores, `mark`, `char` and `word` cores.** The canvas can combine things
  without knowing what they are.
- **Saved views and output caches.** V9's cache could change an answer.
- **`flush`, `saved`, flush records.** V6 and V5 both named these for removal.

## Left open, on purpose

- What time is, and whether a place that changed back is the same time. The rule here has a
  consequence, which is tested and recorded, and it is not an answer.
- What happens to things attached to something that is combined or removed.
- Observer-relative clocks, mass, prediction, retrieval, context, speculation, hardware.
