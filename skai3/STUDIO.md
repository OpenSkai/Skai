# Studio's side

What Studio and its page do with [SPEC.md](SPEC.md), whose words are used here. `SPEC.md` says what travels on the
pipes. Here is what the page keeps, what is saved when things end, and how the app starts.

It is **wrong** if

1. A stroke is said to be saved that is not in the log, or a person is not told that one was not saved.
2. Something is drawn twice, vanishes for a moment while it is being saved, or is there twice after a retry.
3. What an act says its actor was looking at is not what the page showed when the gesture began.
4. An old answer or an old view takes the page back.
5. Studio learns where the log is, opens it, or starts the supervisor.
6. After any way of ending, a program that was started is still running.
7. With the supervisor absent, Studio does anything else than before this work.

## Starting

`Skai Pencils.app` opened from Finder or the Dock starts the supervisor, which starts Studio. Studio is
supervised if its environment has `SKAI_SUPERVISED=1`; the supervisor sets that, and nothing else. Studio marks descriptors 3
and 4 close-on-exec before it starts anything. The log is `~/Library/Application Support/Skai Studio/Skai3/canvas-v2.log`. The
recovery file is `recovery.json` beside it, and its path is the only one that Studio is given: `-Recovery PATH`.

There is one icon in the Dock, the window comes to the front, Cmd-Q quits, and the exit status of the supervisor
says how it went. Opening the app again while it runs brings the same window forward. Run without a supervisor,
`Studio` is what it was.

## What the page holds

```text
installed    the last view it applied: session, delivery, state, places in order of rank, mine, handles
pending      requests that `installed` does not show yet, in the order they were made
live         the mark being drawn, and the scene from when it began
```

A request stays in `pending` until it is *finished*: it has an answer, and if that answer made a state, `installed.mine` has its act.
The answer to what was made on this connection comes before a view that has it (SPEC.md), so the page never has to guess which request a mark came from. So a mark goes from `pending` to `installed` in one step, and is
neither gone nor there twice.

What is drawn is `installed`, then the marks of `pending` in order, less what undos in `pending` take away, then `live`. Nothing else is
kept. A request from the recovery file is not drawn while it has no answer, since the log may have it already.

**Pen down** freezes the scene: `delivery`, the state, `{"view": {"x","y","scale","width","height"}, "brush": {"color","size"}}`, and the
ids in `pending`. It is not touched again, whatever arrives, and however often the act is sent. **Pen up** makes the request, with a new id, and it is pending. A
canceled gesture leaves nothing. A page without a view yet does not draw.

**Undo** takes its scene when it is asked for. It is about the last mark on the paper, in the order they are drawn, that is this actor's: a pending one, or
one whose place is of an act in `mine`. If its act has no number yet, the undo waits for it, and says in `undoes` which request it waits for. If that one
does not land, the person is told and the undo is dropped.

**Requests are sent in the order they were made.** What was made after an undo that waits, waits behind it. At most 32 are sent and unanswered.
If an answer is `busy` the same request is sent again.

**An answer** other than success is told to the person, in the page, and what it was about leaves the paper. A mark that was drawn on top of
one that failed is not affected.

**`unresolved`** is an answer that nobody can say more about now. The request is put aside, with every undo that waits for it: the person is told, it leaves the paper and `pending`, and it is not dropped, so
Studio keeps it for the next start. Nothing waits behind it.

**A view** of another session, or whose delivery id is not above the installed one's, is ignored. Otherwise it is applied if it is full, or its `base` is the installed delivery, and
every handle that its places need is there. Then `installed` is sent. If not, it is not applied, and the page asks for a full look. "Saved" is shown only
when every request has its answer and none was put aside since the page was loaded. If some were, the page says for as long as it is open how many were not saved and are kept for the next start.

A mark that would make a line longer than the limit is not sent: the page says so, and it never becomes pending.

**Studio keeps a copy** of every request that has no answer, waiting undos too, from the moment the page made it. So the page can die and nothing is lost: Studio
then writes the recovery file, says `close` to nobody, and exits with 1, and is started again.

## Ending

**On quit** a mark being drawn ends as if the pen went up, and the page takes no more gestures. Studio waits up to five seconds for every request to be answered. What is left then is written to the
recovery file: to a new file beside it, synced, and renamed. If that cannot be written the person is told, in a window that has to be
dismissed or closes by itself after thirty seconds. Then, in every case, it says `close`, waits up to a second for the answer, and exits: with 1 if something could not be saved, else with 0. If the pipes end at any time, the
same is done without the waiting and the `close`, the person is told why, and it exits with 1. Nothing is written if nothing is left.
Being killed can prevent all of this.

