'use strict'
// Our own reader of a Skai 3 log, written from SPEC.md. It shares nothing with the system.
// read() parses the file. audit() follows every crossing of every action and says what the log means.
const { createHash } = require('node:crypto')
const rules = require('./rules.js')

const sha = b => createHash('sha256').update(b).digest('hex')
const canonical = v => Array.isArray(v) ? `[${v.map(canonical)}]` : v && typeof v === 'object'
  ? `{${Object.keys(v).sort().map(k => JSON.stringify(k) + ':' + canonical(v[k]))}}` : JSON.stringify(v)
const hash = (value, parts = []) => 'h/' + sha(canonical({ parts, value }))
const NOTHING = hash(null)
const OP = Object.fromEntries(['look', 'read', 'change', 'put', 'authority'].map(k => [k, hash({ supervisor: k })]))
const actorHandle = name => hash({ actor: name })
const firstState = core => hash({ state: core })
const HEADER = 'skai3-log-v1\n'
const same = (a, b) => canonical(a) === canonical(b)
const points = s => [...s].length
const short = (v, n = 300) => { const s = typeof v === 'string' ? v : JSON.stringify(v) ?? 'undefined'; return s.length > n ? s.slice(0, n) + '…' : s }
const need = (ok, why) => { if (!ok) throw Error('log: ' + (typeof why === 'function' ? why() : why)) }
const isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v)
const only = (o, must, may = []) => isObject(o) && must.every(k => k in o) && Object.keys(o).every(k => must.includes(k) || may.includes(k))
const isInt = n => Number.isSafeInteger(n)

// The file as the spec describes it, each hash worked out again. A torn last line is returned apart.
function read(bytes) {
  bytes = Buffer.from(bytes)
  const end = bytes.lastIndexOf(10) + 1, torn = bytes.subarray(end)
  const lines = []; for (let i = 0, j; i < end; i = j + 1) { j = bytes.indexOf(10, i); lines.push(bytes.subarray(i, j)) }
  const log = { torn, entries: [], handles: new Map(), crossings: [], lines: lines.map(String) }
  if (!lines.length) return log
  need(lines[0].equals(Buffer.from(HEADER.trimEnd())), () => `the first line is ${short(String(lines[0]))}`)
  lines.slice(1).forEach((line, i) => {
    const at = `line ${i + 2}`
    need(line[64] === 32, `${at}: "<sha256> <body>"`)
    const body = line.subarray(65), text = body.toString('utf8')
    need(line.subarray(0, 64).toString() === sha(body), `${at}: checksum`)
    const e = JSON.parse(text)
    need(Buffer.from(canonical(e)).equals(body), () => `${at}: the body is not canonical JSON: ${short(text)}`)
    need(only(e, ['seq', 'handles', 'crossings']), `${at}: fields ${Object.keys(e)}`)
    need(e.seq === i + 1, `${at}: seq ${e.seq}`)
    need(Array.isArray(e.handles) && Array.isArray(e.crossings) && e.crossings.length, `${at}: handles and crossings are lists`)
    const fresh = new Set()
    for (const h of e.handles) {
      need(only(h, ['value', 'parts']) && Array.isArray(h.parts), () => `${at}: a handle is {"value","parts"}: ${short(h)}`)
      const name = hash(h.value, h.parts)
      need(!log.handles.has(name), () => `${at}: ${short(h)} was recorded before`)
      for (const p of h.parts) need(log.handles.has(p), () => `${at}: part ${p} of ${short(h)} was not recorded earlier`)
      log.handles.set(name, h); fresh.add(name)
    }
    const used = new Set(); const use = n => { if (!used.has(n)) { used.add(n); log.handles.get(n)?.parts.forEach(p => fresh.has(p) && use(p)) } }
    for (const c of e.crossings) {
      need(c.n === log.crossings.length + 1, () => `${at}: n should be ${log.crossings.length + 1}: ${short(c)}`)
      const form = 'of' in c ? only(c, ['n', 'of', 'z']) : 'z' in c ? only(c, ['n', 'f', 'x', 'z'], ['after', 'id']) : only(c, ['n', 'f', 'x', 'after'])
      need(form, () => `${at}: none of the three forms of a crossing: ${short(c)}`)
      for (const k of ['f', 'x', 'z']) if (k in c) { need(log.handles.has(c[k]), () => `${at}: crossing ${c.n}: its ${k} ${c[k]} is not in full in the log`); use(c[k]) }
      log.crossings.push(c)
    }
    for (const h of fresh) need(used.has(h), () => `${at}: records a handle nothing in it uses: ${short(log.handles.get(h))}`)
    log.entries.push({ ...e, bytes: line.length + 1 })
  })
  return log
}

