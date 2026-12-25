'use strict'
// Black-box driver for skai3. It knows only what SPEC.md documents.
// Every check ends by comparing everything it was answered with our own reading of the log it left.
// SKAI3_BIN the program. SKAI3_LOGS a folder for the logs. SKAI_RUNS a file for what was given and what came back.
const { it } = require('node:test')
const assert = require('node:assert/strict')
const { spawn, spawnSync } = require('node:child_process')
const fs = require('node:fs')
const net = require('node:net')
const os = require('node:os')
const path = require('node:path')
const L = require('./log.js')

if (!process.env.SKAI3_BIN) throw Error('SKAI3_BIN must name the skai3 executable')
const BIN = path.resolve(process.env.SKAI3_BIN)
const LOGS = process.env.SKAI3_LOGS && path.resolve(process.env.SKAI3_LOGS)
const RUNS = process.env.SKAI_RUNS && path.resolve(process.env.SKAI_RUNS)
const REQUEST_MS = Number(process.env.SKAI3_REQUEST_MS || 15000)
const sleep = ms => new Promise(r => setTimeout(r, ms))
const within = (p, ms) => Promise.race([p, new Promise(r => setTimeout(r, ms, null).unref())])
const { short, hash, only } = L
const isHandle = h => typeof h === 'string' && /^h\/[0-9a-f]{64}$/.test(h)
let asked = 0
const live = new Set(), dirs = new Set(), servers = new Set()
const killGroup = c => { try { process.kill(-c.pid, 'SIGKILL') } catch {} }

// At most two files of checks run at once, however they were started: others use this machine.
const slots = path.join(os.tmpdir(), 'skai3-slots'); let slot = null
{
  const many = Number(process.env.SKAI3_FILES || 2), alive = pid => { try { process.kill(pid, 0); return true } catch (e) { return e.code === 'EPERM' } }, nap = new Int32Array(new SharedArrayBuffer(4)); fs.mkdirSync(slots, { recursive: true })
  while (!slot) {
    for (let i = 0; i < many && !slot; i++) {
      const p = path.join(slots, String(i))
      try { fs.writeFileSync(p, String(process.pid), { flag: 'wx' }); slot = p } catch { let pid = 0; try { pid = +fs.readFileSync(p, 'utf8') } catch {} if (pid && !alive(pid)) try { fs.unlinkSync(p) } catch {} }
    }
    if (!slot) Atomics.wait(nap, 0, 0, 200)
  }
}
process.on('exit', () => { for (const c of live) killGroup(c); for (const d of dirs) fs.rmSync(d, { recursive: true, force: true }); try { fs.unlinkSync(slot) } catch {} })
for (const s of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.once(s, () => process.exit(1))

// --- runs. A long run of one character is written as {"repeat", "times"}, so that nothing is shortened.
const whole = s => { if (typeof s !== 'string' || s.length < 50000) return s; const out = []; let at = 0; for (let i = 0, j; i < s.length; i = j) { const c = s.charCodeAt(i); for (j = i + 1; j < s.length && s.charCodeAt(j) === c;) j++; if (j - i < 10000) continue; if (i > at) out.push(s.slice(at, i)); out.push({ repeat: s[i], times: j - i }); at = j } if (!at) return s; if (at < s.length) out.push(s.slice(at)); return { text: out } }
const deep = v => typeof v === 'string' ? whole(v) : Array.isArray(v) ? v.map(deep) : L.isObject(v) ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, deep(x)])) : v
function record(w, fn, input, output, spec = w.statement) { if (RUNS) fs.appendFileSync(RUNS, JSON.stringify({ case: w.case, function: fn, input: deep(input ?? null), output: deep(output ?? null), spec }) + '\n') }

const FORMS = { look: ['id', 'view', 'session', 'core', 'state', 'base', 'places', 'mine', 'handles'], stats: ['id', 'syncs', 'bytes', 'entries', 'crossings', 'open'], open: ['id', 'session', 'actor', 'log'], close: ['id', 'closed'] }
const PUSHED = FORMS.look.slice(1)
const SCENE = { view: { x: 0.5, y: -3, zoom: 1 }, brush: { color: '#1a2B3c', size: 2.5 } }

