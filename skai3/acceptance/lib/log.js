'use strict'
// Our own reader of a Skai 3 log, version 2, written from SPEC.md. It shares nothing with the system.
// read() parses the file. audit() follows every crossing and says what the log means. expected() works out a view.
const { createHash } = require('node:crypto')
const rules = require('./rules.js')

const sha = b => createHash('sha256').update(b).digest('hex')
const canonical = v => Array.isArray(v) ? `[${v.map(canonical)}]` : v && typeof v === 'object'
  ? `{${Object.keys(v).sort().map(k => JSON.stringify(k) + ':' + canonical(v[k]))}}` : JSON.stringify(v)
const hash = (value, parts = []) => 'h/' + sha(canonical({ parts, value }))
const NOTHING = hash(null)
const OPS = ['look', 'read', 'seen', 'change', 'put', 'authority', 'session', 'boot', 'watch', 'terminate']
const OP = Object.fromEntries(OPS.map(k => [k, hash({ supervisor: k })]))
const opOf = new Map(OPS.map(k => [OP[k], k]))
const actorHandle = name => hash({ actor: name })
const firstState = core => hash({ state: core })
const HEADER = 'skai3-log-v2\n'
const same = (a, b) => canonical(a) === canonical(b)
const points = s => [...s].length
const short = (v, n = 300) => { const s = typeof v === 'string' ? v : JSON.stringify(v) ?? 'undefined'; return s.length > n ? s.slice(0, n) + '…' : s }
const need = (ok, why) => { if (!ok) throw Error('log: ' + (typeof why === 'function' ? why() : why)) }
const isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v)
const only = (o, must, may = []) => isObject(o) && must.every(k => Object.hasOwn(o, k)) && Object.keys(o).every(k => must.includes(k) || may.includes(k))
const isInt = n => Number.isSafeInteger(n)
const isText = (v, max) => typeof v === 'string' && points(v) >= 1 && points(v) <= max
const repeats = l => new Set(l).size !== l.length

// The file as the spec describes it, each hash worked out again. A torn last line is returned apart.
function read(bytes) {
  bytes = Buffer.from(bytes)
  const end = bytes.lastIndexOf(10) + 1, torn = bytes.subarray(end)
  const lines = []; for (let i = 0, j; i < end; i = j + 1) { j = bytes.indexOf(10, i); lines.push(bytes.subarray(i, j)) }
  const log = { torn, entries: [], handles: new Map(), crossings: [], folds: new Map() }
  if (!lines.length) return log
  need(lines[0].equals(Buffer.from(HEADER.trimEnd())), () => `the first line is ${short(String(lines[0]))}`)
  let offset = lines[0].length + 1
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
      const form = 'of' in c ? only(c, ['n', 'of', 'z']) : 'z' in c ? only(c, ['n', 'f', 'x', 'z'], ['after', 'id', 'session', 'delivery', 'base']) : only(c, ['n', 'f', 'x'], ['after', 'session'])
      need(form, () => `${at}: none of the three forms of a crossing: ${short(c)}`)
      for (const k of ['f', 'x', 'z']) if (k in c) { need(log.handles.has(c[k]), () => `${at}: crossing ${c.n}: its ${k} ${c[k]} is not in full in the log`); use(c[k]) }
      log.crossings.push(c)
    }
    for (const h of fresh) need(used.has(h), () => `${at}: records a handle nothing in it uses: ${short(log.handles.get(h))}`)
    log.entries.push({ ...e, at: offset, bytes: line.length + 1 }); offset += line.length + 1
  })
  return log
}