// What a state holds: its own chain, folded here. places: name -> [handle or null, act].
function fold(log, state) {
  const chain = []; let h = state
  for (;;) { const s = log.handles.get(h); need(s, () => `state ${h} is not in the log`); if ('state' in s.value) { var core = s.value.state; break } chain.push([h, s]); h = s.parts[0] }
  const places = new Map(), order = [], acts = []
  for (const [name, s] of chain.reverse()) {
    acts.push({ n: s.value.act, by: s.value.by, state: name })
    for (const p of Object.keys(s.value.put).sort()) {
      const [i, act] = s.value.put[p][1]
      places.set(p, [i === null ? null : s.parts[i], act])
      if (i !== null && !order.includes(p)) order.push(p)
    }
  }
  return { core, places, acts, order }
}
const shownPlaces = f => f.order.filter(p => f.places.get(p)[0] !== null).map(p => [p, f.places.get(p)[0]])

function stateHandle(prev, n, by, changes) {
  const parts = [prev], at = h => { if (h === null) return null; let i = parts.indexOf(h); if (i < 0) i = parts.push(h) - 1; return i }
  const put = {}
  for (const p of Object.keys(changes).sort()) put[p] = changes[p].map(([h, act]) => [at(h), act])
  return { value: { act: n, by, put }, parts }
}