// One connection: the supervisor's stdin and stdout, or the pipes of a Studio.
class Conn {
  constructor(world, name) { Object.assign(this, { world, name, lines: [], told: [], waiting: new Map(), early: new Map(), sent: new Map(), orphans: [], problems: [], views: [], acts: [], pushed: [], pings: [], sessions: new Map(), names: new Set(), followers: new Map(), listeners: new Set(), over: false, closedAt: Infinity }) }
  line(text) {
    this.lines.push('< ' + short(text, 500)); if (this.lines.length > 200) this.lines.splice(0, 100)
    let r; try { r = JSON.parse(text) } catch { return this.problems.push(`not JSON: ${short(text)}`) }
    const bad = why => this.problems.push(`${why}: ${short(r)}`); if (!L.isObject(r)) return bad('an answer is an object')
    if (this.heard?.(r)) return
    const q = 'id' in r ? this.sent.get(r.id)?.shift() ?? (this.sent.has(r.id) ? this.sent.get(r.id).last : undefined) : undefined
    if (!('id' in r) && 'view' in r) { if (!only(r, PUSHED)) bad('the form of a view'); if (!this.world.quiet) record(this.world, `a view, unasked, on ${this.name}`, null, r); this.views.push(r); this.told.push({ view: r }); this.pushed.push(r); this.take(r); for (const f of this.listeners) f(r); return }
    if (!this.world.quiet) record(this.world, `${q?.op ?? 'a line'} on ${this.name}`, q ? q.text ?? q : this.lastRaw, r)
    if (q === undefined) { if (typeof r.error !== 'string') bad('an answer nobody asked for'); this.orphans.push(r) } else if ('error' in r) { if (!only(r, ['id', 'error']) || typeof r.error !== 'string') bad('the form of an error') } else {
      const act = () => Number.isInteger(r.act) && (only(r, ['id', 'act', 'failed']) ? typeof r.failed === 'string' : only(r, ['id', 'act', 'unresolved']) ? Number.isInteger(r.unresolved) : only(r, ['id', 'act', 'done', 'state']) && (r.state === null || isHandle(r.state)))
      if (!(q.op === 'act' ? act() : FORMS[q.op] && only(r, FORMS[q.op]) && (q.op !== 'close' || r.closed === true))) bad(`the form of an answer to ${q.op}`)
      if (q.op === 'look') { this.views.push(r); this.told.push({ view: r }); if (q.follow) this.take(r) } if (q.op === 'act') { this.acts.push(r); this.told.push({ answer: r }) } if (q.op === 'open') this.names.add(r.session)
    }
    const l = this.waiting.get(r.id); if (l?.length) l.shift()(r); else this.early.set(r.id, [...(this.early.get(r.id) || []), r])
  }
  take(v) { this.followers.get(v.session + ' ' + v.core)?.take(v) }
  ended() { if (this.over) return; this.over = true; if (!this.world.quiet) for (const [id, l] of this.sent) for (const q of l) record(this.world, `${q.op} on ${this.name}`, q.text ?? q, { nothing: 'the connection ended', id }); for (const l of this.waiting.values()) l.forEach(f => f(null)); this.waiting.clear(); for (const f of this.listeners) f(null) }
  raw(text) { this.lines.push('> ' + short(String(text), 500)); this.lastRaw = Buffer.isBuffer(text) ? { base64: text.toString('base64') } : text; if (!this.over) this.write(text) }
  // Resolves to the next answer with this id, in order of arrival; null if the connection ended first.
  next(id, ms = REQUEST_MS) {
    const e = this.early.get(id); if (e?.length) return Promise.resolve(e.shift()); if (this.over) return Promise.resolve(null)
    return new Promise((resolve, reject) => {
      let f; const t = setTimeout(() => { const l = this.waiting.get(id) || []; l.splice(l.indexOf(f), 1); reject(Error(`no answer to ${short(id)} within ${ms} ms`)) }, ms)
      f = v => { clearTimeout(t); resolve(v) }; this.waiting.set(id, [...(this.waiting.get(id) || []), f])
    })
  }
  send(o, ms) {
    o = { id: `q${++asked}-${process.pid}`, ...o }; if (this.over) return Promise.resolve(null)
    const l = this.sent.get(o.id) ?? []; l.push(o); l.last = o; if (o.op === 'act' && !this.world.asked.has(o.id)) this.world.asked.set(o.id, this); this.sent.set(o.id, l); const p = this.next(o.id, ms); this.raw(o.text ?? JSON.stringify(o)); return p
  }
  // Nothing answers this.
  tell(o) { if (!this.world.quiet) record(this.world, `${o.op} on ${this.name}`, o, null); this.raw(JSON.stringify(o)) }
  async ask(o, ms) { const r = await this.send(o, ms); assert.ok(r, `the connection ended instead of answering ${short(o)}`); return r }
  async good(o, ms) { const r = await this.ask(o, ms); assert.ok(!('error' in r), `${short(o)} was an error: ${short(r)}`); return r }
  // Must be an error, and nothing is recorded.
  async refuse(o, why = 'must be an error') { if (!this.booted) { await this.stats(); this.booted = true } const was = this.world.size(), r = await this.ask(o); assert.ok('error' in r, `${why}: ${short(o)} gave ${short(r)}`); assert.equal(this.world.size(), was, `${why}: an error records nothing`); return r }
  // The session of an actor on this connection, opened when it is first needed.
  session(by) { if (!this.sessions.has(by)) this.sessions.set(by, this.open(by)); return this.sessions.get(by) }
  async open(by) { const r = await this.good({ op: 'open', by }); assert.equal(r.actor, by); return r.session }
  async look(by = 'human', core = 'canvas', { state, follow, session } = {}) { return this.good({ op: 'look', session: session ?? await this.session(by), core, ...(state && { state }), ...(follow && { follow }) }) }
  installed(v, session = v.session) { this.tell({ op: 'installed', session, view: v.view }) }
  // The request of an act, made from the view `on`.
  request(by, made, { on, id, pending = [], scene = SCENE, ...more }) { return { op: 'act', ...(id && { id }), session: on.session, delivery: on.view, core: on.core, by, scene: { value: { scene, pending }, parts: [on.state] }, made, ...more } }
  // One act. It is made from a new look if no view is given.
  async act(by, made, { on, core = 'canvas', ms, ...o } = {}) { on ??= await this.look(by, core); return this.good(this.request(by, made, { on, ...o }), ms) }
  async done(by, made, o) { const r = await this.act(by, made, o); assert.ok('done' in r, `${short(made)} should be done, received ${short(r)}`); return r }
  async lands(by, made, o) { const r = await this.done(by, made, o); assert.ok(!('lost' in Object(r.done)) && !('refused' in Object(r.done)) && r.state, `${short(made)} should land, received ${short(r)}`); return r }
  async loses(by, made, o) { const r = await this.done(by, made, o); assert.ok(typeof r.done?.lost === 'string' && r.state, `${short(made)} should be lost, received ${short(r)}`); return r }
  async refused(by, made, o) { const r = await this.done(by, made, o); assert.equal(typeof r.done?.refused, 'string', `${short(made)} should be refused, received ${short(r)}`); assert.equal(r.state, null, 'nothing is put'); return r }
  async fails(by, made, o) { const r = await this.act(by, made, o); assert.equal(typeof r.failed, 'string', `${short(made)} should fail, received ${short(r)}`); return r }
  stats() { return this.good({ op: 'stats' }) }
  async follow(by = 'human', core = 'canvas', { report = true, session } = {}) { session ??= await this.session(by); const f = new Follower(this, by, session, core, report); this.followers.set(session + ' ' + core, f); await this.look(by, core, { follow: true, session }); return f }
}

