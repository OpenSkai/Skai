# 88 · Selective context

Studio's conversational Think image can keep full observations in the
Starlark session and choose what reaches its next model update. The human
can inspect the complete results through the reply's context. Act's image
and execution grants are unchanged.

## Explore a project

In Plan, focus a directory and click **Use in Think**. This stages its
workspace-relative path for the next message. The composer lets you remove
it before sending. The context inspector shows the focus after each reply.
The project query requires both `ls` and `cat` in Think's existing grants.

```python
focus("controller")
matches = tools.tree("Session")
inspect(matches.nodes, start=0, count=5)
```

`focus()` resets to the workspace root. Focus persists across programs and
turns and only filters project queries. It does not change cwd, grants,
or Plan. Queries read a working-tree snapshot on first use in each turn.
They include saved metadata and discovered declarations, with the same
Git ignore rules as Plan. Unsaved project IDs can change on a later scan.

`tools.tree()` holds descendants as a flat list with parent IDs. A query
filters names by case-insensitive substring. Rows have name, kind, id,
parent, path, signature, intent and missing fields. Paths are relative to
the workspace root and retain that origin across cd. Inspect a row, a
page, or a single field. The raw result stays in the local journal.

```python
file = hold(tools.cat(matches.nodes[0].path))
inspect(file.stdout, start=20, count=10)
```

- **hold** returns its argument as a handle or a collection of handles.
  Use it in the program that first gets the data. It suppresses automatic
  delivery of the underlying new observation, including when called on a
  derived field. Tree results are held automatically. Small tool results
  remain visible until the automatic projection reaches 8 KiB of encoded
  values per program. Larger values stay held. Earlier updates are unchanged.
- **inspect** returns the selected value and queues a page for the next
  model update. Start is zero-based. The default count is 40 lines or
  list entries. Use the returned next index and optional next_offset
  (Unicode code points within a long line) to continue. Up to 32 pages
  share 8 KiB of JSON item payload per program, separate from automatic
  delivery. Quotes and JSON escapes count. The model sees literal
  `<`, `>` and `&`. Structured records stay whole. Select a field to
  examine part of one.

## Small peeks and large reads

```python
r = hold(tools.cat("frontend/tsconfig.tsbuildinfo"))
inspect(r.stdout, metadata_only=True)
inspect(r.stdout, max_chars=80)
```

`max_chars` is a positive cap across the page's text, measured in Unicode
code points. Structured entries count their serialized characters.
`metadata_only=True` computes the page against the remaining budget and
omits its content without spending item bytes. The response includes
`page_chars`, `page_bytes`, `page_items`, continuation fields when needed
and, for text, the first line's full `line_chars` and `line_bytes`.

Think can retain up to 8 MiB of stdout per read. Above this limit the call
fails explicitly. Other images keep their previous read limits. Summary
`bytes` reports the raw UTF-8 size of a string or stdout, including newlines.
`json_bytes` reports the serialized size of the complete value. Large
observations are stored in full in journals and visible to the human.
The original image and paging rules remain available for replay.

## Ask for judgment mid-program

```python
hits = []
for i in range(min(5, len(matches.nodes))):
    n = matches.nodes[i]
    if n.intent.text:
        v = judge(n.intent, goal="Does this require restoring previous state?")
        if v.verdict.text == "satisfied":
            hits.append(n)
inspect(hits)
```

A judge call pauses the current program. The shell runs a fresh tool-free
Claude session in a temporary directory. Its input contains only the
selected context and goal. It receives no Think history or project grants.
Each call consumes a separate model request. Prefer deterministic filters
and narrow candidates before calling it.

The result is a held record. The program can branch immediately on
`v.verdict.text`. Both satisfied and unsatisfied require a nonempty exact
quote of at most 1024 bytes. Invalid evidence, provider errors and ambiguity
yield unsure. The runtime records the source reference, criterion, quote
and first matching byte offset. Only the verdict and presence of evidence
appear automatically in Think's update. Use `inspect(v.evidence)` to see
the quote. A matching quote cannot establish that the conclusion is true.
Judgment never confers additional authority.

The local journal contains the full effect input and result. Replay consumes
these records without calling Claude or rereading the workspace. Holding
data controls automatic display, not confidentiality. Think can still use
held data in later programs or explicitly send selected data to Judge.