```json
{"version": 1, "log": "<identity>", "actor": "human", "requests": [
  {"request": {"id": "r41", "op": "act", "session": "s7", "delivery": 12, "core": "canvas", "by": "human", "scene": {}, "made": {}}},
  {"undoes": "r41", "request": {"id": "r42", "op": "act", "session": "s7", "delivery": 12, "core": "canvas", "by": "human", "scene": {}}}]}
```

**On start**, after the first view, the requests in the file are sent in order, exactly as they are. An undo that waited gets
`{"value": {"undo": n}}` from the answer to what it undoes, and is dropped if that did not land. A request that was answered in any way, an
error too, is finished, and errors and losses are told to the person. One that is `unresolved` stays in the file and is said to be so. New gestures wait until all were
sent. The file is replaced as its requests are finished, and before an undo that got its number is sent, and removed with the last. An undo that waits for one that is `unresolved` stays too, as it is. What is in the file and what the page
makes anew are written together if things end again. A file with another `log`
or `actor`, or that cannot be read, is left alone, and the person is told where it is; nothing in it is sent, and a new
file gets another name.

## The part that can be checked alone

All rules about the page are in one file, `studio/Pencils/ink.js`, that touches no window and no clock. In a page it defines `Ink`; in Node it is
what `require` returns. The rest of the page calls it and draws what it says.

```js
const ink = Ink({id})        // id() gives a new request id
ink.on(event) → [effects]    // everything that happens goes in here, and everything to be done comes out
ink.drawn()   → [{"points","color","size"}…]     // the paper, in order, live mark last
ink.saved()   → true if every request in `pending` has its answer. Quitting waits for this, and so not for what was put aside
ink.aside()   → how many requests were put aside, the undos that waited for them included
ink.last()    → the mark that an undo would take away, or undefined
```

| Event | |
|---|---|
| `{"line": object}` | a line from the supervisor: the greeting, a view, an answer, a ping |
| `{"recover": [entries of the recovery file]}` | comes once, after the greeting and before any view; `[]` if there are none |
| `{"down": [x,y], "view", "brush"}`, `{"move": [x,y]}`, `{"up": true}`, `{"cancel": true}` | the pen. At `down` the mark has two points: `[x,y]` and `[x+.1,y]` |
| `{"undo": true, "view", "brush"}` | |
| `{"quit": true}` | no more gestures. A live mark ends as with `up` |

| Effect | |
|---|---|
| `{"send": object}` | to the supervisor |
| `{"keep": entry}` | Studio keeps it, as an entry of the recovery file, in place of an earlier one with this request id. It comes before the `send` of it |
| `{"drop": id}` | it is finished with, and Studio forgets it |
| `{"tell": text}` | the person has to know |
| `{"paint": true}` | `drawn()` may be different now |

A page asks to follow `canvas` when it is greeted. `drop` comes when an answer that is not `unresolved` or `busy` arrives, since from then on the log has it, or nobody will.

## Situations

1. Draw, quit, open: the same marks, byte for byte, and the same pixels.
2. Draw and undo at once: the undo's scene has the stroke as pending. Both arrive in order, and nothing is left on the paper.
3. A view arrives while a mark is being drawn. The mark goes on, the view is applied under it, and the act names the older view.
4. Draw ten strokes faster than they are answered: each is on the paper all the time, once.
5. The supervisor is killed while a stroke is pending. Studio saves it, says so, and closes. The next start draws it once,
   whether it had been committed or not.
6. The same, with an undo waiting for that stroke.
7. Another actor draws while the page does nothing: it appears.
8. A patch arrives with a base that is not installed, or without a handle it needs: a full look, and the right paper.
9. Quitting while a stroke is on its way: it is in the log, or in the recovery file.
10. The recovery file cannot be written: the person is told.
11. Nothing runs any more after quitting, after a crash of Studio's, after a crash of the supervisor's.
12. Draw, draw, undo, undo, without waiting: nothing is left on the paper or in the state, and nothing was an error.
13. A stroke fails while three made after it are on their way: it leaves the paper and the person is told, the three stay and are saved.
14. The page's process dies with a stroke unanswered: Studio saves it and exits, is started again, and the stroke is there once.
15. Pen down after a stroke was answered and before its view came: the scene names the stroke as pending.
16. Quitting while a command runs for longer than five seconds: Studio exits, is not started again, and the request is in the recovery file.
