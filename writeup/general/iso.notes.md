1. **Answer:** notes for the writer.

`conv:N` is a line in `/private/tmp/skai-rooms/writeup/history/conversation.md`. `proto/` is `/private/tmp/skai-rooms/writeup/history/prototype/`. Other paths are in the repository. I ran no tests or programs. "Checked" means I found the line, code or commit. Conversation times are UTC. Git times are five hours earlier.

**A. Before the experiments**
- The person asked for a look at `system` and `studio` (conv:7). The assistant reported two bugs in the current app:
  - "One failed Claude call permanently kills a conversation" (conv:29).
  - "Conversations have a hidden lifetime compute budget" (conv:40).
  - It said it reproduced both with a fake model (conv:27). I found no fix: the latest commit touching `studio` or `system` is 132718f7, 2026-12-20.
- Person, on the new design: "it replaces the current kernel... And your right it should be a stroke not a rectangle" (conv:100).
- Assistant, on the size of the spec: "16 concepts and five private programs to save one stroke" (conv:182).
- Person, on how Skai differs from LiquidityTheory: "what im trying to do with skai is where state can be created at runtime" (conv:208).
- The person's written priorities are `priorities.md:3`, `:7`, `:11`: one effect loop, talk through the state model first, a home for physics.

**B. The versions, in order**

| | What it tried | Result | Commit |
|---|---|---|---|
| V1 | Supervisor, Pencils worker, storage (built by Codex, conv:486) | Full snapshots were journaled repeatedly (FINDINGS.md:9 at 2c649d0e) | bf52c227 |
| V2 | Save only the new stroke; Think and Human overlap | "journals shrank by roughly 83%" (FINDINGS.md:28) | 2c649d0e |
| V3 | Put an outcome and its reply in one record | Unfinished. "8 journal syncs instead of 10... Superseded by the program-controlled flush" (commit message) | e8b74941 |
| V4 | Program decides when to flush; a program is a folder | "one journal sync, down from ten in V2" (core-v4/LEARNED.md:6) | build 7ff4720e |
| V5 | Programs made of programs; one save per action | "The saving held. The split did not." (core-v5/LEARNED.md:5) | build 338279a0 |
| V6 | `mark → char → word → canvas` in one process | "It held." 103 checks pass, first run 98 (core-v6/LEARNED.md:6, 15) | e787ca8e |
| V7 | Time and mass worked out from handles | "The build works. The rule for mass does not" (core-v7/LEARNED.md:6). 138 of 141 | 88dfee91 |
| V8 | A handle is a value and parts; actors race | "It mostly held." 141 of 143, then the spec changed, then all 171 (core-v8/LEARNED.md:12, 15-16) | a0783eeb |
| V9 | `input, function, output` | Round one 103 of 104. Spec revised, not rebuilt | fb5d0cbb, 0d240bee |

**C. Why each one changed**
- **V2 to V4.**
  - Assistant, after injecting failures into V2: between authorizing a save and confirming it, "The project won't open" (conv:261). V2's own notes agree in part: "An interrupted storage intent with no durable outcome still stops recovery" (FINDINGS.md:40).
  - Disk sync took 54–61 ms per stroke (FINDINGS.md:50).
  - The person's idea: "the program can define its own recovery point" (conv:427). Then: "id rather it just be flush and checkpoint the same thing" (conv:459).
- **The loop.**
  - The person asked the assistant to take over from Codex (conv:509).
  - The assistant wanted to do the work itself (conv:515). The person refused: "id rather you spawn workers. isolation is important" (conv:527).
  - From V4 on, one worker builds and another writes checks from the spec alone (conv:533-534).
- **V5 to V6.**
  - "ten conversations ran 12 Node processes using 644 MB" (core-v5/SEAMS.md:42).
  - Person: "a lot of these are a decomposition problem", and "the process boundry should bound the memory" (conv:740, 744).
  - Assistant: "the split was mine" (conv:771).
- **V6 to V7.** Two V6 faults came from the assistant's spec: where a mark was drawn, and a move not counting as a reference (conv:1880-1883).
- **V7 to V8.**
  - V7's three failures: what you hold always wins, just before looks like just after, and two observers can be one handle (core-v7/LEARNED.md:21-26).
  - The assistant had said a note with ten others built on it outweighed the newest note (conv:1913). It took that back: "I told you something wrong earlier" (conv:1932).
  - Person: "mass in its current form is wrong... attention belongs to the actor" (conv:1973).
  - The person's race rule: "Let them race and then invalidate the emission if they lose" (conv:2205).