// A page that follows one core.
class Follower {
  constructor(conn, by, session, core, report) { Object.assign(this, { conn, by, session, core, report, page: new L.Page(), views: [], waits: [] }) }
  take(v) { this.page.apply(v); this.views.push(v); if (this.report) this.conn.installed(v); this.waits.splice(0).forEach(f => f(v)) }
  get last() { return this.views.at(-1) }
  // Until it has a view that `ok` accepts.
  async until(ok, ms = REQUEST_MS) { const end = Date.now() + ms; while (!ok(this.last)) { assert.ok(Date.now() < end && !this.conn.over, `a view that was due did not come within ${ms} ms; the last is ${short(this.last)}`); await within(new Promise(r => this.waits.push(r)), 100) } return this.last }
  upTo(state, ms) { return this.until(v => v.state === state, ms) }
}

class Skai extends Conn {
  constructor(world, { crashAt, lose, actor, studio, port, options, cwd, env } = {}) {
    super(world, 'stdin'); Object.assign(this, { from: world.size(), stderr: '', exit: null, studios: [], arrivals: [] })
    const args = ['-log', world.log]; if (world.hasCores) args.push('-cores', world.cores); if (world.grants) args.push('-grants', world.grants)
    if (actor) args.push('-actor', actor); if (crashAt) args.push('-crash-at', String(crashAt)); if (lose) args.push('-lose-unsynced')
    this.program = studio ?? (port && [process.execPath, path.join(__dirname, 'studio.js'), String(port), JSON.stringify(options ?? {})]); if (this.program) args.push('-studio', ...this.program)
    this.args = args; this.actor = actor ?? 'human'; this.granted = structuredClone(world.granted ?? []); this.sources = world.sources(); record(world, 'start', { args, grants: this.granted, cores: this.sources })
    this.child = spawn(BIN, args, { stdio: ['pipe', 'pipe', 'pipe'], detached: true, cwd: cwd ?? world.dir, env: env ?? process.env }); live.add(this.child); this.child.stdin.on('error', () => {})
    this.child.stderr.on('data', d => { this.stderr = (this.stderr + d).slice(-20000) }); let rest = ''
    this.child.stdout.setEncoding('utf8').on('data', d => { const l = (rest + d).split('\n'); rest = l.pop(); for (const x of l) this.line(x) })
    this.exited = new Promise(resolve => {
      const ended = (code, signal) => {
        if (this.exit) return; this.exit = { code, signal }; this.lines.push(`-- exit code=${code} signal=${signal}`); live.delete(this.child); if (!world.keepCommands) killGroup(this.child)
        this.ended(); this.arrivals.splice(0).forEach(f => f(null)); record(world, 'exit', { args }, { ...this.exit, stderr: this.stderr, log: world.quiet || !fs.existsSync(world.log) ? undefined : fs.readFileSync(world.log, 'utf8') }); resolve(this.exit)
      }
      this.child.on('error', e => { this.stderr += e.message; ended(-1, null) }); this.child.on('close', ended); this.child.on('exit', (c, s) => setTimeout(() => ended(c, s), 700).unref())
    })
  }
  write(text) { this.child.stdin.write(text); this.child.stdin.write('\n') }
  async end(ms = REQUEST_MS) { this.closedAt = Math.min(this.closedAt, this.world.size()); this.child.stdin.end(); const e = await within(this.exited, ms); assert.ok(e, `still running ${ms} ms after stdin closed`); return e }
  async close(ms) { assert.deepEqual(await this.end(ms), { code: 0, signal: null }, 'closing stdin exits 0') }
  async kill() { try { process.kill(this.child.pid, 'SIGKILL') } catch {} await this.exited }
  // The kth Studio that this supervisor started, from 0.
  async studio(k = 0, ms = REQUEST_MS) { const end = Date.now() + ms; while (this.studios.length <= k) { assert.ok(!this.exit, `the supervisor ended before its Studio ${k}: ${this.stderr}`); assert.ok(Date.now() < end, `Studio ${k} did not start within ${ms} ms`); await within(new Promise(r => this.arrivals.push(r)), 100) } const t = this.studios[k]; assert.ok(await within(t.greeted, ms), `Studio ${k} was not greeted`); return t }
  // Studio says close and ends, and so the supervisor.
  async leave(t, code = 0) { await t.good({ op: 'close' }); t.order({ exit: code }); const e = await within(this.exited, REQUEST_MS); assert.ok(e, 'the supervisor ends after Studio said close'); assert.deepEqual(e, { code: code ? 1 : 0, signal: null }); return e }
  transcript() { return `skai3 ${this.args.slice(2).join(' ')}\n    ${[this, ...this.studios].map(c => c.name + '\n    ' + c.lines.slice(-12).join('\n    ')).join('\n    ')}\n    stderr: ${this.stderr.slice(-500)}` }
}

