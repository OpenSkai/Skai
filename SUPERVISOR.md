# The supervisor as state machines

**Status: proposed, 25 December 2026. Nothing here is built.** It describes a new shape for the engine in
[skai3](skai3). What the engine does stays as [skai3/SPEC.md](skai3/SPEC.md) says, until a step below says otherwise.
The words it uses are today's. [MODEL.md](MODEL.md) has the ones that are to replace them.

## The idea

There are two kinds of things:

```text
machine   (state, event) → (new state, effects)
effect    do something once. Any result comes back as an event
```

**If it has to remember something between events, it is a machine. Otherwise it is a plain effect.** An effect may be a
message to another machine, and the sender does not need to know which it is.

Cores already have this shape: `canvas.star` is given its memory and an answer, and returns new memory and a request.

### Why change it

Today one struct, `Supervisor`, decides what comes next, groups log entries, syncs the disk, starts processes and
answers. Saving is called from ten places in two files, and Studio's state is a set of flags. Each new feature has to get
"save it before you act on it" right again.

### It is wrong if

1. A machine reads a file, a clock or a pipe, or starts anything, except through an effect.
2. Anything leaves the supervisor before every record made ahead of it is on disk.
3. Any code but the log machine asks for a write or a sync.
4. `verify` and the running supervisor use different rules for what comes next.
5. After steps 1 to 4, the same requests on a copy of the same log give a different log.
6. A stroke becomes measurably slower.

## The parts

```text
 lines, timers, exits, results
            │ events
            ▼
        ┌────────┐  messages   ┌──────────────────────────────┐
        │  loop  │────────────▶│ router · log · views ·       │
        │        │◀────────────│ Studio · worker              │
        └────────┘  effects    └──────────────────────────────┘
            │ plain effects
            ▼
 write · sync · send · spawn · kill · set timer
```

| Machine | Remembers | Today |
|---|---|---|
| **Router** | the facts so far, and where each action is | `Log`, `next`, `advance`, `do` |
| **Log** | the entry being filled, and what waits for the disk | `entry`, `commit`, part of `File` |
| **Views** | for each session and core, what its page has | `Following`, `follow`, `reports` |
| **Studio** | where its process is in its life | `studio.go` and its flags |
| **Worker** | whether it is ready, and the time each action has used | `Cores` |

A command has no machine of its own. The log already says that it started, and whether an output came.

## The loop

```text
take one event
give it to its machine
do the effects it returns, in order.
    An effect on a machine is finished, with everything that follows from it, before the next one starts
repeat
```

1. **One loop.** Machines are plain functions, not goroutines. Only slow effects run beside the loop, and each comes back as one event.
2. **Outside events wait** until everything inside has settled.
3. **The order of effects is part of the contract.** An answer goes before a view that has the act in it.

## The router

The router is a table. It has no I/O and no clock, so `verify` uses the same one.

An action's state is only **its last crossing**. The rest is in the log, which is why an action can be checked again later.

### What a line asks for

| Request | Allowed if | Then |
|---|---|---|
| `open` | on stdin, by a valid actor | record a session, answer |
| `look` | the session is this connection's | record a view, answer with it |
| `act` | the connection has this actor, and the view was prepared for them | record the act, then follow the next table |
| the same `act` again | everything in it is the same | answer from the log. Nothing runs |
| `installed` | the view is this session's | tell Views |
| `pong`, `close` | from Studio | tell Studio |
| `stats` | anyone | answer |

### What follows a crossing

| Last came out of | And it says | Next |
|---|---|---|
| actor | anything | its core |
| core | asks `read`, `seen` or `change` | that operation |
| core | asks anything else | `authority` |
| core | puts something over another actor's work | `authority` |
| core | puts something else | `put` |
| core | done with nothing to put, or failed | end |
| `authority` | granted a command | the command |
| `authority` | granted an edit | `put` |
| `authority` | denied a command | the core that asked |
| `authority` | failed | end |
| `read`, `seen`, `change`, command | anything | the core that asked |
| `put` | anything | end |
| anything that goes back to a core | but that mount is gone (step 8) | end |

