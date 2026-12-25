'use strict'
// The supervisor's side of the pipe, from SPEC.md: the log's states, the canvas, sessions, views, patches,
// following, answers, retries, busy, unresolved. It outlives its connections, as the log does.
const { Differs, canon, nameOf, clone, LIMIT } = require('./base')
const bad = (rule, got) => { throw new Differs('the supervisor cannot accept this line: ' + rule, null, got) }

class Supervisor {
  constructor({ actor = 'human', plan } = {}) {
    this.actor = actor
    this.plan = plan || (() => 'ok')          // (request, how often it was seen) → ok busy error failed refused unresolved, or `slow`, `slow failed`, `slow refused`: a command runs first
    this.seen = new Map()                     // request id → times it was looked at
    this.n = 1                                // boot
    this.log = 'ab'.repeat(16)
    this.handles = new Map()
    this.ranks = new Map()
    this.acts = new Map()                     // n → {by, id, state index or null}
    this.byId = new Map()                     // request id → {n, key, answer}
    this.views = new Map()                    // delivery → {session, state}
    this.states = [{ name: this.hold({ value: { state: 'canvas' }, parts: [] }), act: 0, by: null, places: new Map(), put: {} }]
    this.session = null
  }
  hold(h) { const k = nameOf(h); if (!this.handles.has(k)) this.handles.set(k, { value: clone(h.value), parts: [...(h.parts || [])] }); return k }
  get now() { return this.states.length - 1 }
  connect() {
    this.session = { name: 's' + ++this.n, follows: false, installed: null, outstanding: null }
    return { session: this.session.name, actor: this.actor, log: this.log }
  }
  // the connection ends. If the supervisor ends with it, nobody can say later what came of its commands
  disconnect(alive) { this.session = null; if (!alive) for (const e of this.byId.values()) e.running = null }

  // everything that is there in a state, read from the state and not from any patch
  paper(index) {
    return [...this.states[index].places].filter(([, v]) => v.h).map(([place, v]) => ({ place, h: v.h, rank: this.ranks.get(place) })).sort((a, b) => a.rank - b.rank)
  }
  mine(index, after = 0) {
    const out = []
    for (let i = after + 1; i <= index; i++) if (this.states[i].by === this.actor) out.push(this.states[i].act)
    return out
  }
  view(base, id) {
    const s = this.session, state = this.now, delivery = ++this.n
    const from = base === null ? null : this.views.get(base).state
    const places = []
    for (const [p, rank] of [...this.ranks].sort((a, b) => a[1] - b[1])) {
      const h = (this.states[state].places.get(p) || { h: null }).h
      if (from === null ? h : h !== (this.states[from].places.get(p) || { h: null }).h) places.push([p, h, rank])
    }
    const handles = {}
    const add = h => { if (h in handles) return; handles[h] = clone(this.handles.get(h)); handles[h].parts.forEach(add) }
    places.forEach(p => p[1] && add(p[1]))
    this.views.set(delivery, { session: s.name, state })
    s.outstanding = delivery
    return { ...(id === undefined ? {} : { id }), view: delivery, session: s.name, core: 'canvas', state: this.states[state].name, base,
      places, mine: this.mine(state, from === null ? 0 : from), handles }
  }
  follow() {
    const s = this.session
    if (!s || !s.follows || s.outstanding !== null || s.installed === null) return []
    return this.views.get(s.installed).state === this.now ? [] : [this.view(s.installed)]
  }
  report(delivery) {
    const s = this.session
    if (s && s.outstanding === delivery) { s.installed = delivery; s.outstanding = null; return true }
    return false
  }

