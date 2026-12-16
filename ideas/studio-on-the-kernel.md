# Studio on the kernel

Decision · 2026-12-15 · Branch `skyra-2-studio-on-kernel`

Skyra 2 is a fresh start. `system/` has one execution model: the kernel's
requests, descriptors and rights, journaled effects and pinned Starlark
images. Studio is written against that model. Nothing from the prototype is
ported into `system/`, and there are no adapters that translate between a
second request dialect and the kernel's.

## What went wrong

Commit `8d74acf` removed `system/`'s import of `skyra/typesys-prototype` by
copying the prototype into `system/`:

- the act library became `image/studio/act` (2.8k lines)
- experiment 79's image runtime became `image/studio/isolated`
- the read-only and write dialects, `spec` and `manual` became
  `runtime/executables/studio/*`
- experiments 88, 93, 94 and 96–109 became one conversion service whose
  "operation bodies are the prototype's own"

`host/studio` then translated between the two systems. `interpreter.go`
projected argv commands onto kernel requests, `tools.Bind` checked that the
argv matched the kernel operation, and `events.go` and `context.go` turned
the results back into the dialect's observations. About 7k of the module's
17k non-test lines were this second system. Reconstruction's writer and
challenger ran on the nested `isolated` interpreter, beside the kernel
rather than on it.