### What each instruction needs

| Instruction | Permission (step 5) | Runs in | Can be run again | Must be on disk first |
|---|---|---|---|---|
| `read`, `seen`, `change` | `r` on the place | memory | yes | no |
| `put` | `w` on each place, see *Permission* | memory | yes | no |
| core | `x` on the core, and it is mounted | worker | yes | no |
| command | `x` on the command | process | **no** | **yes** |
| start Studio, `terminate` | the supervisor only | process | **no** | **yes** |

The last two columns are the part of the old core/runtime split that has to survive. Whoever sends an effect need not
care what it is. Recovery must know whether it may happen twice.

Today only commands and changes to what others left are checked, by `authority`.

### Permission

The state is a tree of places, so permission works as it does for files: `r`, `w` and `x`, for an actor, at a path.

| | On a place | On a core or command |
|---|---|---|
| `r` | read it, and find it with `search` | read its source |
| `w` | change it, or put something new under it | mount or unmount there |
| `x` | go through it to what is below | run it |

1. **It belongs to the path, not to the handle.** Handles are named by their content and shared, so one handle can be in two places with
   different permissions. Knowing a handle's name does not give the right to read it.
2. **The nearest rule above a path holds**, so one row can cover a whole tree.
3. **The owner of a place is the actor whose act left it as it is.** An owner may always change it, so everybody can undo their own work.
4. **A canvas is like `/tmp`.** Everybody with `w` can add to it, and only the owner can change what is there, unless a row gives an actor `w`
   on what others left. That is what `edit` grants do today.
5. **Only refusals are recorded.** The rules are in the log, so `verify` can work out every permission that was given.

Places are one flat list for each core today. Paths and rule 2 need them to be a tree.

### Unmounting is a race

An action does not hold its core in place. If the core is unmounted while a command runs:

```text
the command runs to its end           it cannot be called back
its output is recorded                it did happen
the router looks for the core         it is not mounted
the action ends there                 nothing is put. The state stays as it was
the actor is told                     "the core was unmounted"
```

- It is the same kind of loss as when somebody changed a place first: a result, not an error. Nothing is rolled back.
- **The check is for the same mount, not the same name.** If the core was unmounted and mounted again meanwhile, the action still ends. The new
  one may have other code, and never asked for this.
- The places stay when a core is unmounted. Mounting it again finds them.
- The log has mounts and outputs in order, so `verify` sees the same race and the same end.

### At the end of an action

```text
log.after(send the answer)
views.moved
log.cut
```

For a command, which must not start before it is saved:

```text
log.record(the command, started)
log.after(run it)
log.cut
views.moved
log.cut
```

## The log

It takes three messages:

| Message | Meaning |
|---|---|
| `record(crossing)` | put this in the entry being filled |
| `after(effect)` | do this once everything recorded so far is on disk. If nothing is waiting, do it now |
| `cut` | the entry is complete. Without crossings it does nothing |

```text
         record               cut                 synced
 idle ──────────▶ collecting ──────▶ syncing ──────────────▶ idle
                                        │
                                        │ write or sync failed
                                        ▼
                                      failed
```

- **syncing → idle** releases the effects that waited, in the order they were given.
- **failed** is final. Nothing that waited is released, and the supervisor ends. Memory is then ahead of the disk, and the next start
  reads the disk.
- **Everything that goes out uses `after`**, errors too, so that nothing can overtake an earlier answer.
- When an entry is opened, the log first asks Views for reports that are waiting. They go in front, as they do now.
- **The log does not log itself.** Its state is rebuilt from the file on opening.

`record` also updates the router's facts at once, before the disk has them. That is safe because nothing gets out until the sync.

In the first version the loop waits for the sync, as it does today. The states are there, and nobody else runs during `syncing`.

## Views

One small machine for each session and core that is followed.

```text
            look, follow            installed, or an act names it
 not followed ──────▶ outstanding ──────────────────────▶ up to date
                          ▲                                   │
                          └───────────────────────────────────┘
                              the state moved: prepare a patch
```

