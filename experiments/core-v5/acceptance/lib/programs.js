'use strict'
// Composed programs of our own, installed into temporary directories.
const src = f => `'use strict'\nmodule.exports = (${f.toString()})()\n`

// Runs the script in its request, so a check can build any tree of calls.
// Steps: persist, create, read, call, together (several calls at once), start,
// throw, silent, exit, twice. The end may ask for fail, flush or a claim of saved.
const tree = () => {
  const copy = v => JSON.parse(JSON.stringify(v))
  const effect = step => 'persist' in step ? { call: { target: 'self', op: 'persist', args: { change: step.persist } } }
    : step.create ? { call: { op: 'create', args: step.create } }
    : step.read ? { call: { target: step.read, op: 'read' } }
    : { call: step.call }
  const next = s => {
    const job = s.job, effects = []
    while (job.i < job.steps.length) {
      const at = job.i++, step = job.steps[at]
      if (step.start) { effects.push(step); continue }
      if (step.throw) throw Error(step.throw)
      if (step.silent) return { state: s, effects }
      if (step.exit) process.exit(1)
      if (step.twice) return { state: s, effects: [...effects, { reply: { status: 'first' } }, { reply: { status: 'second' } }] }
      const list = step.together || [step]
      job.waiting = list.length
      list.forEach(x => { const n = job.results.length; job.results.push(null); job.kinds.push('persist' in x ? { value: x.persist } : null); effects.push({ ...effect(x), ref: `call ${n} ✓` }) })
      return { state: s, effects }
    }
    const { end, results, handle } = job
    s.job = null
    if (end.fail) return { state: s, effects: [...effects, { reply: { status: 'failed', error: 'asked to fail', results } }] }
    const reply = { reply: { status: 'ok', handle, results, ...(end.saved && { saved: true }) } }
    if (end.flush) reply.flush = true
    return { state: s, effects: [...effects, reply] }
  }
  return {
    initial: () => ({ values: [], restored: null, seen: 0, job: null }),
    step(state, event) {
      const s = copy(state)
      if (event.kind === 'restore') {
        if (s.restored) throw Error('restored twice')
        s.restored = { first: s.seen === 0, revision: event.revision, children: event.children, handles: event.changes.map(c => c.handle) }
        s.values = event.changes.map(c => c.value)
        return { state: s, effects: [] }
      }
      s.seen++
      if (event.kind === 'request') {
        if (s.job) return { state: s, effects: [{ reply: { status: 'overlap' } }] }
        if (event.op === 'show') return { state: s, effects: [{ reply: { status: 'ok', values: s.values, restored: s.restored, handle: event.handle } }] }
        if (event.op === 'see') return { state: s, effects: [{ reply: { status: 'ok', view: event.view === undefined ? null : event.view } }] }
        const v = event.op === 'got' ? { do: [{ persist: { got: event.value } }] } : event.value
        s.job = { steps: v.do || [], end: v.end || {}, handle: event.handle, i: 0, results: [], kinds: [], waiting: 0 }
        return next(s)
      }
      const n = Number(event.ref.split(' ')[1]), kind = s.job.kinds[n]
      if (event.ref !== `call ${n} ✓`) throw Error(`wrong ref ${event.ref}`)
      s.job.results[n] = event.value
      if (kind && event.value && Number.isInteger(event.value.revision)) s.values.push(kind.value)
      return --s.job.waiting > 0 ? { state: s, effects: [] } : next(s)
    }
  }
}
const ops = { operations: ['run', 'show', 'see'], internal: ['got'] }

// Places each item STEP after the last one, and stores where it landed.
const shelf = () => {
  const STEP = 10
  return {
    initial: () => ({ last: 0 }),
    step(state, event) {
      if (event.kind === 'restore') return { state: { last: event.changes.length ? event.changes.at(-1).value.at : 0 }, effects: [] }
      if (event.kind === 'request') {
        const at = state.last + STEP
        return { state: { last: at }, effects: [{ call: { target: 'self', op: 'persist', args: { change: { at } } }, ref: 'p' }] }
      }
      return { state, effects: [{ reply: { status: 'ok', at: state.last } }] }
    }
  }
}

module.exports = {
  tree: { manifest: { ...ops, needs: {}, creates: ['tree', 'counter', 'strokes', 'notes'] }, source: src(tree) },
  wired: { manifest: { ...ops, needs: { brain: 'think' }, creates: ['tree', 'counter'] }, source: src(tree) },
  outer: { manifest: { ...ops, needs: { inner: 'wired', tally: 'counter' }, creates: ['tree', 'counter'] }, source: src(tree) },
  pair: { manifest: { ...ops, needs: { one: 'counter', two: 'counter' }, creates: [] }, source: src(tree) },
  shelf: { manifest: { operations: ['add'], needs: {}, creates: [] }, source: src(shelf) },
  broken: { manifest: { operations: ['go'], needs: {}, creates: [] }, source: 'module.exports = { this is not javascript\n' },
  'bad-start': { manifest: { operations: ['go'], needs: {}, creates: [] }, source: `module.exports = { initial() { throw Error('no start') }, step(state) { return { state, effects: [] } } }\n` }
}