- **V8 round two.** Removed things stay, marked gone. Undo restores exactly (commit c4c37e1a; conv:2311-2312).
- **V8 to V9.** The person proposed `input, function, output` (conv:2389-2393).
  - Four throwaway scripts followed: "hi" (conv:2419), one chain (conv:2467), one `h` from a person and from an AI (conv:2510-2516), and six chunks making two apps (conv:2825). A fifth tested fifty strokes while the AI thinks (conv:2869). I did not find these scripts, so their results rest on the assistant's word.
  - Person: "no combine takes one input" (conv:2459).
  - Person, on input being the view shown: "a dependency we are willing to die on" (conv:2859).
  - Person: "race exists no matter what. state is local" (conv:2945). This became the spec section "I don't understand" (commit fd0eb34a).

**D. The canvas talk (between V5 and V6)**
- Settled in `SKAI-CANVAS.md`, commit 800aabc5: state is separate from its projections (:9), a mark is the smallest unit (:17), how a handle was made is its type (:46), the canvas is a holder (:54), place is relative (:59), brush belongs to the projection (:72).
- **Whitespace changed twice, both times by the person.** "The whitespace is marks" (conv:1183). Then "the absense of something" (conv:1225). Then "no the white space is marks" (conv:2694).
- **The assistant's ideas that were dropped:** marks holding other marks (conv:1045-1048, dropped at conv:1134), `Arrangement` (conv:1263), an "empty page" handle (conv:2664), and whitespace as the pen moving without ink (conv:2760).

**E. V9, round one**
- An attacker worked from the spec and a note of intent (conv:3183-3185). The assistant reran its programs and judged three results wrong:
  - A loser may never be told.
  - What an actor was shown can change later.
  - The cache can change an answer (conv:3225-3227).
- Checked in the build at `/private/tmp/skai-rooms/v9/build/core-v9`:
  - `chunks/race.js:71`: `last.delete(arrived.function)`. A loss is dropped when that actor's next thing arrives.
  - `cmd/skai/supervisor.go:365`: `view := remade(input, core)`. The view is recorded by input and core, without its output.
  - `cmd/skai/supervisor.go:358`: `if !a.states[input] || !s.givesView(a, core)`. This checks that the view is a real one, not that this actor was shown it.
  - `cmd/skai/inside.cjs:132`: `lasts &&= own !== undefined`. An answer that depends on who asked is not kept.
- The revised spec adds "a showing" and situations 13 to 17 (commit 0d240bee, which changes only `SPEC.md`).
- A second attack gave 1,245 runs. The assistant said: "I haven't rerun or judged any of it" (conv:3557). `runs.jsonl` has 1,245 lines.
- **Round two was not built.** "I won't build round two of the current one" (conv:3545).

**F. How the workers changed**
- A crawler read the pushed history (conv:3075). Its main finding, in the assistant's words: "I tested the wrong definition of time" (conv:3110).
  - Checked. The design says "How many cores something goes through to be observed" (`SKAI-CANVAS.md:91`).
  - V7 tested "the fewest steps between them" (`core-v7/SPEC.md:65`).
- The person's rules: "the person touching the world is disposable" (conv:3171), and a worker "can never self report its feelings" (conv:3211). The second is in commit 14dfab1a.
- Skills were made for attack, build, check, crawl, decompose and loop (conv:3315-3319, 3393). They are untracked: `?? .claude/agents/`, `?? .claude/skai/`, `?? .claude/skills/` in git status.
- The assistant's fence stopped workers handing back reports. It says it fixed this (conv:3472). It also says some commands still stall (conv:3559). I found no later fix.

**G. The last design: log, state, loop**
- The decomposer proposed that a core sees only what its input walks back to. As proposed it got none of 800 normal views right. With the assistant's repair it got all 800 (conv:3497-3498). It was dropped after the person said "the core needs operations in front of it" (conv:3514, 3537).
- The person's steps:
  - "you cant know something always gives the same output... its a projection of history" (conv:3726).
  - "a handle is static, a relation is the crossing point between something static becoming dynamic" (conv:3760).
  - "yes you can store the crossing. And thats exactly what the log stores" (conv:3791). The assistant had said it could not be stored (conv:3774).
  - Whether something can be rerun "can be a label the developer (us) just put on it" (conv:3834).
  - "that goes back to our time point. and its a parameter in similarity equation" (conv:3876).
- **Lean.**
  - `proto/Op.lean:36` states that erasing `h` is not allowed once `h` is no longer mounted.
  - `proto/Rel.lean:22` states that a record where one person did two things with one view is not a function.
  - The assistant says it compiled (conv:3589).
