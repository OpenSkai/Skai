'use strict'
// Programs the shipped ones do not resemble. Installed into temporary directories.
const src = f => `'use strict'\nmodule.exports = (${f.toString()})()\n`

// Structured state, opaque changes of any JSON type, and a full view of what the runner delivered.
const ledger = () => {
  const copy = v => JSON.parse(JSON.stringify(v))
  const fold = (s, handle, value) => {
    s.revision++; s.changes.push({ handle, value })
    if (value && value.set) s.entries[value.set] = { to: value.to, at: s.revision }
    if (value && value.drop) delete s.entries[value.drop]
  }
  return {
    initial: () => ({ revision: 0, entries: {}, changes: [], events: [], restored: null, job: null, turn: 0 }),
    step(state, event) {
      const s = copy(state)
      s.events.push(event.kind)
      if (event.kind === 'restore') {
        s.restored = event.revision
        for (const c of event.changes) fold(s, c.handle, c.value)
        return { state: s, effects: [] }
      }
      if (event.kind === 'request') {
        const v = event.value
        if (s.job) return { state: s, effects: [{ reply: { status: 'overlap' } }] }
        if (event.op === 'show') return { state: s, effects: [{ reply: { status: 'ok', handle: event.handle, revision: s.revision, entries: s.entries, changes: s.changes, events: s.events, restored: s.restored } }] }
        if (event.op === 'hidden') return { state: s, effects: [{ reply: { status: 'reached' } }] }
        const change = event.op === 'put' || event.op === 'keep' ? { set: v.key, to: v.to } : event.op === 'drop' ? { drop: v.key } : v.v
        s.job = { op: event.op, handle: event.handle, change, ref: `any string/${++s.turn} ✓`, stage: 'persist' }
        return { state: s, effects: [{ call: { target: 'storage', op: 'persist', args: { base: s.revision, change } }, ref: s.job.ref }] }
      }
      const job = s.job
      if (event.ref !== job.ref) throw Error(`wrong ref ${event.ref}`)
      if (job.stage === 'persist') {
        if (event.value.status !== 'accepted') { s.job = null; return { state: s, effects: [{ reply: event.value }] } }
        fold(s, job.handle, job.change)
        job.revision = event.value.revision
        if (job.op === 'keep') {
          job.stage = 'flush'; job.ref = 'flush me'
          return { state: s, effects: [{ call: { op: 'flush' }, ref: job.ref }] }
        }
      } else if (event.value.status !== 'flushed') throw Error('not flushed')
      s.job = null
      return { state: s, effects: [{ reply: { status: 'ok', revision: job.revision, handle: job.handle, saved: true } }] }
    }
  }
}

// Breaks one rule per operation. State stays small so a failure cannot hide in it.
const rogue = () => {
  const persist = (base, change, ref) => ({ call: { target: 'storage', op: 'persist', args: { base, change } }, ref })
  return {
    initial: () => ({ revision: 0, op: null, seen: [] }),
    step(state, event) {
      if (event.kind === 'restore') return { state: { ...state, revision: event.revision }, effects: [] }
      if (event.kind === 'request') {
        const s = { ...state, op: event.op, seen: [] }
        const r = state.revision
        switch (event.op) {
          case 'echo': return { state: s, effects: [{ reply: { status: 'ok', echo: event.value } }] }
          case 'throw': throw Error('rogue threw on purpose')
          case 'silent': return { state: s, effects: [] }
          case 'twice': return { state: s, effects: [{ reply: { status: 'first' } }, { reply: { status: 'second' } }] }
          case 'late-second': return { state: s, effects: [{ reply: { status: 'first' } }, { call: { op: 'flush' }, ref: 'x' }] }
          case 'stale': return { state: s, effects: [persist(r - 1, 'stale', 'x')] }
          case 'future': return { state: s, effects: [persist(r + 1, 'future', 'x')] }
          case 'pair': return { state: s, effects: [persist(r, 'pair 1', 'a'), persist(r + 1, 'pair 2', 'b')] }
          case 'odd-storage': return { state: s, effects: [{ call: { target: 'storage', op: 'erase', args: {} }, ref: 'x' }] }
          default: return { state: s, effects: [persist(r, { by: event.op }, 'x')] }
        }
      }
      const s = { ...state, seen: [...state.seen, event.value] }
      if (event.value.status === 'accepted') s.revision = event.value.revision
      if (s.op === 'late-second') return { state: s, effects: [{ reply: { status: 'second' } }] }
      if (s.op === 'persist-throw') throw Error('rogue threw after persisting')
      if (s.op === 'persist-silent') return { state: s, effects: [] }
      if (s.op === 'persist-twice' && s.seen.length === 1) return { state: s, effects: [persist(s.revision, 'second', 'y')] }
      if (s.op === 'pair' && s.seen.length === 1) return { state: s, effects: [] }
      return { state: s, effects: [{ reply: { status: 'done', seen: s.seen } }] }
    }
  }
}

// Forwards whatever call the request describes and reports the answer.
const reach = () => ({
  initial: () => ({}),
  step(state, event) {
    if (event.kind === 'restore') return { state, effects: [] }
    if (event.kind === 'request') return { state, effects: [{ call: event.value, ref: 'out' }] }
    return { state, effects: [{ reply: { status: 'saw', result: event.value } }] }
  }
})

module.exports = {
  ledger: { manifest: { version: 7, operations: ['put', 'drop', 'raw', 'keep', 'show'], needs: ['storage'] }, source: src(ledger) },
  rogue: { manifest: { operations: ['echo', 'ok', 'throw', 'silent', 'twice', 'late-second', 'stale', 'future', 'pair', 'odd-storage', 'persist-throw', 'persist-silent', 'persist-twice'], needs: ['storage'] }, source: src(rogue) },
  'reach-none': { manifest: { operations: ['call'], needs: [] }, source: src(reach) },
  'reach-storage': { manifest: { operations: ['call'], needs: ['storage'] }, source: src(reach) },
  'reach-think': { manifest: { operations: ['call'], needs: ['storage', 'think'] }, source: src(reach) },
  broken: { manifest: { operations: ['go'], needs: [] }, source: 'module.exports = { this is not javascript\n' },
  'bad-start': { manifest: { operations: ['go'], needs: [] }, source: `module.exports = { initial() { throw Error('no start') }, step(state) { return { state, effects: [] } } }\n` }
}