// Follows the whole log. Throws at the first thing that is not as the spec says.
function audit(bytes, { canvas = true } = {}) {
  const log = Buffer.isBuffer(bytes) || typeof bytes === 'string' ? read(bytes) : bytes
  const H = n => log.handles.get(n)
  const cores = new Map(), stateCore = new Map(), shown = new Map(), tail = new Map(), started = new Map()
  const answers = new Map(), actions = [], byN = new Map()
  const core = name => { if (!cores.has(name)) { const first = firstState(name); cores.set(name, { name, now: first, places: new Map(), acts: new Map() }); stateCore.set(first, name) } return cores.get(name) }
  const seen = by => { if (!shown.has(by)) shown.set(by, new Set()); return shown.get(by) }
  const where = (c, why) => `crossing ${c.n}: ${why}`
  const coreOf = state => { if (stateCore.has(state)) return stateCore.get(state); const v = H(state)?.value; if (isObject(v) && only(v, ['state'])) { core(v.state); return stateCore.get(state) } }

  function finish(a, result) { a.ended = true; a.expect = null; a.result = result; answers.set(a.id, result) }
  function fromCore(a, c) {
    const z = H(c.z), v = z.value, bad = why => need(false, where(c, `${why}: ${short(z)}`))
    if (!isObject(v)) bad('a core cannot have made this')
    if ('failed' in v) { if (!only(v, ['failed'], ['returned']) || typeof v.failed !== 'string' || z.parts.length) bad('not the form of a failure'); return finish(a, { act: a.n, failed: v.failed }) }
    if ('ask' in v) {
      if (!only(v, ['ask']) || typeof v.ask !== 'string' || z.parts.length !== 2) bad('not the form of an ask')
      a.asks++; a.expect = { ask: v.ask, memory: z.parts[0], request: z.parts[1] }; return
    }
    if (!only(v, ['done'], ['put'])) bad('not a form a core may return')
    const put = v.put ?? {}
    if (!isObject(put)) bad('put is not places')
    const ok = i => i === null || (isInt(i) && i >= 0 && i < z.parts.length)
    for (const held of Object.values(put)) if (!(Array.isArray(held) ? held.length === 2 && ok(held[0]) && isInt(held[1]) : ok(held))) bad('puts something that is not in its parts')
    a.out = c.z; a.done = v.done; a.put = put
    if (Object.keys(put).length) a.expect = { put: true }; else { a.changes = {}; finish(a, { act: a.n, done: v.done, state: null, frame: a.frame }) }
  }
  function step(a, memory, f, x, z) { a.expect = { step: hash('step', [memory, f, x, z]) } }

  function putRules(a) {
    const co = core(a.core), must = [], may = [], last = new Map(), changes = {}
    for (const r of a.reads) { const { value, parts } = H(r); for (const p in value) last.set(p, [value[p][0] === null ? null : parts[value[p][0]], value[p][1]]) }
    for (const [p, [h, act]] of last) { const now = co.places.get(p) ?? [null, 0]; if (now[0] !== h) must.push(`${p} changed`); else if (now[1] !== act) may.push(`${p} was left by another act`) }
    const out = H(a.out)
    for (const [raw, held] of Object.entries(a.put)) {
      const name = raw.replaceAll('*', '#' + a.n), known = co.places.has(name)
      if (points(raw) < 1 || points(raw) > 100) must.push('length of a name')
      if (!known && raw.includes('#')) (raw.includes('*') ? may : must).push('# in a new name')
      if (known && raw.includes('#') && !co.places.get(name).filled) may.push('was never filled')
      if (name in changes) must.push('two names come out the same')
      const [i, act] = Array.isArray(held) ? held : [held, a.n]
      if (act < 0 || act > a.n) must.push('no such act')
      const was = co.places.get(name) ?? [null, 0]
      changes[name] = [[was[0], was[1]], [i === null ? null : out.parts[i], act]]
    }
    return { must, may, changes }
  }

  for (const e of log.entries) {
    let a = null
    e.crossings.forEach((c, k) => {
      if ('of' in c) {
        need(k === 0, where(c, 'what came out of a command begins an entry'))
        a = started.get(c.of); need(a, where(c, 'there is no such started crossing, or it already has an output'))
        started.delete(c.of)
        const s = log.crossings[c.of - 1], z = H(c.z), v = z.value
        need(!z.parts.length && isObject(v) && ('unrun' in v ? only(v, ['unrun']) && typeof v.unrun === 'string' : only(v, ['exit', 'output', 'stderr']) && isInt(v.exit) && typeof v.stderr === 'string'), () => where(c, `not what a command gives: ${short(z)}`))
        a.commands.push({ n: c.of, f: s.f, x: s.x, z: c.z })
        step(a, a.memory, s.f, s.x, c.z); tail.set(c.of, a); return
      }
      const f = H(c.f), x = H(c.x)
      if (!('after' in c)) {
        need(k === 0, where(c, 'an entry is one action'))
        if (!('id' in c)) {
          need(c.f === OP.look, () => where(c, `only a look has neither "id" nor "after": ${short(f)}`))
          need(only(x.value, ['to']) && typeof x.value.to === 'string' && x.parts.length === 1 && c.z === x.parts[0], () => where(c, `a look: ${short(x)}`))
          need(coreOf(c.z) !== undefined, where(c, 'what was shown is not a state'))
          seen(x.value.to).add(c.z); a = { look: true, ended: true }; return
        }
        need(only(f.value, ['actor']) && !f.parts.length, () => where(c, `an act is made by an actor: ${short(f)}`))
        need(typeof c.id === 'string' && !answers.has(c.id), where(c, `the id ${c.id} is used twice`))
        const by = f.value.actor, frameCore = coreOf(c.x)
        need(frameCore !== undefined && seen(by).has(c.x), where(c, `${by} was never shown the frame ${c.x}`))
        a = { n: c.n, id: c.id, by, core: frameCore, frame: c.x, made: c.z, f: c.f, reads: [], asks: 0, commands: [], steps: 0, crossings: [c] }
        actions.push(a); byN.set(c.n, a); tail.set(c.n, a); step(a, NOTHING, c.f, c.x, c.z); return
      }
      const owner = tail.get(c.after)
      need(owner && (!a || a === owner), where(c, `does not follow from ${c.after}`))
      need(k > 0, where(c, 'only an act, a look or the output of a command begins an entry'))
      a = owner; tail.delete(c.after); a.crossings.push(c)
      need(!('id' in c), where(c, 'only an act has an id')); need(a.expect, where(c, 'the action had ended'))
      const w = a.expect, now = core(a.core).now
      if (w.step) {
        need(only(f.value, ['core', 'source']) && f.value.core === a.core && !f.parts.length, () => where(c, `the core ${a.core} should act: ${short(f)}`))
        need(!a.coreHandle || a.coreHandle === c.f, where(c, 'another core went on')); a.coreHandle = c.f
        need(c.x === w.step, () => where(c, `the step is of something else: ${short(x)}`))
        a.steps++; tail.set(c.n, a); return fromCore(a, c)
      }
      if (w.put) {
        need(c.f === OP.put, () => where(c, `a put should follow: ${short(f)}`))
        need(same(x, { value: { act: a.n, by: a.by }, parts: [now, a.out, ...a.reads] }), () => where(c, `the input of put: ${short(x)}, expected state ${now}, ${a.out} and ${a.reads}`))
        const { must, may, changes } = putRules(a), z = H(c.z)
        if (isObject(z.value) && 'failed' in z.value) {
          need(only(z.value, ['failed']) && !z.parts.length, () => where(c, `a failure: ${short(z)}`))
          need(must.length || may.length, where(c, 'this put has no reason to fail'))
          return finish(a, { act: a.n, failed: z.value.failed })
        }
        need(!must.length, where(c, `this put should have failed: ${must}`))
        const next = stateHandle(now, a.n, a.by, changes)
        need(c.z === hash(next.value, next.parts), () => where(c, `the next state is ${short(z, 900)}\n  expected ${short(next, 900)}`))
        const co = core(a.core); a.before = new Map(co.places)
        for (const p in changes) { const v = [...changes[p][1]]; v.filled = v[0] !== null || !!co.places.get(p)?.filled; co.places.set(p, v) }
        co.now = c.z; stateCore.set(c.z, a.core); co.acts.set(a.n, { by: a.by, state: c.z, changes }); a.changes = changes
        const knew = seen(a.by).has(now); if (knew) seen(a.by).add(c.z)
        a.knew = knew
        return finish(a, { act: a.n, done: a.done, state: c.z, frame: knew ? c.z : a.frame })
      }
      // An answer to an ask.
      const { value: q, parts: qp } = H(w.request), kind = Object.keys(OP).find(k => OP[k] === c.f)
      a.memory = w.memory
      if (a.asks > 100) {
        need(kind === 'authority' && 'failed' in H(c.z).value, where(c, 'the 101st ask is answered by authority, with failed'))
      }
      if (kind === 'authority') {
        need(same(x, { value: { actor: a.by, asked: w.ask }, parts: [w.request] }), () => where(c, `the input of authority: ${short(x)}`))
        const z = H(c.z)
        if ('failed' in z.value) { need(a.asks > 100 && only(z.value, ['failed']) && !z.parts.length, where(c, 'authority failed too early')); return finish(a, { act: a.n, failed: z.value.failed }) }
        need(only(z.value, ['denied']) && typeof z.value.denied === 'string' && !z.parts.length, () => where(c, `a denial: ${short(z)}`))
        const names = w.ask === 'read' && only(q, ['read']) && !qp.length && Array.isArray(q.read) && q.read.length && q.read.every(p => typeof p === 'string' && p && points(p) <= 100) && new Set(q.read).size === q.read.length
        need(!names, where(c, 'a proper read was denied'))
        need(!(w.ask === 'change' && only(q, ['change']) && isInt(q.change) && q.change > 0 && !qp.length), where(c, 'a proper change was denied'))
        a.denied = true
      } else if (kind === 'read' || kind === 'change') {
        need(w.ask === kind, where(c, `${w.ask} was asked, not ${kind}`))
        need(same(x, { value: 'now', parts: [now, w.request] }), () => where(c, `the input of ${kind}: ${short(x)}, expected state ${now} and request ${w.request}`))
        if (kind === 'read') {
          need(Array.isArray(q?.read), () => where(c, `a read of ${short(q)}`))
          const value = {}, parts = []
          for (const p of [...q.read].sort()) { const [h, act] = core(a.core).places.get(p) ?? [null, 0]; if (h !== null && !parts.includes(h)) parts.push(h); value[p] = [h === null ? null : parts.indexOf(h), act] }
          need(c.z === hash(value, parts), () => where(c, `read gave ${short(H(c.z))}, expected ${short({ value, parts })}`))
          a.reads.push(c.z)
        } else {
          const want = core(a.core).acts.get(q?.change)?.state ?? NOTHING
          need(c.z === want, () => where(c, `change of ${short(q)} gave ${short(H(c.z))}, expected ${short(H(want) ?? want)}`))
        }
      } else {
        need(only(f.value, ['command', 'name']) && f.value.name === w.ask && Array.isArray(f.value.command) && !f.parts.length, () => where(c, `asked for ${w.ask}, but this acted: ${short(f)}`))
        need(c.x === w.request && !('z' in c), where(c, 'a command is given the request, and is started before it is run'))
        need(k === e.crossings.length - 1, where(c, 'a started command ends its entry'))
        started.set(c.n, a); a.open = c.n; a.expect = { command: c.n }; return
      }
      step(a, a.memory, c.f, c.x, c.z); tail.set(c.n, a)
    })
    need(a.ended || started.get(a.expect?.command) === a, `entry ${e.seq} has only a part of an action`)
    if (a.ended && !a.look && a.core === 'canvas' && canvas) judge(a)
  }
  // Every act on the canvas, against our own version of its rules.
  function judge(a) {
    const co = core('canvas'), before = a.changes && Object.keys(a.changes).length ? a.before : co.places
    const want = rules.canvas({ places: before, acts: co.acts, n: a.n, by: a.by, made: H(a.made), madeHandle: a.made, self: a.n })
    need(!('failed' in a.result), () => `act ${a.n}: the canvas failed: ${a.result.failed}, made ${short(H(a.made))}`)
    const wrong = rules.differs(want, a.done, a.changes, H)
    need(!wrong, () => `act ${a.n} by ${a.by} made ${short(H(a.made))}: ${wrong}`)
  }
  const open = [...started.keys()].sort((a, b) => a - b)
  for (const [n, a] of started) answers.set(a.id, { act: a.n, unresolved: n })
  for (const id of answers.keys()) answers.get(id)
  return { log, cores, stateCore, shown, answers, actions, byN, open, H, fold: s => fold(log, s) }
}