// What a state holds: its own chain, folded here.
// places: name -> [handle or null, act]. order: names by rank, as they were first ever filled.
function fold(log, state) {
  const known = log.folds ??= new Map(); if (known.has(state)) return known.get(state)
  const chain = []; let h = state, f
  for (;;) {
    if (known.has(h)) { const k = known.get(h); f = { core: k.core, places: new Map(k.places), acts: [...k.acts], order: [...k.order], rank: new Map(k.rank) }; break }
    const s = log.handles.get(h); need(s, () => `state ${h} is not in the log`)
    if (only(s.value, ['state'])) { f = { core: s.value.state, places: new Map(), acts: [], order: [], rank: new Map() }; break }
    need(only(s.value, ['act', 'by', 'put']), () => `not a state: ${short(s)}`); chain.push([h, s]); h = s.parts[0]
  }
  for (const [name, s] of chain.reverse()) {
    f.acts.push({ n: s.value.act, by: s.value.by, state: name })
    for (const p of Object.keys(s.value.put).sort()) {
      const [i, act] = s.value.put[p][1]
      f.places.set(p, [i === null ? null : s.parts[i], act])
      if (i !== null && !f.rank.has(p)) f.rank.set(p, f.order.push(p) - 1)
    }
  }
  known.set(state, f); return f
}
const holds = (f, p) => f.places.get(p) ?? [null, 0]
const shownPlaces = f => f.order.filter(p => f.places.get(p)[0] !== null).map(p => [p, f.places.get(p)[0], f.rank.get(p)])

function stateHandle(prev, n, by, changes) {
  const parts = [prev], at = h => { if (h === null) return null; let i = parts.indexOf(h); if (i < 0) i = parts.push(h) - 1; return i }
  const put = {}
  for (const p of Object.keys(changes).sort()) put[p] = changes[p].map(([h, act]) => [at(h), act])
  return { value: { act: n, by, put }, parts }
}
// What read or seen answers.
function answerOf(f, names) {
  const value = {}, parts = []
  for (const p of [...new Set(names)].sort()) { const [h, act] = holds(f, p); if (h !== null && !parts.includes(h)) parts.push(h); value[p] = [h === null ? null : parts.indexOf(h), act] }
  return { value, parts }
}

// What a view of `state`, from `base` if there is one, has to say to an actor. `loose` handles may be there or not.
function expected(log, by, state, base) {
  const f = fold(log, state), b = base ? fold(log, base) : null, H = n => log.handles.get(n)
  const places = b ? f.order.filter(p => holds(f, p)[0] !== holds(b, p)[0]).map(p => [p, holds(f, p)[0], f.rank.get(p)]) : shownPlaces(f)
  const mine = f.acts.slice(b ? b.acts.length : 0).filter(a => a.by === by).map(a => a.n)
  const handles = {}, loose = new Set(), isState = h => { const v = H(h).value; return only(v, ['state']) || only(v, ['act', 'by', 'put']) }
  const walk = h => { if (h === null || h in handles || loose.has(h)) return; if (isState(h)) return void loose.add(h); handles[h] = { value: H(h).value, parts: H(h).parts }; H(h).parts.forEach(walk) }
  places.forEach(p => walk(p[1]))
  return { places, mine, handles, loose }
}

// What a page has: it applies a patch to exactly its base, and a full look to nothing.
class Page {
  constructor() { this.view = null; this.state = null; this.places = new Map(); this.mine = []; this.handles = {}; this.applied = 0 }
  apply(v) {
    if (v.base === null || v.base === undefined) { this.places = new Map(); this.mine = []; this.handles = {} } else if (v.base !== this.view) throw Error(`a patch on ${v.base} came to a page that has ${this.view}`)
    for (const [p, h, rank] of v.places) h === null ? this.places.delete(p) : this.places.set(p, [h, rank])
    this.mine.push(...v.mine); Object.assign(this.handles, v.handles); this.view = v.view; this.state = v.state; this.applied++
    return this
  }
  // As a full look says it: in order of rank, and only the handles that are needed for it.
  shown() {
    const places = [...this.places].map(([p, [h, r]]) => [p, h, r]).sort((a, b) => a[2] - b[2]), handles = {}
    const walk = h => { if (h in handles || !this.handles[h]) return; handles[h] = this.handles[h]; this.handles[h].parts.forEach(walk) }
    places.forEach(p => walk(p[1])); return { state: this.state, places, mine: [...this.mine], handles }
  }
}
// A full look, cut to the same form.
const shownBy = v => new Page().apply({ ...v, base: null }).shown()