  // one line from Studio → the lines that go back
  line(o) {
    if (Buffer.byteLength(JSON.stringify(o)) + 1 > LIMIT) bad('a line is at most 4 MiB', Buffer.byteLength(JSON.stringify(o)))
    const s = this.session
    if (o.op === 'pong') return []
    if (o.op === 'installed') {
      const v = this.views.get(o.view)
      if (!v || o.session !== s.name || v.session !== s.name) bad('a view that is said to be installed was sent in this session', o)
      return this.report(o.view) ? (++this.n, this.follow()) : []
    }
    if (o.op === 'look') {
      if (o.session !== s.name || o.core !== 'canvas' || o.state !== undefined || o.follow !== true || typeof o.id !== 'string') bad('look', o)
      const k = this.count(o.id)
      if (this.plan(o, k) === 'busy') return [{ id: o.id, error: 'busy' }]
      s.follows = true
      return [this.view(null, o.id)]
    }
    if (o.op === 'act') return this.act(o)
    bad('an operation Studio may ask for', o)
  }
  count(id) { const k = this.seen.get(id) || 0; this.seen.set(id, k + 1); return k }
  act(o) {
    const v = this.views.get(o.delivery), sc = o.scene && o.scene.value
    if (typeof o.id !== 'string' || !o.id || [...o.id].length > 200) bad('id', o)
    if (o.by !== this.actor || o.core !== 'canvas') bad('by and core', o)
    if (!v || v.session !== o.session) bad('delivery is a prepared view of the session named', o)
    if (!Array.isArray(o.scene.parts) || o.scene.parts.length !== 1 || o.scene.parts[0] !== this.states[v.state].name) bad('the state of the delivery is the one part of the scene', o)
    if (canon(Object.keys(sc).sort()) !== '["pending","scene"]' || canon(Object.keys(sc.scene).sort()) !== '["brush","view"]') bad('the form of a scene', o)
    if (!Array.isArray(sc.pending) || new Set(sc.pending).size !== sc.pending.length || sc.pending.includes(o.id)) bad('pending names requests, none twice, and not this one', o)
    if (!o.made || o.made.value === undefined) bad('made', o)
    const key = canon({ session: o.session, delivery: o.delivery, by: o.by, core: o.core, scene: o.scene, made: { value: o.made.value, parts: o.made.parts || [] } })
    const plan = this.plan(o, this.count(o.id)), old = this.byId.get(o.id)
    if (plan === 'busy') return [{ id: o.id, error: 'busy' }]
    if (old) { if (old.key !== key) bad('a retry is the same in everything', o); return [clone(old.answer)] }
    if (plan === 'error') return [{ id: o.id, error: 'the disk is full' }]
    if (o.session === (this.session && this.session.name)) this.report(o.delivery)
    const n = ++this.n
    this.acts.set(n, { by: o.by, id: o.id })
    let answer
    if (plan.startsWith('slow')) {           // the command is started. Its answer comes when it ends
      this.byId.set(o.id, { n, key, answer: { id: o.id, act: n, unresolved: ++this.n }, request: o, running: plan.slice(5) || 'ok', asked: this.session.name })
      return this.follow()
    }
    if (plan === 'failed') answer = { id: o.id, act: n, failed: 'the core threw' }
    else if (plan === 'refused') answer = { id: o.id, act: n, done: { refused: 'it makes no sense' }, state: null }
    else if (plan === 'unresolved') answer = { id: o.id, act: n, unresolved: ++this.n }
    else answer = { id: o.id, act: n, ...this.run(n, o.by, o.made) }
    this.byId.set(o.id, { n, key, answer, request: o })
    this.n += 3
    return [clone(answer), ...this.follow()]
  }
  running() { return [...this.byId].filter(([, e]) => e.running).map(([id]) => id) }
  // a command ends, and with it the action → the lines Studio gets: the answer if it was asked for on this connection, then a view
  end(id) {
    const e = this.byId.get(id), how = e.running
    e.running = null
    e.answer = { id, act: e.n, ...(how === 'failed' ? { failed: 'the command was no use' } : how === 'refused' ? { done: { refused: 'it was denied' }, state: null } : this.run(e.n, this.actor, e.request.made)) }
    this.n += 3
    return [...(this.session && this.session.name === e.asked ? [clone(e.answer)] : []), ...this.follow()]
  }
  // somebody else, on another connection. → [what came of it, the lines Studio gets]
  other(by, value, parts = []) {
    const n = ++this.n
    this.acts.set(n, { by })
    const r = this.run(n, by, { value, parts })
    this.n += 3
    return [{ act: n, ...r }, this.follow()]
  }

  // canvas.star
  run(n, by, made) {
    const v = made.value, now = this.states[this.now].places, at = p => now.get(p) || { h: null, act: 0 }
    const no = why => ({ done: { refused: why }, state: null })
    const lost = (why, there) => {
      const m = this.hold({ value: v, parts: made.parts || [] })
      const h = this.hold({ value: { lost: why, by }, parts: [m, ...new Set(there.map(p => at(p).h).filter(x => x && x !== m))] })
      return { done: { lost: why }, state: this.put(n, by, { ['lost/#' + n]: { h, act: n } }) }
    }
    if (v.points) {
      const ok = Array.isArray(v.points) && v.points.length > 1 && v.points.every(p => Array.isArray(p) && p.length === 2 && p.every(Number.isFinite)) && /^#[0-9a-fA-F]{6}$/.test(v.color) && v.size > 0
      if (!ok || Object.keys(v).length !== 3) return no('not a mark')
      return { done: { landed: '*' }, state: this.put(n, by, { ['#' + n]: { h: this.hold({ value: v, parts: [] }), act: n } }) }
    }
    if (v.erase || v.combine) {
      const l = v.erase || v.combine
      if (l.some((p, i) => at(p).h !== made.parts[i])) return lost('it is not there any more', l)
      const put = {}
      for (const p of l) put[p] = { h: null, act: n }
      if (v.combine) put['#' + n] = { h: this.hold({ value: { as: v.as, of: l }, parts: made.parts }), act: n }
      return { done: v.erase ? { erased: l } : { landed: '*' }, state: this.put(n, by, put) }
    }
    if ('undo' in v) {
      const s = this.states.find((x, i) => i && x.act === v.undo && x.by === by)
      if (!s) return no('there is no such act of yours')
      const l = Object.keys(s.put)
      if (l.some(p => at(p).h !== s.put[p][1].h || at(p).act !== s.put[p][1].act)) return lost('it was changed since', l)
      const put = {}
      for (const p of l) put[p] = s.put[p][0]
      return { done: { undone: v.undo }, state: this.put(n, by, put) }
    }
    return no('it is nothing')
  }
  put(n, by, to) {
    const before = this.states[this.now], places = new Map(before.places), put = {}, parts = [before.name], value = {}
    const part = h => { if (h === null) return null; let i = parts.indexOf(h); if (i < 0) i = parts.push(h) - 1; return i }
    for (const p of Object.keys(to).sort()) {
      const was = before.places.get(p) || { h: null, act: 0 }
      put[p] = [was, to[p]]
      value[p] = [[part(was.h), was.act], [part(to[p].h), to[p].act]]
      places.set(p, to[p])
      if (!this.ranks.has(p)) this.ranks.set(p, this.ranks.size)
    }
    const name = this.hold({ value: { act: n, by, put: value }, parts })
    this.states.push({ name, act: n, by, places, put })
    return name
  }
}
module.exports = { Supervisor }