class StudioConn extends Conn {
  constructor(skai, socket) {
    super(skai.world, 'studio' + skai.studios.length); Object.assign(this, { skai, socket, hello: null, eof: false }); let rest = '', greet; this.greeted = new Promise(r => { greet = r }); this.greet = greet; socket.on('error', () => {})
    socket.setEncoding('utf8').on('data', d => { const l = (rest + d).split('\n'); rest = l.pop(); for (const x of l) { const m = JSON.parse(x); if ('got' in m) this.line(m.got); else if (m.hello) this.hello = m.hello; else if ('left' in m) this.left = m.left; else if (m.ended) { this.eof = true; this.lines.push('-- its pipe ended') } else this.lines.push('-- ' + x) } })
    socket.on('close', () => { this.gone = true; this.closedAt = Math.min(this.closedAt, this.world.size()); this.ended(); greet(null) })
  }
  heard(r) {
    if ('ping' in r && !('id' in r)) { this.pings.push(r.ping); if (!only(r, ['ping']) || typeof r.ping !== 'number') this.problems.push(`the form of a ping: ${short(r)}`); return true }
    if (this.greeting || 'id' in r) return false
    this.greeting = r; if (!only(r, ['session', 'actor', 'log'])) this.problems.push(`Studio is first told its session, actor and log: ${short(r)}`); record(this.world, `the first line to ${this.name}`, null, r)
    this.sessions.set(r.actor, r.session); this.names.add(r.session); this.greet(r); return true
  }
  write(text) { this.socket.write(JSON.stringify({ write: String(text) }) + '\n') }
  order(o) { if (['exit', 'hangup', 'signal'].some(k => k in o)) this.closedAt = Math.min(this.closedAt, this.world.size()); if (!this.world.quiet) record(this.world, `${this.name} is made to`, o, null); this.socket.write(JSON.stringify(o) + '\n') }
}