The fresh-start decision was never written down, so the change looked
like an ordinary dependency cleanup. This doc and
[seam.md](seam.md#fresh-start) now record it.

## The rule

- **One contract.** A frame asks with `process.Request`. The core turns it
  into `run.Execute`, and the runtime answers with `run.Observation`.
  Nothing else carries a tool call.
- **One authority.** Descriptor rights from the closed vocabulary, plus
  named capabilities. A host maps its UI toggles onto rights once, when it
  writes the approval, and never again.
- **One interpreter.** Images run in `kernel/process`. A built-in program
  that is Go code runs as kernel pipeline steps (`runtime/steps`).
- **Cut, don't port.** When a Studio feature has no clean home on the
  kernel, it is deleted and listed below. It comes back only by being
  rebuilt on the kernel.

## Kill list

The prototype vectors (`testdata/vectors.json`, 22 cases, 93 steps) recorded
the old Studio's Think-side behavior. They go with the code they pinned.
Each behavior is either **kept** (it has a kernel home), **moved** (it gets a
new kernel home) or **cut** (deleted, and listed so it can be rebuilt on
purpose).

| Behavior | Fate | Where it lives now |
| --- | --- | --- |
| Think conversation: model turns, programs, replies, status notifications | kept | `image/think` conversation image, `host/studio` bridge |
| Think reads the workspace (`ls`, `cat`, `grep`, `head` …) | kept | kernel file operations on a read-only fd 3 |
| Human column toggles → grants | kept | `host/studio` maps toggles to rights once, at approval |
| Approval pinned to the program, never replaced | kept | `boot.WriteApproved` / `boot.Approved` |
| Journal recovery with keep / retry / abandon | kept | `shell.Decide`, `recovery` events |
| Editor: run one Act program with the Human's rights | kept | `image/act` |
| Editor: Human REPL across several programs | kept | a small `human.star` image |
| Plan: scan, show, source, candidates, import, save, intent | kept | `runtime/executables/plan`, `cmd/project` |
| Plan: reconstruct, verify, build, apply | kept | kernel pipelines through `plan.*` |
| Challenge generation | moved | `plan.challenge` (was Think-only `conversion.challenge`) |
| Reconstruction writer and challenger | moved | model steps of the built-in program; the nested interpreter is gone |
| Think: `project.tree`, `conversion.status / inspect / candidates / missing_intents / blocked / verifications` | cut | Think reads `.skyra/` with file tools; Plan has `candidates` |
| Think: `conversion.reconstruct / verify / build / challenge` | cut | the loop runs through Plan; Think invoking the compiler belongs to construction |
| Think: investigations (`callers`, `dependencies`, `tests`, `history`) | cut | `grep` covers the common case |
| Think: `conversion.samples` | cut | diagnostic only |
| Think: drafts (`draft_reconstruct`, `draft_challenge`, `draft_verify`, `draft_revision`) | cut | |
| Think: `conversion.propose`, `conversion.pending`; Plan: `decide`, `reverify`; batch proposals and draft challenges | cut | intent edits go through Plan's `intent` and `save` |
| Think: `judge` (isolated evidence judge) | cut | if wanted, a kernel node with its own image, not a tool |
| Think: `help` topics and the `capabilities` catalog | cut | kernel `tools.help()` lists bound operations |
| Held-value inspector (`context` on replies), `exec` events, `tree_commit`, `review_update` | cut | the desktop shows replies and status only |
| Bounded model context (`Selection`: hide large values, page on demand) | cut | open gap, see below |
| Native Go per-turn switch | cut | `native_go` was only for Think's verify/build, which are gone |
| Tree runner and planner (`skyra-boot`, YAML trees, `spec.md` planning) | cut | a tree is a `node.Program`; `cmd/system` runs one |
| Staging the prototype as a companion module; building `./experiment/studio` | cut | builds target the system module's `./cmd/studio` only |
| `TestPrototypeVectors` and the 93 recorded prototype observations | cut | they pinned the deleted dialect |

## Shape after the cut

```text
desktop ──JSON lines──▶ host/studio (bridge)
                          │  program + approval (boot)
                          ▼
                     kernel shell ──▶ runtime/executables (files, model)
                          │
                     image/think · image/act · human.star

desktop ──Plan button──▶ cmd/project ──▶ kernel shell ──▶ runtime/executables/plan
                                                         └─ reconstruction steps
```

Studio's Go side is the bridge plus its images.

## Decisions made while cutting

**The writer and challenger are model steps, not image frames.** I first
planned to make them spawned kernel frames with pinned images. The code
showed that the `isolated` images did nothing the kernel didn't already do:
`act.star` called the model, wrote the reply verbatim to `candidate.go`, and
the Go caller read the file back. The model already supplies only data, and
trusted Go already chooses where output goes. As pipeline steps
(`steps.Do(… "model" …)`), each call is a journaled effect with a receipt,
counted against the model cap and repeated in a fresh session on recovery.
An image frame would add a second hop with no new authority boundary. The
prompts are now Go constants beside their callers.

**Challenge generation is a Plan action.** `plan.challenge` replaces Think's
`conversion.challenge`, so the whole loop (challenge, reconstruct, verify,
build, apply) runs through the Human's channel. The request names the node
revision the person reviewed; a changed node refuses.

**Apply edits through `os.Root`.** `apply` swapped the `writes` shell for a
root-scoped compare, synced temp file and rename. The pipeline step keeps its
before and after witnesses, and `TestCompositeReconstruction` still recovers
from every interrupted step.

**Think gets file tools only.** Exposing namespaced built-ins to images
would have needed a kernel change to serve tools this cut removes. How Think
invokes the compiler is a construction question. Native Go is now only in
the Plan operations that declare it.

**An approval covers what the program holds, not the UI toggles.** Resume
rebuilds the program from the desktop's request and compares digests.
Narrowing the Human column without changing Think's rights keeps the
conversation. Changing Think's rights needs a new one.

**A supervised worker locks its journal only while it drives.** The first
version of the bridge held the journal for the whole session, and the
supervisor's swap test failed: the replacement worker couldn't replay the
journal to prove it reached the same state. The old bridge reopened the
journal per turn. `boot.Worker` now has `Release` and `Hold` for this.

**Smaller cuts.** The supervisor no longer passes the prototype's
`skyra-capabilities` catalog path to workers. Runtime builds target only
`skyra/system`'s `./cmd/studio`. Existing `.draft` challenge files are
ignored. `studio/build.sh` no longer builds `skyra-boot`.

## Result

| | Before | After |
| --- | --- | --- |
| Non-test Go in `system/` | 16,748 | 9,432 |
| Studio integration (Go + Starlark) | ~7,000 | 508 + 8 |
| Tool contracts | 2 | 1 |
| Starlark interpreters | 3 (kernel, act library, isolated) | 1 |

`go vet ./...` and `go test -race ./...` pass. New tests cover Think reading
through fd 3, write denial, resume, a changed approval, an interrupted model
call recovered in a fresh session, both editor modes, and `plan.challenge`
feeding verification end to end. The supervisor's swap and rollback test was
rewritten against the kernel's Think and passes.

## Open

- **Proposal and commit model in `runtime/project`.** `commit.go`,
  `superseded.go` and most of `records.go` (about 450 lines) served the cut
  proposal flow. `store.go` still reads and writes `commits` in
  `.skyra/project.json`. Removing them changes the project file format in
  users' workspaces, so it's a separate decision.
- **Bounded model context.** `image/think` sends every newly held value to
  the model in full. The old `Selection` hid large values and paged them on
  request. That belongs in `kernel/process` as a general image facility.
  It was cut, not ported.
- **Desktop.** The Swift app still renders the cut events (inspector,
  tree commits, Plan proposals, tree preview) and calls `skyra-boot` from
  `Boot.swift` and `TreePreview.swift`. Those views now get nothing. The
  app needs its own pass. Think chat, editors, recovery and runtime
  switching use the same wire messages as before.
- **Construction.** Think driving challenge, reconstruct and verify should
  come back as routes to built-in nodes, so the kernel's route policy
  governs it.