- **Prototype.** `proto/loop.js` is 49 lines. Its output:
  - `proto/try.out.txt:5`: "11044 / 0 (20 games, 21 with a loser)", for crashes at every line.
  - `proto/try.out.txt:6`: a core that drifts is caught on replay.
  - `proto/try.out.txt:12`: `open` gave a different answer for 17 inputs. `text` gave 0 (:11).
  - `proto/time.out.txt:12`: with no write to that place in between, `open` gave the same answer in 100.0% of 26,056 pairs. With one write, 7.4% (:13).
- **Limits of the prototype.**
  - "it runs in memory, and I wrote both the code and the tests" (conv:3851).
  - The crashes are cut logs that get replayed (`proto/try.js:16`), not killed processes.
  - The labels are still a table in the code (`proto/loop.js:21`), not in the log.
  - It has `open` and `put`, but no `search` or `mount`.

**H. Tested, only argued, open**
- **Tested by a separate checker:** V4 to V8, and V9 round one, on the scores above.
- **Tested only by the assistant:** the log prototype and its time counts.
- **Only argued:**
  - "A race is the same check", meaning time passed at that place (conv:3913). The code compares contents instead: `if(canon(g[0])!==canon(seen))` (`proto/loop.js:15`).
  - `search` as a handle with holes. It was run only on a three-line record (`proto/Rel.lean:19`, 33-37).
  - A foundation for AI memory. The person's idea (conv:2978). The assistant: "the foundation for memory, not memory itself" (conv:2999).
- **Open:**
  - What happens to things attached to something that is combined or removed (core-v8/LEARNED.md:3-6). V6 had already noted it: "they do not follow the new word" (core-v6/SEAMS.md, notes on combining). V9 leaves out moving and attaching (`SPEC.md:170` at d87c59cb).
  - The person's own definition of time has not been tested as he gave it (conv:3110). The assistant calls its latest count "close to this" (conv:3909).
  - The log grows: 60 steps made about 1,100 crossings (conv:3870).
  - Who does the mounting (conv:3623).
  - Studio: "The core has been tested a lot and drawn on never" (core-v8/LEARNED.md:66-67).

**I. Where it stands**
- `skai-2.0` is at a0783eeb, level with the local copy of `origin/skai-2.0`. It holds V4 to V8. V1 to V3 and V9 are only on local experiment branches.
- The assistant's last offer was to rewrite the V9 spec around the log, attack it, then build and check it (conv:3919). The person answered "We need to save this" and asked for these writeups (conv:3923).
- **Documents that are behind:**
  - `SKAI-CANVAS.md` has one commit, from before V6. It still lists mass as agreed (:92) and whitespace as an absence (:212).
  - `experiments/README.md:15` says of V8 "Losing, undo and history all work". `core-v8/LEARNED.md:21-22` says "Partly" and "Two gaps".
  - The assistant said it would fix both when it pushed V9 (conv:3130). V9 was not pushed.
- **Line counts to state carefully:**
  - The assistant said V8's supervisor "got a little smaller" (conv:2379). By the same count it is 916 lines against V7's 892, as it later said itself (conv:3157). My count agrees.
  - V6's "less than half the supervisor" is 824 against 1,821 lines. For the same features the writeup guesses about 1,300 (core-v6/LEARNED.md:10).

2. **Unknown:**
- Whether any test score is right today. I reran nothing. It would take running each suite.
- Which V9 check failed out of 104, and why. The conversation does not say (conv:3385).
- What Codex told its workers: "encrypted in the logs" (conv:491).
- What the person meant to add after "the state operations of the core are the tricky ones". The reply was interrupted (conv:3549-3553).
- Whether the person accepts the assistant's last version of time. His next message does not say.
- The state of GitHub itself. There was no network, so I saw only the local copy of the remote branch.

3. **Path:**
1. File list, git log and status, to see what exists.
2. `conversation.md`, all 3,972 lines, in five parts.
3. All seven prototype files, to check the last claims.
4. Branches, worktrees and commit stats, for order and what was pushed.
5. `experiments/README.md` and `priorities.md`, for the public summary and the aims.
6. `LEARNED.md` for V4 to V8, for results.
7. The rooms, to find the V9 build and the attack.
8. `SKAI-CANVAS.md` in full, and headings of the other two design documents.
9. V9 commits and all versions of its spec, for what round two changed.
10. Line counts for V4 to V8, `core-v7/SPEC.md`, V9 `race.js` and the attacker's `INTENT.md`.
11. V1 to V3 commits, and V2's `FINDINGS.md` and measurements.
12. V9 `supervisor.go` and `inside.cjs` in part, to check the crawler's lines.
13. `.claude/skai/README.md` and the loop skill, for how workers run now.
14. Parts of the V5 and V6 `SEAMS.md`, and V9's `AMBIGUOUS.md`, for older notes on open problems.