class World {
  constructor(parent, slug, statement) {
    this.dir = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), 'skai3-check-')); dirs.add(this.dir); this.log = path.join(this.dir, 'log'); this.cores = path.join(this.dir, 'cores')
    Object.assign(this, { runs: [], asked: new Map(), children: [], notes: parent?.notes ?? [], case: slug, statement, quiet: parent?.quiet, conns: 0, servers: [] })
  }
  // Cores of ours, by file name in lib/cores.
  use(...names) { for (const n of names) this.core(n, fs.readFileSync(path.join(__dirname, 'cores', n + '.star'), 'utf8')); return this }
  core(name, source) { this.hasCores = true; fs.mkdirSync(this.cores, { recursive: true }); fs.writeFileSync(path.join(this.cores, name + '.star'), source); return this }
  sources() { return this.hasCores && fs.existsSync(this.cores) ? Object.fromEntries(fs.readdirSync(this.cores).filter(f => f.endsWith('.star')).map(f => [f.slice(0, -5), fs.readFileSync(path.join(this.cores, f), 'utf8')])) : {} }
  grants_(l) { this.granted = l; this.grants = path.join(this.dir, 'grants.json'); fs.writeFileSync(this.grants, JSON.stringify(l)); return this }
  grant(...list) { return this.grants_([...(this.granted || []), ...list.map(([actor, name, command]) => ({ actor, name, command }))]) }
  // These may change what others left on the canvas, or in another core.
  editors(...list) { return this.grants_([...(this.granted || []), ...list.map(a => Array.isArray(a) ? { actor: a[0], edit: a[1] } : { actor: a, edit: 'canvas' })]) }
  // A command that notes each run and its input, then answers. It waits while `wait` exists and `go` does not.
  job(actor, name = 'job', answer = '{"ok":[1,2.5,"é"]}') {
    const d = path.join(this.dir, name); fs.mkdirSync(d); const s = path.join(d, 'job.sh')
    fs.writeFileSync(s, `cp "$2" "$1/log-then" 2>/dev/null\necho run >> "$1/runs"\ncat > "$1/stdin"\ntouch "$1/started"\ni=0\nwhile [ -e "$1/wait" ] && [ ! -e "$1/go" ] && [ $i -lt 1500 ]; do sleep 0.02; i=$((i+1)); done\ncat "$1/answer"\n`)
    fs.writeFileSync(path.join(d, 'answer'), answer + '\n'); this.grant([actor, name, ['/bin/sh', s, d, this.log]])
    const file = f => path.join(d, f)
    return { runs: () => fs.existsSync(file('runs')) ? fs.readFileSync(file('runs'), 'utf8').trim().split('\n').length : 0, stdin: () => fs.readFileSync(file('stdin'), 'utf8'), logThen: () => fs.readFileSync(file('log-then')), hold: () => fs.writeFileSync(file('wait'), ''), go: () => fs.writeFileSync(file('go'), ''), started: () => until(() => fs.existsSync(file('started')), 'the command to start') }
  }
  start(o) { if (this.gone) throw Error('this check has ended'); this.conns++; const s = new Skai(this, o); this.runs.push(s); return s }
  open(o) { return this.start(o) }
  // With a Studio of ours. `options` are those of studio.js.
  async openStudio(options = {}, o = {}) {
    let s; const server = net.createServer(c => { const t = new StudioConn(s, c); s.studios.push(t); s.arrivals.splice(0).forEach(f => f()) }); this.servers.push(server); await new Promise((yes, no) => server.on('error', no).listen(0, '127.0.0.1', yes)); server.unref()
    s = this.start({ ...o, port: server.address().port, options }); return s
  }
  child(name) { const w = new World(this, this.case + (name ? '/' + name : ''), this.statement); this.children.push(w); return w }
  size() { return fs.existsSync(this.log) ? fs.statSync(this.log).size : 0 }
  bytes() { return fs.readFileSync(this.log) }
  audit() { return L.audit(this.bytes(), this) }
  note(t) { this.notes.push(t) }
  // One case for each reading of a sentence that has several: what each would give, beside what was met.
  readings(spec, input, output, readings) { for (const [name, would] of Object.entries(readings)) record(this, `reading: ${name}`, input, would, spec); record(this, 'met', input, output, spec) }
  tool(name, file = this.log, { quiet } = {}) {
    const r = spawnSync(BIN, [name, file], { encoding: 'utf8', timeout: 40000, maxBuffer: 1 << 28 }); if (!quiet && !this.quiet) record(this, name, { log: fs.existsSync(file) ? fs.readFileSync(file, 'utf8') : null }, { code: r.status, stdout: r.stdout, stderr: r.stderr })
    assert.equal(r.signal, null, `${name} ended by ${r.signal}`); return { code: r.status, stderr: r.stderr, stdout: r.stdout, lines: () => r.stdout.split('\n').filter(Boolean).map(l => JSON.parse(l)) }
  }
  // verify, which must change nothing.
  verify(file = this.log, o) {
    const was = fs.readFileSync(file), beside = fs.readdirSync(path.dirname(file)).sort(), r = this.tool('verify', file, o); assert.ok(fs.readFileSync(file).equals(was), 'verify changes nothing'); assert.deepEqual(fs.readdirSync(path.dirname(file)).sort(), beside, 'verify leaves no file')
    const lines = r.lines(), sum = lines.pop(); assert.ok(sum && only(sum, ['checked', 'differ', 'broken', 'stopped', 'inconclusive', 'open']) && Array.isArray(sum.open), `the last line of verify: ${short(sum)} ${r.stderr}`)
    const differ = lines.filter(l => only(l, ['n', 'recorded', 'again'])), broken = lines.filter(l => only(l, ['n', 'broken'])), inconclusive = lines.filter(l => only(l, ['n', 'inconclusive']))
    assert.equal(differ.length + broken.length + inconclusive.length, lines.length, `every line of verify has a documented form: ${short(r.stdout)}`); assert.deepEqual([count(sum.differ), count(sum.inconclusive)], [differ.length, inconclusive.length], 'the counts are of the lines'); assert.equal(count(sum.broken) > 0, broken.length > 0, 'broken counts the lines')
    assert.equal(r.code, differ.length + broken.length ? 1 : inconclusive.length ? 2 : 0, 'verify exits 1 if any differ or are broken, else 2 if any are inconclusive, else 0'); return { ...sum, differ, broken, inconclusive, code: r.code }
  }
  sound(file) { const v = this.verify(file); assert.equal(v.code, 0, `verify should find nothing: ${short([...v.differ, ...v.broken, ...v.inconclusive])}`); return v }
  // Everything answered, in any run, against what we read in the log.
  settle() {
    if (this.altered || !fs.existsSync(this.log)) return
    const all = this.runs.flatMap(s => [s, ...s.studios]); for (const c of all) assert.deepEqual(c.problems, [], `every answer on ${c.name} has a documented form`)
    const a = this.audit()
    for (const s of this.runs) for (const c of [s, ...s.studios]) {
      for (const name of c.names) {
        const z = a.sessions.get(name), g = s.granted, H = a.H; assert.ok(z, `the session ${name} is in the log`); assert.equal(z.studio, c !== s)
        assert.equal(z.life.actor, s.actor); assert.deepEqual([...z.life.edits].sort(), [...new Set(g.filter(x => 'edit' in x).map(x => x.actor + '\n' + x.edit))].sort(), 'the edits of the configuration'); assert.deepEqual([...z.life.commands.keys()].sort(), g.filter(x => 'command' in x).map(x => x.actor + '\n' + x.name).sort(), 'the commands of the configuration')
        for (const x of g) if ('command' in x) assert.deepEqual(H(z.life.commands.get(x.actor + '\n' + x.name)).value, { command: x.command, name: x.name }); for (const k in s.sources) assert.equal(H(z.life.cores.get(k))?.value.source, s.sources[k], `the source of ${k}`); for (const k of ['canvas', 'outbox']) assert.ok(z.life.cores.has(k), `${k} is built in`)
        assert.deepEqual(z.life.studio && H(z.life.studio).value, s.program ? { studio: s.program } : null)
      }
      for (const r of c.acts) {
        const { id, ...got } = r, want = a.answers.get(id); assert.ok(want, `answered, but not in the log: ${short(r)}`)
        if ('unresolved' in got) { const m = a.log.crossings[got.unresolved - 1]; assert.ok(got.act === want.act && m && 'after' in m && !('z' in m), `unresolved names a started crossing: ${short(r)}`) } else assert.deepEqual(got, want, `the answer to ${id} is what the log says`)
      }
      for (const v of c.views) checkView(v, a, c)
      const early = this.toldLate(c, s, a); assert.deepEqual(early, [], 'the answer to an act is always told before any view, on the same connection, whose state has the act in it')
    }
    for (const m of a.missing) { const c = all.find(c => c.names.has(m.session)); assert.ok(!c || m.at >= c.closedAt, `entry ${m.entry} should have had a view for ${m.view}`) }
    return a
  }
  // The acts asked for first on this connection, in this run, that a view had before their answer was told.
  toldLate(c, s, a) {
    const old = new Set(a.log.entries.filter(e => e.at < s.from).flatMap(e => e.crossings).map(x => x.id)), done = new Set(), late = []
    for (const { view, answer } of c.told) if (answer) { if (!('unresolved' in answer)) done.add(answer.id) } else for (const { n } of L.fold(a.log, view.state).acts) { const { id } = a.byN.get(n); if (this.asked.get(id) === c && !old.has(id) && !done.has(id)) late.push({ act: n, view: view.view }) }
    return late
  }
  async destroy() {
    this.gone = true; for (const c of this.children) await c.destroy()
    for (const s of this.runs) { if (!s.exit) { killGroup(s.child); await within(s.exited, 2000) } for (const t of s.studios) t.socket.destroy() } for (const s of this.servers) s.close()
    fs.rmSync(this.dir, { recursive: true, force: true, maxRetries: 3, retryDelay: 50 }); dirs.delete(this.dir)
  }
}

