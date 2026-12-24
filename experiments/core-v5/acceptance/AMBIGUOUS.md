# Problems found in SPEC.md while writing the V5 checks

Written from the spec alone. The most important come first. "Note" means a check accepts each reading and prints the one it saw.

## The design seems wrong or contradicts itself

1. **Asking Think directly has no consistent answer.** V5 says a request never waits for the outside world, yet Think's `ask` reply is described as an ordinary one, and only cores are barred from calling it. If the host may dispatch it and Skai is killed while it waits, "no commit: run it again" repeats a model call. V4 forbids that, and V5 forbids answering `interrupted`. Simplest fix: deny direct requests to programs that leave Skai. *(note)*
2. **Two starts in one request cannot be told apart.** Both results carry the same `start`, the handle of the request that asked. Giving each start its own handle, or a `ref`, would fix it. *(note)*
3. **A child can never use anything outside its owner.** `create` takes no `with`, so a child whose program has `needs` cannot be bound. A conversation therefore cannot ask Think itself, and `pencils` must relay for all of them. That is workable for one level, but limits composition.
4. **A result its core cannot handle has no end.** A delivery that throws or replies `failed` leaves no commit, so it is delivered again on every open. An upgrade that removes the `then` operation does the same. Nothing tells the host. *(note)*
5. **An interrupted question is invisible.** The spec does not say what `pencils` does with `{"status":"interrupted"}`. The host saw `asked`, and may see a question with no answer for ever. *(note)*
6. **A conversation named `strokes` collides with the strokes child.** Both are children of the canvas. Names containing `/`, or `self`, have the same problem.

## Gaps that affect correctness

7. **Starts made by a core that then replies `failed`.** Only its changes are said to be discarded. If its caller carries on, the start might still run. *(note)*
8. **How much a `failed` reply discards.** If a core is called twice in a tree and fails the second time, "the changes of the core" could mean that call or both. *(note)*
9. **When a start counts as sent.** After a kill between the commit's flush and the call, Skai must either run it or report `interrupted`. The journal cannot tell which happened without another record, and flushing that record costs a second sync. Checks accept both.
10. **Damage at the very end of the journal.** Damage to the proof of the last flush looks like an unflushed tail. The known limit covers only an exact cut. Firm checks damage only bytes covered by an earlier flush. *(note)*
11. **Close while Think is out.** It could wait, or leave the start to be reported as interrupted on the next open. The second loses an answer on every ordinary quit. *(note)*
12. **Failed requests and their ids.** Nothing is recorded, so a failed or denied id can later be reused with different content. Checks require that a retry runs again, and do not test the reuse.
13. **"As close as pinned notes allow" has no distance measure.** Checks accept the closest position by straight-line, horizontal plus vertical, or larger-axis distance.

## Formats and names

| Topic | Problem | Checks |
|---|---|---|
| Handles of changes | "The request that caused it" could be the root or the nested call. Two changes in one request may share a handle, so `references` may repeat. | note |
| Names from inside | `self` and child names in a core's view, in Think's `revisions` and in `changed` could be local or full. | accept both, note |
| `changed` contents | It could list only changed instances or all of them. | require the changed ones |
| Grandchildren | `owner/child` does not say whether `a/b/c` is allowed. | note |
| Conversation instances | Assumed to be the child named after the conversation, `canvas/<conversation>`. | required by the pencils checks |
| Creating `strokes` | No request runs at mount, so the child may not exist until the first one. | accept both |
| `children` | An object or a list, in files and in the restore event. | accept both |
| `stroke` revision | It could be the canvas's or the strokes child's. | note |
| Answer's place | "Near the question" has no distance. | within 1000 units |
| Creating a child twice, or with an odd name | Not defined. | note |
| Adding an existing note id, moving a pinned note | Not defined. | note |
| `then` naming a public or unknown operation | Not defined. | note |
| Starting a program that stays inside Skai | Not defined. | note |
| Bindings that are not mounted after a restart | It is unclear whether calls and starts still reach them. | note |
| Answers for an unmounted instance | It is unclear whether they arrive at once or on mounting. | note |
| View of a request still in progress | "When the request arrives" could exclude a change sent just before it. | note |
| `saved` when a start is committed | The commit is flushed, but not clearly before the reply. | note |

## Carried over from V4

These are still open, and each prints a note: retrying before the instance is mounted, reordered JSON keys, overlapping retry lines, and two supervisors on one journal. Refusals may be `denied` or `failed` wherever the spec does not say which.

## Not checked

- A reply sent alongside unanswered calls.
- `flush: true` from a core whose own reply is `failed`.
- A program whose `needs` or `creates` change in an upgrade.
- Zero or negative note sizes, and `near` naming a missing note.
- A core that never returns, and cores that do I/O. Both are out of scope.