// The index, worked out here.
function index(log) {
  const out = new Map()
  for (const c of log.crossings) {
    if ('of' in c) { const s = log.crossings[c.of - 1]; out.get(s.f + s.x).observed.find(o => o.n === c.of).z = c.z; continue }
    if (!out.has(c.f + c.x)) out.set(c.f + c.x, { f: c.f, x: c.x, observed: [] })
    out.get(c.f + c.x).observed.push({ n: c.n, z: c.z ?? null })
  }
  return [...out.values()]
}

const line = body => { const b = canonical(body); return `${sha(Buffer.from(b))} ${b}\n` }

// A log taken apart, to be put together again with something altered and every checksum right.
class Forge {
  constructor(bytes) { const log = read(bytes); this.handles = new Map([...log.handles].map(([k, h]) => [k, structuredClone(h)])); this.entries = log.entries.map(e => e.crossings.map(c => ({ ...c }))) }
  get crossings() { return this.entries.flat() }
  at(n) { return this.crossings[n - 1] }
  H(n) { return this.handles.get(n) }
  add(value, parts = []) { const n = hash(value, parts); this.handles.set(n, { value, parts }); return n }
  // This handle becomes another one, everywhere: in parts and crossings after it too.
  replace(old, value, parts, from = 1) {
    const map = new Map([[old, this.add(value, parts)]])
    for (const [name, h] of [...this.handles]) if (name !== old && h.parts.some(p => map.has(p))) map.set(name, this.add(h.value, h.parts.map(p => map.get(p) ?? p)))
    for (const c of this.crossings) if (c.n >= from) for (const k of ['f', 'x', 'z']) if (map.has(c[k])) c[k] = map.get(c[k])
    return map
  }
  bytes() {
    const done = new Set(); let out = HEADER
    this.entries.forEach((crossings, i) => {
      const handles = [], put = n => { if (done.has(n)) return; done.add(n); const h = this.handles.get(n); h.parts.forEach(put); handles.push(h) }
      for (const c of crossings) for (const k of ['f', 'x', 'z']) if (k in c) put(c[k])
      out += line({ seq: i + 1, handles, crossings })
    })
    return Buffer.from(out)
  }
}

module.exports = { canonical, hash, sha, read, fold, audit, index, line, Forge, shownPlaces, stateHandle, same, short, only, isObject, NOTHING, OP, HEADER, actorHandle, firstState }