// A view, against the log.
function checkView(v, a, c) {
  const r = a.views.get(v.view); assert.ok(r, `the view ${v.view} is not in the log`); assert.ok(!c || c.names.has(v.session), `${v.session} is not of this connection`)
  assert.deepEqual([v.session, v.state, v.base, v.core], [r.session, r.state, r.base, r.core], `the view ${v.view} says what was prepared`)
  const want = L.expected(a.log, r.to, r.state, r.baseState), got = { ...v.handles }
  assert.deepEqual(v.places, want.places, `the places of view ${v.view}, by rank`); assert.deepEqual(v.mine, want.mine, `mine of view ${v.view}`)
  for (const h of want.loose) { if (h in got) assert.deepEqual(got[h], a.H(h)); delete got[h] }
  // What a page has already may be left out of a patch. Whether it had it is seen when a page applies it.
  if (r.base) for (const h in want.handles) got[h] ??= want.handles[h]
  assert.deepEqual(got, want.handles, 'handles has the contents and everything under them, and stops at a state')
}
const places = r => new Map(r.places.map(([p, h]) => [p, h]))
const shown = r => r.places.map(([p, h]) => [p, h])
const content = (r, place) => { const h = places(r).get(place); assert.ok(h, `${place} should be shown, received ${short(r.places)}`); return r.handles[h] }
const sameView = (a, b) => { const cut = ({ id, view, session, base, ...v }) => v; assert.deepEqual(cut(a), cut(b)) }