- If the state moved while a view was outstanding, the next patch is prepared as soon as the report arrives.
- A new `look` with `follow` replaces what was outstanding.
- A report waits here for the next entry. If an act names the same view, the act is the report, and the waiting one is dropped.

Resending a lost view, planned from the Codex build, adds two timers and a `stalled` state here and nothing anywhere else.

## Studio

```text
 starting ──▶ running ──▶ leaving ──▶ exited
    │            │  close     ▲          │
    │ cannot     └────────────┘          ├─ it said close ─────▶ supervisor ends
    │ be run         pipe ended          ├─ starts are left ───▶ starting
    ▼                                    └─ none are left ─────▶ supervisor ends, 1
 supervisor ends, 1
```

| State | Event | Effects |
|---|---|---|
| starting | entered | record the start, `after` spawn, cut |
| running | `close` | answer, set the kill timer, go to leaving |
| running | pipe ended | record `disconnected`, set the kill timer, go to leaving |
| leaving | pipe ended | record `disconnected`, if not recorded yet |
| leaving | kill timer | record `terminate`, `after` kill, then record what came of the kill |
| running, leaving | process exited | record `disconnected` if not recorded yet, then the exit. Go to exited |

**Silence is a second, smaller machine** beside this one, until Studio is disconnected:

```text
 answering ── a ping is not answered in time ──▶ silent ── anything arrives ──▶ answering
```

It records `silent` and `back`. The planned alert is shown and dismissed on these two arrows.

A kill is not an exit, and a timeout is not a death. Only the process ending moves this machine to exited.

## The worker

```text
 none ──start──▶ ready ──step──▶ running ──made something──▶ ready
   ▲                                │
   └──── kill ◀── too long, too much memory, too big, or it ended
```

In the first version the loop waits while a core runs, as it does today.

## Speed

A saved stroke takes about 5 ms, and a plain sync alone takes 4 to 5 ([measured](skai3/LEARNED.md)). So routing is probably
not what costs time, but it has never been measured alone.

1. **Measure first:** the time in the loop without the sync and without the core, at 10 and at 2,000 strokes.
2. **Then set a limit** from that number, and add it to the checks.
3. **Do not walk an action again for each step.** `before` and `act` in `follow.go` go back through the whole action each time. The router can keep the act and
   the last core step beside the last crossing.

## Order of work

Each step is finished when `skai3/check.sh` passes and *it is wrong if* 5 holds: the old and new engines are given a copy of the same log and
the same requests, and the files they leave are the same, byte for byte.

| Step | What | Changes behavior |
|---|---|---|
| 0 | Measure the loop. Write the old-against-new comparison | no |
| 1 | Take the log out: `record`, `after`, `cut` | no |
| 2 | One type of event, and one loop that does effects | no |
| 3 | The router as tables, shared with `verify` | no |
| 4 | Studio and Views as machines of their own | no |
| 5 | `rwx` on every instruction, and places as a tree | **yes** |
| 6 | Cores beside the loop | **yes** |
| 7 | Several entries for one sync | **yes** |
| 8 | `mount`, `unmount`, `search` | **yes** |

### What makes the later steps hard

**6, cores beside the loop.** Today one slow core holds up everybody for up to two seconds. But an action's crossings are numbered as they happen and must
be next to each other in one entry. If others act meanwhile, each action needs a draft of its own that gets its numbers at the end, and what it read
may no longer be true by then. `put` already checks that after a command.

**7, several entries for one sync.** The format promises that an intact entry proves everything before it was synced, and opening
forgives damage only in an unfinished last line. With several entries waiting, a power cut could damage one in the middle. Either one entry has to
hold several actions, or the rule for opening has to change.

**8, mount, unmount and search.**

- `mount` and `unmount` change the router's table. They are recorded like everything else, so an old action is still checked against the table it ran with.
- `search` can be a long walk, so it should run beside the loop on one fixed state. Old states never change, which makes that safe.
