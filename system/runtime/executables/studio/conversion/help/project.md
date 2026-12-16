tools.project() reads workspace nodes. The tree variable holds an executable plan. focus("relative/directory") narrows project queries and focus() resets. Both use the workspace root independently of cd.

    t = tools.project("Restore")
    inspect(t.nodes, count=10)
    inspect([n for n in t.nodes if n.kind.text=="function" and "restore" in n.intent.text.lower()])

The optional argument filters by name. Results include tree_id, revision, imported, head, branch and nodes. Rows have id, revision, name, kind, path, parent, signature, intent, intent_source and missing. Paths are workspace relative. Check name, path and signature before acting on a row. Read a fresh project each turn. If not imported, ask the human to import the workspace in Plan before proposing changes. Use tools.conversion.help() to investigate and propose changes.
