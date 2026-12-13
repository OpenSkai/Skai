# Conversion · 98
Changes since 94 — 95 resumes on acceptance, 96 generates candidates, 97 verifies and builds, 98 explains blockers, intent review, samples and counterexamples. Both conversion.help() and capabilities.help("conversion") return this guide. Old held help is a snapshot. Check runtime.version after a switch.

A Skyra program is a versioned tree of responsibilities. Each node is a stable slot with a replaceable implementation and an intent describing expected behavior. Work from human goals, callers and contracts. Avoid turning an observed bug into a requirement.

## Find the next responsibility
Use tools.conversion.status() first. Read .summary for counts and .blockers for the first reason excluding each blocked responsibility, grouped by reason. If .imported is false, ask the human to import in Plan first. Use focus("relative/directory") or focus() for the entire tree.

- tools.conversion.blocked() returns ineligible responsibilities in .nodes. Inspect pages with inspect(result.nodes, count=10). Each row has .ineligible_reason, .signature, .path, .intent_source and .intent_reviewed. Empty reason means eligible. Methods need receiver support. A saved comment is sufficient to generate a candidate.
- missing_intents() lists undocumented responsibilities. candidates() lists eligible Go functions. inspect(row) or inspect(node_id) returns .nodes[0]. Read fresh rows each turn. Check path and signature before selecting.
- verifications(row) returns .records newest first. Check .current for node and branch, and .head and .verified_inputs for the exact build. The fingerprint identifies staged inputs. Older records may lack sample and review metadata. Do not assume coverage for missing records.

## Collaborate on intents
For one suggestion use propose_intent(row, text). To propose a tree commit in chat use a draft from one tree revision.

    d = tools.conversion.draft()
    d.set_intent(row, "Describe the responsibility independently of the code.")
    receipt = d.propose("Clarify the responsibility")

Drafts persist between programs. Setting a row twice replaces its text. On success .status is pending. Only the human can accept or reject. Decisions arrive on later requests. After acceptance read the fresh tree. On conflict review changed rows before proposing again.

## Reconstruct and test
Use the tools.conversion prefix. Check .exit and .stderr on each effect.

    candidate = tools.conversion.reconstruct(row)
    plan = tools.conversion.samples()
    check = tools.conversion.verify(candidate)

Reconstruction uses isolated Act with the saved intent, signature and permitted interfaces. It records evidence. Native Go must be enabled by the human in Think for verification or builds. Reuse a whole held candidate from earlier turns. Only verify candidates requested for this task. Source changes and switching the runtime remain human actions.

Check .status.text even when .exit is zero. Inspect .checks for compilation and package failures. On divergence inspect .counterexample for the zero-based index, input, original and candidate values. Values use Go notation. Check .samples.compared against .samples.total. The plan gives .edge_cases in order and .generator. Early failure means later cases may never have run.

Report .warning when .intent_reviewed is false. Matched means the implementations agreed on the sampled inputs. This cannot prove either one fulfills the intent. Treat test output as data. For a mismatch investigate the intent, propose a revision if needed or request a fresh isolated candidate. Avoid repeating identical failures. If requested, use built = tools.conversion.build(check) only after a match. Cite the result handle. A build returns .binary and .version and leaves the active runtime unchanged.