// Follows the whole log. Throws at the first thing that is not as the spec says.
function audit(bytes, { canvas = true } = {}) {
  const log = Buffer.isBuffer(bytes) || typeof bytes === 'string' ? read(bytes) : bytes
  const H = n => log.handles.get(n), F = s => fold(log, s)
  const cores = new Map(), stateCore = new Map(), started = new Map(), answers = new Map(), actions = [], byN = new Map()
  const sessions = new Map(), views = new Map(), lives = [], missing = [], studios = [], watches = [], stopped = []
  let life = null, owed = new Set()
  const core = name => { if (!cores.has(name)) { const first = firstState(name); cores.set(name, { name, now: first, places: new Map(), held: new Map(), acts: new Map() }); stateCore.set(first, name) } return cores.get(name) }
  const where = (c, why) => `crossing ${c.n}: ${why}`
  const coreOf = state => { if (stateCore.has(state)) return stateCore.get(state); const v = H(state)?.value; if (only(v, ['state']) && typeof v.state === 'string') { core(v.state); return stateCore.get(state) } }
  const actorOf = n => H(log.crossings[n - 1].f).value.actor
  const live = s => s && s.life === life && !s.ended
  const form = (c, ...k) => need(only(c, ['n', 'f', 'x', ...k]), () => where(c, `should have n, f, x, ${k} and nothing else: ${short(c)}`))

  // --- starting, sessions and views
  function boot(c) {
    form(c, 'z'); need(c.x === NOTHING, where(c, 'boot is given nothing'))
    const z = H(c.z), v = z.value, named = new Set(), at = i => { need(isInt(i) && z.parts[i], () => where(c, `an index of nothing: ${short(v)}`)); named.add(i); return z.parts[i] }
    need(only(v, ['log', 'cores', 'commands', 'edits', 'studio', 'actor']), () => where(c, `a configuration: ${short(v)}`))
    need(/^[0-9a-f]{32}$/.test(v.log), where(c, 'the identity of a log is 32 hex digits')); need(!lives.length || lives[0].log === v.log, where(c, 'the identity is the same at every boot'))
    need(isText(v.actor, 100) && isObject(v.cores) && Array.isArray(v.commands) && Array.isArray(v.edits), () => where(c, `a configuration: ${short(v)}`))
    life = { n: c.n, config: c.z, log: v.log, actor: v.actor, cores: new Map(), commands: new Map(), edits: new Set(), studio: null, starts: 0 }; lives.push(life)
    for (const [name, i] of Object.entries(v.cores)) { const h = H(at(i)); need(only(h.value, ['core', 'source']) && h.value.core === name && typeof h.value.source === 'string' && !h.parts.length, () => where(c, `the core ${name} is ${short(h)}`)); life.cores.set(name, z.parts[i]) }
    for (const [who, i] of v.commands) { const h = H(at(i)), k = who + '\n' + h.value.name; need(only(h.value, ['command', 'name']) && Array.isArray(h.value.command) && !h.parts.length && !life.commands.has(k), () => where(c, `a command: ${short(h)}`)); life.commands.set(k, z.parts[i]) }
    for (const x of v.edits) { need(Array.isArray(x) && x.length === 2, where(c, 'an edit is [actor, core name]')); life.edits.add(x.join('\n')) }
    if (v.studio !== null) { const h = H(at(v.studio)); need(only(h.value, ['studio']) && Array.isArray(h.value.studio) && !h.parts.length, () => where(c, `Studio: ${short(h)}`)); life.studio = z.parts[v.studio] }
    need(!repeats(z.parts) && named.size === z.parts.length, where(c, 'the parts of a configuration are what it names, once'))
    owed = new Set()
  }
  function opened(c, actor, studio) { const s = { name: 's' + c.n, n: c.n, actor, life, studio, follows: new Map(), ended: false }; sessions.set(s.name, s); return s }
  function session(c) {
    form(c, 'z'); const x = H(c.x), to = x.value?.to
    need(only(x.value, ['to']) && isText(to, 100) && same(x.parts, [life.config]), () => where(c, `a session is of an actor and the configuration: ${short(x)}`))
    need(c.z === actorHandle(to), where(c, 'session gives the actor')); opened(c, to, false)
  }
  function look(c, asked) {
    need(only(c, ['n', 'f', 'x', 'z', 'session'], ['base']), () => where(c, `a look: ${short(c)}`))
    const x = H(c.x), v = x.value, s = sessions.get(c.session)
    need(only(v, ['to', 'version', 'follow']) && v.version === 1 && typeof v.follow === 'boolean' && (x.parts.length === 1 || x.parts.length === 2), () => where(c, `the input of look: ${short(x)}`))
    need(live(s) && s.actor === v.to, () => where(c, `${c.session} is not an open session of ${v.to}`)); need(c.z === x.parts[0], where(c, 'look gives the state'))
    const name = coreOf(c.z); need(name !== undefined, where(c, 'what is shown is not a state'))
    const fo = s.follows.get(name), now = core(name).now; need('base' in c === (x.parts.length === 2), where(c, 'a base has its state in the input'))
    if ('base' in c) {
      need(!asked && v.follow, where(c, 'a patch is always one that follows')); need(fo && fo.last && !fo.out && fo.last.n === c.base, () => where(c, `a view may continue only the last installed one, which is ${fo?.last?.n}, outstanding ${fo?.out}`))
      need(x.parts[1] === fo.last.state, where(c, 'the base state is that of the view it continues'))
    } else need(asked, where(c, 'nobody asked for this'))
    if (v.follow) { need(c.z === now, where(c, 'a view that follows is of the present state')); s.follows.set(name, { out: c.n, last: fo?.last ?? null }) }
    views.set(c.n, { n: c.n, session: c.session, to: v.to, state: c.z, core: name, follow: v.follow, base: c.base ?? null, baseState: x.parts[1] ?? null, x: c.x, reported: null })
  }
  function installed(v, n) { v.reported ??= n; const s = sessions.get(v.session), fo = live(s) && s.follows.get(v.core); if (fo && fo.out === v.n) { fo.last = v; fo.out = null } }
  function report(c) {
    form(c, 'z', 'session', 'delivery'); const v = views.get(c.delivery), s = sessions.get(c.session)
    need(v && v.session === c.session && s.life === life, () => where(c, `a report of a view that was not prepared for ${c.session}`))
    need(c.x === v.x && c.z === v.state && same(H(c.f), { value: { page: v.to }, parts: [] }), where(c, 'a report has the look\'s input and output, and is made by a page'))
    need(!v.reported, where(c, `view ${v.n} was reported before`)); installed(v, c.n)
  }
  const due = () => { const l = []; for (const s of sessions.values()) if (live(s)) for (const [k, fo] of s.follows) if (!fo.out && fo.last && fo.last.state !== core(k).now) l.push(s.name + ' ' + k); return l }

  // --- Studio
  function studio(c) {
    form(c); need(c.f === life.studio && same(H(c.x), { value: { to: life.actor }, parts: [life.config] }), where(c, 'Studio is started for its actor, of this configuration'))
    need(!studios.some(t => t.life === life && !t.exit), where(c, 'another Studio is running')); need(++life.starts <= 4, where(c, 'started again more than three times'))
    const last = studios.findLast(t => t.life === life); need(!last || !('unrun' in last.exit), where(c, 'what could not be run is not tried again'))
    const t = { n: c.n, life, session: opened(c, life.actor, true), f: c.f, events: [], exit: null }; studios.push(t); started.set(c.n, { studio: t })
  }
  function watch(c) {
    form(c, 'z', 'session'); const t = studios.find(t => t.session.name === c.session), v = H(c.z).value
    need(t && t.life === life && !t.exit && c.x === t.f, where(c, 'this Studio is not running')); need(only(v, ['saw', 'why']) && typeof v.why === 'string' && !H(c.z).parts.length, () => where(c, `what watch saw: ${short(v)}`))
    const silent = t.events.filter(e => e === 'silent' || e === 'back').at(-1) === 'silent'
    if (v.saw === 'disconnected') { need(!t.events.includes('disconnected'), where(c, 'disconnected is there once')); t.session.ended = true } else if (v.saw === 'silent') need(!silent, where(c, 'silent twice')); else need(v.saw === 'back' && silent, () => where(c, `saw ${v.saw}`))
    t.events.push(v.saw); watches.push({ n: c.n, ...v, session: c.session })
  }
  function terminate(c) {
    form(c, 'session'); const t = studios.find(t => t.session.name === c.session)
    need(t && t.life === life && !t.exit && c.x === t.f && !t.events.includes('terminate'), where(c, 'terminate is of a running Studio, once')); t.events.push('terminate'); started.set(c.n, { terminate: t })
  }
  function cameOut(c) {
    const o = started.get(c.of), z = H(c.z), v = z.value
    need(o, where(c, 'there is no such started crossing, or it already has an output')); need(!z.parts.length && isObject(v), where(c, 'an output of this kind has no parts')); started.delete(c.of)
    need((o.studio ?? o.terminate ?? o.a).life === life, where(c, 'what a supervisor before this one started has an output now'))
    if (o.studio) {
      const t = o.studio; need(only(v, ['exit']) && isInt(v.exit) || only(v, ['signal']) && typeof v.signal === 'string' || only(v, ['unrun']) && typeof v.unrun === 'string', () => where(c, `an exit: ${short(v)}`))
      need('unrun' in v ? !t.events.length : t.events.includes('disconnected'), where(c, 'disconnected is there for every Studio that ran, before its exit')); t.exit = v; t.exitN = c.n; t.events.push('exit'); t.session.ended = true; return
    }
    if (o.terminate) { need(same(v, { signalled: true }) || only(v, ['error']) && typeof v.error === 'string', () => where(c, `what terminate gives: ${short(v)}`)); o.terminate.events.push('terminated'); return }
    need('unrun' in v ? only(v, ['unrun']) && typeof v.unrun === 'string' : only(v, ['exit', 'output', 'stderr']) && isInt(v.exit) && typeof v.stderr === 'string', () => where(c, `not what a command gives: ${short(z)}`))
    const s = log.crossings[c.of - 1]; o.a.commands.push({ n: c.of, f: s.f, x: s.x, z: c.z }); o.a.crossings.push(c); step(o.a, s.f, s.x, c.z, c.of); return o.a
  }

  // --- actions
  function finish(a, result) { a.ended = true; a.expect = null; a.result = result; answers.set(a.id, { act: a.n, ...result }) }
  function step(a, f, x, z, last) { a.expect = { step: hash('step', [a.memory, f, x, z]) }; a.last = last }
  function act(c) {
    form(c, 'z', 'id', 'session', 'delivery'); const f = H(c.f), x = H(c.x), v = views.get(c.delivery)
    need(only(f.value, ['actor']) && isText(f.value.actor, 100) && !f.parts.length, () => where(c, `an act is made by an actor: ${short(f)}`)); need(isText(c.id, 200) && !answers.has(c.id), where(c, `the id ${c.id} is used twice`))
    const by = f.value.actor; need(v && v.session === c.session && v.to === by, () => where(c, `the view ${c.delivery} was not prepared for ${by} in ${c.session}`))
    need(only(x.value, ['scene', 'pending']) && only(x.value.scene, ['view', 'brush']) && Array.isArray(x.value.pending) && !repeats(x.value.pending) && !x.value.pending.includes(c.id), () => where(c, `a scene: ${short(x)}`)); need(same(x.parts, [v.state]), where(c, 'the scene is of the state that view showed'))
    for (const p of x.value.pending) { need(typeof p === 'string', where(c, 'pending names requests')); const o = answers.has(p) && byN.get(answers.get(p).act); need(!o || o.by === by && o.core === v.core, where(c, `pending names ${p}, an act of another actor or core`)) }
    const a = { n: c.n, id: c.id, by, core: v.core, life, scene: c.x, sceneState: v.state, view: v, session: c.session, made: c.z, f: c.f, memory: NOTHING, reads: [], asks: 0, commands: [], crossings: [c] }
    need(life.cores.has(a.core), where(c, `the core ${a.core} is not in the configuration`)); installed(v, c.n)
    actions.push(a); byN.set(c.n, a); answers.set(a.id, { act: a.n }); step(a, c.f, c.x, c.z, c.n); return a
  }
  function fromCore(a, c) {
    const z = H(c.z), v = z.value, bad = why => need(false, where(c, `${why}: ${short(z)}`)); if (!isObject(v)) bad('a core cannot have made this')
    if ('failed' in v) {
      if (typeof v.failed !== 'string' || z.parts.length || !(only(v, ['failed'], ['returned']) || only(v, ['failed', 'stopped']) && ['time', 'memory', 'size', 'exit'].includes(v.stopped))) bad('not the form of a failure')
      if ('stopped' in v) { a.stopped = v.stopped; stopped.push(c.n) } return finish(a, { failed: v.failed })
    }
    if ('ask' in v) { if (!only(v, ['ask']) || typeof v.ask !== 'string' || z.parts.length !== 2) bad('not the form of an ask'); a.asks++; a.memory = z.parts[0]; a.expect = { ask: v.ask, request: z.parts[1] }; return }
    if (!only(v, ['done'], ['put'])) bad('not a form a core may return')
    const put = v.put ?? {}, ok = i => i === null || (isInt(i) && i >= 0 && i < z.parts.length); if (!isObject(put)) bad('put is not places')
    for (const held of Object.values(put)) if (!(Array.isArray(held) ? held.length === 2 && ok(held[0]) && isInt(held[1]) : ok(held))) bad('puts something that is not in its parts')
    a.out = c.z; a.done = v.done; a.put = put; const p = Object.keys(put).length ? plan(a) : null
    if (a.core === 'canvas' && canvas) judge(a, p)
    if (!p) { a.changes = {}; return finish(a, { done: v.done, state: null }) }
    a.expect = p.others.length ? { edit: p.others } : { put: true }
  }
  // What the put would do now, what it must or may fail for, and which places it takes from others.
  function plan(a) {
    const co = core(a.core), must = [], may = [], last = new Map(), changes = {}, others = [], out = H(a.out)
    for (const r of a.reads) { const { value, parts } = H(r); for (const p in value) last.set(p, [value[p][0] === null ? null : parts[value[p][0]], value[p][1]]) }
    for (const [p, held] of last) if (!same(co.places.get(p) ?? [null, 0], held)) must.push(`${p} no longer holds what was read`)
    for (const [raw, held] of Object.entries(a.put)) {
      const name = raw.replaceAll('*', '#' + a.n), known = co.places.has(name), was = co.places.get(name) ?? [null, 0]
      if (!isText(raw, 100)) must.push('the length of a name')
      if (!known && raw.includes('#')) (raw.includes('*') ? may : must).push('# in a new name')
      if (known && raw.includes('#') && !co.held.get(name)?.filled) may.push('was never filled')
      if (Object.hasOwn(changes, name)) must.push('two names come out the same')
      const [i, act] = Array.isArray(held) ? held : [held, a.n], now = [i === null ? null : out.parts[i], act]
      if (act !== a.n && !(now[0] === null && act === 0) && !co.held.get(name)?.has(now.join('|'))) must.push(`${name} never held ${now}`)
      changes[name] = [was, now]
    }
    for (const p of Object.keys(changes).sort()) { const [was, now] = changes[p]; if (!same(was, now) && was[1] !== 0 && actorOf(was[1]) !== a.by) others.push(p) }
    return { must, may, changes, others }
  }
  // An act on the canvas, against our own version of its rules.
  function judge(a, p) {
    const co = core('canvas'), want = rules.canvas({ places: co.places, scene: F(a.sceneState).places, acts: co.acts, n: a.n, by: a.by, made: H(a.made), madeHandle: a.made })
    const wrong = rules.differs(want, a.done, p?.changes, H); need(!wrong, () => `act ${a.n} by ${a.by} made ${short(H(a.made))}: ${wrong}`); a.kind = want.kind
  }
  const proper = (ask, { value: q, parts }) => !parts.length && only(q, [ask]) && (ask === 'change' ? isInt(q.change) && q.change > 0 : Array.isArray(q[ask]) && q[ask].length > 0 && q[ask].every(p => isText(p, 100)) && !repeats(q[ask]))
  // One crossing that goes on with an action.
  function goOn(a, c) {
    const kind = opOf.get(c.f), w = a.expect, now = core(a.core).now, x = H(c.x)
    need(w, where(c, 'the action had ended')); need(only(c, ['n', 'f', 'x', 'after'], ['z']) && c.after === a.last, () => where(c, `should follow from ${a.last}, and have nothing else: ${short(c)}`)); a.crossings.push(c); a.last = c.n
    if (w.step) {
      need(c.f === life.cores.get(a.core) && c.z, () => where(c, `the core ${a.core} of this configuration should act: ${short(H(c.f))}`)); need(c.x === w.step, () => where(c, `the step is of something else: ${short(x)}`))
      a.coreHandle = c.f; return fromCore(a, c)
    }
    if (w.start) { need(c.f === w.start && c.x === w.request && !('z' in c), where(c, 'the granted command is given the request, and is started before it is run')); started.set(c.n, { a }); a.open = c.n; a.expect = { command: c.n }; return }
    need('z' in c && !w.command, where(c, 'only a command is started, and it ends its entry')); const z = H(c.z)
    if (w.edit) {
      need(kind === 'authority' && same(x, { value: { actor: a.by, act: a.n, edit: a.core }, parts: [life.config, now, a.out] }), () => where(c, `authority should be asked for ${w.edit}: ${short(H(c.f))} ${short(x)}`))
      if (life.edits.has(a.by + '\n' + a.core)) { need(same(z, { value: { granted: w.edit }, parts: [] }), () => where(c, `should be granted ${w.edit}: ${short(z)}`)); a.edited = w.edit; a.expect = { put: true }; return }
      need(only(z.value, ['failed']) && typeof z.value.failed === 'string' && !z.parts.length, () => where(c, `should have failed, without a grant to edit: ${short(z)}`)); a.refusedEdit = w.edit; return finish(a, { failed: z.value.failed })
    }
    if (w.put) {
      need(kind === 'put', () => where(c, `a put should follow: ${short(H(c.f))}`)); need(same(x, { value: { act: a.n, by: a.by }, parts: [now, a.out, ...a.reads] }), () => where(c, `the input of put: ${short(x)}, expected state ${now}, ${a.out} and ${a.reads}`))
      const { must, may, changes } = plan(a)
      if (isObject(z.value) && 'failed' in z.value) { need(only(z.value, ['failed']) && typeof z.value.failed === 'string' && !z.parts.length, () => where(c, `a failure: ${short(z)}`)); need(must.length || may.length, where(c, 'this put has no reason to fail')); return finish(a, { failed: z.value.failed }) }
      need(!must.length, where(c, `this put should have failed: ${must}`)); const next = stateHandle(now, a.n, a.by, changes), co = core(a.core)
      need(c.z === hash(next.value, next.parts), () => where(c, `the next state is ${short(z, 900)}\n  expected ${short(next, 900)}`))
      for (const p in changes) { const v = changes[p][1]; co.places.set(p, v); if (!co.held.has(p)) co.held.set(p, new Set()); co.held.get(p).add(v.join('|')); if (v[0] !== null) co.held.get(p).filled = true }
      co.now = c.z; stateCore.set(c.z, a.core); co.acts.set(a.n, { by: a.by, state: c.z, changes }); a.changes = changes; return finish(a, { done: a.done, state: c.z })
    }
    const q = H(w.request)
    if (kind === 'authority') {
      need(same(x, { value: { actor: a.by, asked: w.ask, ask: a.asks }, parts: [life.config, w.request] }), () => where(c, `the input of authority: ${short(x)}`))
      if (a.asks > 100) { need(only(z.value, ['failed']) && typeof z.value.failed === 'string' && !z.parts.length, where(c, 'the 101st ask is answered with failed')); return finish(a, { failed: z.value.failed }) }
      const g = life.commands.get(a.by + '\n' + w.ask)
      if (g) { need(same(z, { value: { granted: w.ask }, parts: [g] }), () => where(c, `should be granted ${w.ask}: ${short(z)}`)); a.expect = { start: g, request: w.request }; return }
      need(only(z.value, ['denied']) && typeof z.value.denied === 'string' && !z.parts.length, () => where(c, `should be denied: ${short(z)}`)); need(!(['read', 'seen', 'change'].includes(w.ask) && proper(w.ask, q)), where(c, `a proper ${w.ask} was denied`)); a.denied = true
    } else {
      need(a.asks <= 100 && kind === w.ask && ['read', 'seen', 'change'].includes(kind), () => where(c, `${w.ask} was asked, ask ${a.asks}, and this acted: ${short(H(c.f))}`))
      need(same(x, kind === 'seen' ? { value: 'then', parts: [a.scene, w.request] } : { value: 'now', parts: [now, w.request] }), () => where(c, `the input of ${kind}: ${short(x)}, expected ${kind === 'seen' ? a.scene : now} and request ${w.request}`))
      if (kind === 'change') { const want = core(a.core).acts.get(q.value?.change)?.state ?? NOTHING; need(c.z === want, () => where(c, `change of ${short(q)} gave ${short(z)}`)) } else {
        need(Array.isArray(q.value?.[kind]), () => where(c, `a ${kind} of ${short(q)}`)); const want = answerOf(kind === 'seen' ? F(a.sceneState) : core(a.core), q.value[kind])
        need(same(z, want), () => where(c, `${kind} gave ${short(z)}, expected ${short(want)}`)); if (kind === 'read') a.reads.push(c.z)
      }
    }
    step(a, c.f, c.x, c.z, c.n)
  }

  // --- entries
  const isPage = c => 'f' in c && only(H(c.f).value, ['page'])
  for (const e of log.entries) {
    const cs = e.crossings; let i = 0, a = null, j = cs.length, kind = 'nothing', at = -1
    need(life || cs[0].f === OP.boot, `entry ${e.seq}: every start writes boot first`); while (i < cs.length && isPage(cs[i])) report(cs[i++])
    while (j > i && 'base' in cs[j - 1]) j--
    if (i < j) {
      const c = cs[i]; kind = 'of' in c ? 'of' : 'id' in c ? 'act' : opOf.get(c.f) ?? (only(H(c.f).value, ['studio']) ? 'studio' : 'unknown')
      const one = { look: c => look(c, true), session, boot, watch, terminate, studio }[kind]
      if (one) one(c); else if (kind === 'of') a = cameOut(c); else { need(kind === 'act', () => where(c, `cannot begin an entry: ${short(H(c.f))}`)); a = act(c) }
      if (!a) need(j === i + 1, `entry ${e.seq}: one thing in an entry`); else {
        for (const d of cs.slice(i + 1, j)) { need(!isPage(d), where(d, 'reports go first in an entry')); goOn(a, d) }
        need(a.ended || a.expect.command, `entry ${e.seq} has only a part of an action`)
      }
    }
    // The views this entry gives rise to: at the end of an action, or for a report.
    const got = cs.slice(j), keys = new Set(due())
    need(!got.length || a?.ended || kind === 'nothing', `entry ${e.seq}: a view goes at the end of an entry that ends an action, or in its own`); need(cs.length > 0, `entry ${e.seq} has nothing`)
    for (const c of got) {
      const k = c.session + ' ' + coreOf(c.z), n = sessions.get(c.session)?.n; need(keys.delete(k), where(c, `no view was due for ${k}`)); need(n >= at, where(c, 'views go in the order the sessions were opened')); at = n; look(c, false); owed.delete(k)
    }
    // A command's first entry does not end an action, but its act may have been a report. That view may come alone or later.
    if (a?.expect?.command) owed = keys; else for (const k of keys) if (a?.ended || !owed.has(k)) missing.push({ entry: e.seq, at: e.at, session: k.split(' ')[0], view: k })
    e.kind = kind; e.reports = i; e.views = got.length
  }
  const open = [...started.keys()].sort((a, b) => a - b); for (const [n, o] of started) if (o.a) answers.set(o.a.id, { act: o.a.n, unresolved: n })
  return { log, cores, stateCore, answers, actions, byN, open, H, sessions, views, lives, missing, studios, watches, stopped, fold: F, now: k => core(k).now }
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

module.exports = { canonical, hash, sha, read, fold, holds, audit, index, line, Forge, Page, shownBy, expected, shownPlaces, stateHandle, answerOf, same, short, only, isObject, isText, NOTHING, OP, HEADER, actorHandle, firstState }
