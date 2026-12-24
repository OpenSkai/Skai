# Problems found in SPEC.md while writing the V6 checks

Written from the spec alone. The most important come first. "Note" means a check
accepts each reading and prints the one it saw.

## The design seems wrong or contradicts itself

1. **The canvas cannot know where a mark was drawn.** A path given elsewhere is
   shifted to `[0,0]` and "the canvas puts the mark where it was drawn", but the
   mark's value is only `{path}`, and the canvas "does not know which cores exist".
   The origin is lost between them, so the canvas must read `args.path` itself or
   use something undocumented. "A `place` left out means the center" also says the
   opposite. Simplest fix: the host sends the place, and a mark refuses a path that
   does not start at `[0,0]`. *Checks: without a place, it must sit where it was
   drawn. With one, note.*
2. **A handle does not say which application made it.** `producer` is
   `core@version`, so `char@1` from two applications is the same type, and equal
   content gives the same handle. An application's core named `input` can make
   something no one can tell from a pen gesture. "How a handle was made is its type"
   does not hold until the application, or its code, is part of the producer.
3. **A revision does not say whether it has one before it.** The first dependency is
   the previous revision, except in a first revision, where it is the first part. If
   that part is itself a revision by the same core, the two cannot be told apart:
   a canvas placed on a canvas, or an old revision used as a part after undoing to
   `null`. A restart that follows dependencies then builds a different state. It also
   shifts the index of every other dependency, so `add` must count from the end.
   Fix: `null` as the first dependency of a first revision. *(note, but state must be
   the same live and after a restart)*
4. **How does a mark know it was drawn by hand?** It is made from the input when
   drawn and from nothing in an alphabet, but `event.input` is always there. Only
   `op` or `args` can tell them apart, and neither is described. A core that forgets
   loses the gesture without any error.
5. **`holds` repeats its dependencies.** "`value` … does not repeat its dependencies",
   yet an observer's value is `{"holds":[…]}` with the same handles as dependencies.
   By the guiding rule, the value should be `{}`. *Checks: as written for observers.*
6. **A core has no way to ask for a flush.** `make` returns `value`, `parts` and
   `hold`. "Every canvas change is flushed" is therefore either true of every
   application, or knowledge of the canvas in the supervisor. It is not said whether
   `hold` and `undo` are flushed. *(note)*
7. **Mounts are "not recorded", but a name "always belongs to the same app"** and
   keeps doing so across restarts. A name that was mounted and never used shows the
   contradiction. *(note)*
8. **An observer and the root share one namespace.** `state {name}` finds both, so an
   observer named `canvas` is ambiguous. *(note, but the root's state must survive)*

## Gaps that affect correctness

9. **What `add` starts from is not defined**: `undefined`, `null` or `{}`. The state of
   an unused holder is therefore not defined either. *(accept all three, note)*
10. **What happens to things placed from an item that is combined away.** Nothing may
    move, but not what they are placed from afterwards. Attaching them to the new item
    can form a loop when the first item hangs on one of them. *(any `from`, nothing
    may move, note)*
11. **Scale when combining.** The new item takes the first one's place, scale
    included, or keeps scale 1 with the scale inside `at`. *(accept both, positions
    must be exact)*
12. **An equal revision.** The same change after `undo` can give a handle already
    recorded, which "is not written again", yet the pointer must name "a handle in
    this commit". *Checks: it must become current.*
13. **Undo is shared.** One observer's `undo` undoes another's change. The observer
    keeps holding what was undone, and also what was removed. *(note)*
14. **Values that are not JSON** (`undefined`, `NaN`, functions). *(note)*
15. **What a core sees of a refusal.** "Ends the whole request" is taken to mean that
    `try`/`catch` around a `yield` cannot save it.
16. **Cores that change their inputs.** Purity is not enforced, so a `make` that
    changes `state` and then refuses can leave the live state wrong. *Not checked.*

## Formats and names

| Topic | Problem | Checks |
|---|---|---|
| Canonical JSON | Number format, string escapes and key order beyond ASCII are not given | as `JSON.stringify`, keys in UTF-16 order |
| V4 and V5 specs | `flush`, `saved`, damage and test controls are only named here | the behavior of the V5 suite: `syncs`, `flushed_bytes`, `steps` in `-stats` |
| Name of the shipped application | Not given | the one whose root is `canvas` |
| Input `op` and `args` | The host's or the canvas's | accept both |
| Observer's producer and state | Not named; a list or `{"holds"}` | accept both, note |
| Order of a revision's parts | Thing then input, or the reverse | accept both |
| `undo` with nothing to undo | `null` or a refusal | accept both, note |
| `place` with fields left out | Defaults or a refusal | note |
| `items` with `place`, or an item twice | Not defined | note |
| `text` that does not match its chars, a char from chars, a word from marks | Not defined | note |
| Same id with other content or target | Not defined | one change only, note |
| Handles of another mounted application | Readable, holdable or neither | note |
| `hold` returned by an inner core, a core calling the root | Not defined | note |
| "One letter" | Code point or grapheme | only single code points are used |

## Not checked

- Whether the supervisor is bigger than V5's, the first "wrong if" test.
- The commit rules on hashes, order and pointers. Only the inside half could break
  them, so from outside only unknown dependencies can be tried.
- A core that never returns, one that does I/O, and one that changes its inputs.
- Whether a refused request's input handle was kept. Its exact form is not fixed.
- Two supervisors on one journal, and strings holding half of a surrogate pair.