function check(slug, statement, fn, { ms = 45000 } = {}) {
  assert.match(slug, /^[a-z0-9]+(-[a-z0-9]+)*$/)
  it(`${statement} [${slug}]`, { timeout: ms + 10000 }, async t => {
    const w = new World(null, slug, statement); let timer
    try {
      const work = (async () => { await fn(w); for (const x of [w, ...w.children]) x.settle() })(); work.catch(() => {})
      await Promise.race([work, new Promise((_, no) => { timer = setTimeout(() => no(Error(`not finished within ${ms} ms`)), ms) })])
    } catch (e) {
      const s = e.run || [w, ...w.children].flatMap(x => x.runs).at(-1); if (s) e.message += `\n  last run: ${s.transcript()}`; throw e
    } finally {
      clearTimeout(timer); const keep = w.keep || w.log; if (LOGS && fs.existsSync(keep)) { fs.mkdirSync(LOGS, { recursive: true }); fs.copyFileSync(keep, path.join(LOGS, slug + '.log')) }
      for (const n of new Set(w.notes)) t.diagnostic(`${slug}: ${n}`); await w.destroy()
    }
  })
}

// Runs one(n) for n = 1, 2, 3… two at a time, until one of them was not killed.
async function everyStep(one, { batch = 2, max = 600 } = {}) {
  for (let n = 1; n <= max; n += batch) {
    const ended = await Promise.all(Array.from({ length: batch }, (_, i) => one(n + i).catch(e => { e.message = `with -crash-at ${n + i}: ${e.message}`; throw e })))
    const i = ended.indexOf(true); if (i >= 0) return n + i - 1
  }
  throw Error(`every -crash-at up to ${max} was killed`)
}
async function until(f, what, ms = 5000) { const end = Date.now() + ms; do { if (await f()) return; await sleep(10) } while (Date.now() < end); throw Error(`expected ${what} within ${ms} ms`) }
const count = v => Array.isArray(v) ? v.length : v
const stroke = (i = 0) => ({ value: { points: [[i, 0.1], [i + 0.30000000000000004, -7.25], [i + 3, 1e-7]], color: '#1a2B3c', size: 2.5 } })
const nameOf = made => hash(made.value, made.parts ?? [])
const erase = (l, parts) => ({ value: { erase: l }, parts }), combine = (l, parts, as) => ({ value: { combine: l, as }, parts }), undo = n => ({ value: { undo: n } })

module.exports = { ...L, check, World, everyStep, until, stroke, erase, combine, undo, nameOf, places, shown, content, sameView, isHandle, sleep, within, record, assert, fs, path, BIN, count, SCENE, killGroup }
