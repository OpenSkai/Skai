'use strict'
// Black-box driver for the skai executable. It knows only what SPEC.md documents.
// Adapted from the V6 suite's harness.
const { describe, it } = require('node:test')
const assert = require('node:assert/strict')
const { spawn, execFileSync } = require('node:child_process')
const { randomUUID, createHash } = require('node:crypto')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const customApps = require('./apps.js')

const BIN = path.resolve(process.env.SKAI_BIN)
const APPS = path.resolve(process.env.SKAI_APPS)
// The spec does not name the shipped application, only its root.
const CANVAS = fs.readdirSync(APPS).find(d => { try { return JSON.parse(fs.readFileSync(path.join(APPS, d, 'app.json'))).root === 'canvas' } catch { return false } })
if (!CANVAS) throw Error(`expected an application with root "canvas" in ${APPS}`)
const REQUEST_MS = Number(process.env.SKAI_REQUEST_TIMEOUT_MS || 10000)
const sleep = ms => new Promise(r => setTimeout(r, ms))
// Resolves to null after ms, without keeping the suite alive for the timer.
const within = (promise, ms) => Promise.race([promise, new Promise(r => setTimeout(r, ms, null).unref())])
const uuid = () => randomUUID()
const short = (v, n = 400) => { const s = typeof v === 'string' ? v : JSON.stringify(v); return s === undefined ? 'undefined' : s.length > n ? s.slice(0, n) + '…' : s }

// Canonical JSON: sorted keys, no spaces, -0 as 0. JSON.stringify already writes -0 as 0.
const canonical = v => Array.isArray(v) ? `[${v.map(canonical)}]` : v && typeof v === 'object'
  ? `{${Object.keys(v).sort().map(k => JSON.stringify(k) + ':' + canonical(v[k]))}}` : JSON.stringify(v)
const hash = ({ definition, value }) => 'h/' + createHash('sha256').update(canonical({ definition, value })).digest('hex')
const handleOf = (producer, dependencies, value) => hash({ definition: { producer, dependencies }, value })

const refused = r => r?.value?.status === 'failed'
const fail = (r, why = 'request') => assert.ok(refused(r), `${why}: expected a refusal, received ${short(r)}`)
const is = (r, expected, why) => assert.deepEqual(r?.value, expected, `${why}: expected ${short(expected)}, received ${short(r?.value)}`)
const same = (r, original, why) => assert.deepEqual({ ...r, saved: 0 }, { ...original, saved: 0 }, `${why}: expected exactly the original reply ${short(original)}, received ${short(r)}`)
function changed(r, why, nullable) {
  assert.deepEqual(Object.keys(r.value || {}).sort(), ['handle', 'status'], `${why}: expected {"status":"ok","handle"}, received ${short(r)}`)
  assert.equal(r.value.status, 'ok', short(r))
  if (!(nullable && r.value.handle === null)) assert.match(String(r.value.handle), /^h\/[0-9a-f]{64}$/, `${why}: ${short(r)}`)
  return r.value.handle
}

const live = new Set()
const killGroup = child => { try { process.kill(-child.pid, 'SIGKILL') } catch {} }
process.on('exit', () => { for (const c of live) killGroup(c) })

// One running supervisor.
class Skai {
  constructor(world, { crashAt, lose, stats, wrap } = {}) {
    this.world = world
    this.replies = []      // every parsed reply, in arrival order
    this.problems = []     // protocol violations seen in any reply
    this.lines = []        // transcript for failure messages
    this.stderr = ''
    this.waiting = new Map()  // id -> resolvers in the order sent
    this.unclaimed = new Map()
    this.sent = new Map()
    this.exit = null
    this.known = new Map()
    const args = ['-journal', world.journal, '-apps', world.apps]
    if (crashAt) args.push('-crash-at', String(crashAt))
    if (lose) args.push('-lose-unflushed')
    if (stats) args.push('-stats', stats)
    this.args = args
    const [cmd, argv] = wrap ? wrap(BIN, args) : [BIN, args]
    // Its own process group, so cleanup also reaches program processes.
    this.child = spawn(cmd, argv, { stdio: ['pipe', 'pipe', 'pipe'], detached: true, cwd: world.dir })
    live.add(this.child)
    this.child.stdin.on('error', () => {})
    this.child.stderr.on('data', d => { this.stderr = (this.stderr + d).slice(-20000) })
    this.exited = new Promise(resolve => {
      this.child.on('error', e => { this.stderr += `spawn: ${e.message}`; this.exit ??= { code: -1, signal: null }; this.#drain(); resolve(this.exit) })
      const ended = (code, signal) => {
        if (this.exit) return
        this.exit = { code, signal }
        this.lines.push(`-- exit code=${code} signal=${signal}`)
        if (!this.keepGroup) killGroup(this.child)
        live.delete(this.child)
        this.#drain()
        resolve(this.exit)
      }
      // 'close' waits for stdout to drain. A leaked child could hold the pipe
      // open for ever, so fall back shortly after 'exit'.
      this.child.on('close', ended)
      this.child.on('exit', (code, signal) => setTimeout(() => ended(code, signal), 1500).unref())
    })
    // Not readline: it also splits on U+2028, which is legal inside JSON.
    let rest = ''
    this.child.stdout.setEncoding('utf8').on('data', d => {
      const lines = (rest + d).split('\n'); rest = lines.pop()
      for (const line of lines) this.#line(line)
    }).on('end', () => { if (rest) this.lines.push('< (cut short) ' + short(rest)) })
  }
  #drain() {
    for (const list of this.waiting.values()) for (const f of list) f(null)
    this.waiting.clear()
  }
  #line(line) {
    this.lines.push('< ' + short(line))
    let r
    try { r = JSON.parse(line) } catch { this.problems.push(`stdout line is not JSON: ${short(line)}`); return }
    this.#shape(r)
    this.replies.push(r)
    const list = this.waiting.get(r?.id)
    if (list?.length) list.shift()(r)
    else this.unclaimed.set(r?.id, [...(this.unclaimed.get(r?.id) || []), r])
  }
  #shape(r) {
    const bad = why => this.problems.push(`${why} in reply ${short(r)}`)
    if (!r || typeof r !== 'object') return bad('not an object')
    if (!this.sent.has(r.id)) bad('id was never sent')
    else if (this.sent.get(r.id) !== undefined && r.op !== this.sent.get(r.id)) bad(`op should echo ${this.sent.get(r.id)}`)
    if (typeof r.saved !== 'boolean') bad('"saved" is not a boolean')
    if (!('value' in r)) bad('value is missing')
    if (Object.keys(r).some(k => !['id', 'op', 'saved', 'value'].includes(k))) bad('an undocumented field')
    if (r.value?.status === 'failed' && !(typeof r.value.error === 'string' && r.value.error)) bad('a refusal needs an error')
  }
  raw(text) { this.lines.push('> ' + short(text)); this.child.stdin.write(text + '\n') }
  // Sends without waiting. Resolves to the reply, or null if the process ended first.
  send(op, args, { id = uuid(), by, ms } = {}) { return this.sendLine({ id, op, args, ...(by !== undefined && { by }) }, ms) }
  sendLine(message, ms = REQUEST_MS) {
    const { id, op } = message
    if (this.exit) return Promise.resolve(null)
    this.sent.set(id, this.sent.has(id) && this.sent.get(id) !== op ? undefined : op)
    const p = this.next(id, ms, op)
    this.raw(JSON.stringify(message))
    return p
  }
  next(id, ms = REQUEST_MS, what = 'request') {
    const early = this.unclaimed.get(id)
    if (early?.length) return Promise.resolve(early.shift())
    return new Promise((resolve, reject) => {
      let settle
      const timer = setTimeout(() => {
        const list = this.waiting.get(id) || []
        const i = list.indexOf(settle); if (i >= 0) list.splice(i, 1)
        reject(Error(`expected a reply to ${what} ${id} within ${ms} ms, received none`))
      }, ms)
      settle = v => { clearTimeout(timer); resolve(v) }
      this.waiting.set(id, [...(this.waiting.get(id) || []), settle])
    })
  }
  // Same, but the process ending first is a failure.
  async ask(op, args, options) {
    const r = await this.send(op, args, options)
    assert.ok(r, `expected a reply to ${op} ${short(args)}, but the supervisor exited: ${JSON.stringify(this.exit)}`)
    return r
  }
  async mount(name = 'c', app = CANVAS) { is(await this.ask('mount', { name, app }), { status: 'mounted' }, `mount ${name}`) }
  dispatch(target, op, args = {}, options) { return this.ask('dispatch', { target, op, args }, options) }
  // These three must succeed and give the new handle (null only from undo).
  async do(op, args = {}, { target = 'c', ...options } = {}) { return changed(await this.dispatch(target, op, args, options), op) }
  async hold(handles, { target = 'c', ...options } = {}) { return changed(await this.ask('hold', { target, handles }, options), 'hold') }
  async undo({ target = 'c', ...options } = {}) { return changed(await this.ask('undo', { target }, options), 'undo', true) }
  // Places something and gives its item, which is the revision's handle.
  place(core, args, place, more = {}) { const { items, ...options } = more; return this.do('place', { core, args, ...(items && { items }), ...(place && { place }) }, options) }
  async state(name, target = 'c') {
    const r = await this.ask('state', { target, ...(name !== undefined && { name }) }), v = r.value
    assert.ok(v && 'handle' in v && 'state' in v && v.status !== 'failed', `expected {"handle","state"}, received ${short(r)}`)
    return v
  }
  async items(target = 'c') { return (await this.state(undefined, target)).state?.items ?? [] }
  async item(name, target) { const i = (await this.items(target)).find(x => x.item === name); assert.ok(i, `expected item ${name} on the canvas`); return i }
  // An observer's current handle and what it holds; both empty before its first revision.
  async observer(name = 'human', target = 'c') {
    const r = await this.ask('state', { target, name }), v = r.value
    if (refused(r) || !v?.handle) return { handle: null, holds: [] }
    const holds = v.state?.holds
    assert.ok(Array.isArray(holds), `expected an observer's state to be {"holds":[…]}, received ${short(r)}`)
    return { handle: v.handle, holds }
  }
  // Reads a handle, and checks every time that it is the hash of its content.
  async read(handle, target = 'c') {
    const key = target + ' ' + handle
    if (this.known.has(key)) return this.known.get(key)
    const r = await this.ask('read', { target, handle }), v = r.value
    assert.ok(v && v.definition, `expected to read ${handle}, received ${short(r)}`)
    assert.deepEqual(Object.keys(v).sort(), ['definition', 'handle', 'value'], short(v))
    // Only a holder's revisions say what came before them. Which handles those are is checked where they are known.
    const { previous, ...rest } = v.definition
    assert.deepEqual(Object.keys(rest).sort(), ['dependencies', 'producer'], short(v))
    if ('previous' in v.definition) assert.ok(previous === null || /^h\/[0-9a-f]{64}$/.test(previous), `"previous" is a handle or null, received ${short(v)}`)
    assert.ok(!('previous' in v.definition && v.definition.producer === 'input@1'), `an input is not a holder's revision: ${short(v)}`)
    assert.equal(v.handle, handle, 'read must give the handle asked for')
    assert.equal(hash(v), handle, `the handle must be the hash of ${short(v)}`)
    this.known.set(key, v)
    return v
  }
  async unreadable(handle, why, target = 'c') { fail(await this.ask('read', { target, handle }), why) }
  // A holder's revisions from its current one back to the first, given first to last.
  async chain(handle, target = 'c') {
    const out = []
    for (let h = handle; h;) { const v = await this.read(h, target); assert.ok('previous' in v.definition, `a holder's revision needs "previous", received ${short(v)}`); out.push(h); h = v.definition.previous }
    return out.reverse()
  }
  // What an observer sees. `from` may be left out.
  async view({ from, target = 'c', ...options } = {}) {
    const r = await this.ask('view', { target, ...(from !== undefined && { from }) }, options), v = r.value
    assert.ok(!refused(r), `view: ${short(r)}`)
    assert.deepEqual(Object.keys(v).sort(), ['from', 'seen'], `expected {"from","seen"}, received ${short(r)}`)
    assert.ok(Array.isArray(v.seen), short(r))
    for (const e of v.seen) assert.ok(Object.keys(e).sort().join() === 'handle,mass,time' && Number.isSafeInteger(e.time) && e.time >= 0 && Number.isFinite(e.mass) && e.mass >= 0, `expected {"handle","time","mass"}, received ${short(e)}`)
    return v
  }
  // Everything reachable from these handles, dependencies before what uses them.
  async crawl(from, target = 'c') {
    const seen = new Map(), stack = [...from]
    while (stack.length) { const h = stack.pop(); if (!h || seen.has(h)) continue; const v = await this.read(h, target); seen.set(h, v); stack.push(...v.definition.dependencies, v.definition.previous) }
    return seen
  }
  // Orderly close. Returns the exit status without judging it.
  async end(ms = REQUEST_MS) {
    this.child.stdin.end()
    this.lines.push('-- stdin closed')
    const e = await within(this.exited, ms)
    assert.ok(e, `expected the supervisor to exit within ${ms} ms of stdin closing, it is still running`)
    return e
  }
  async close(ms) {
    const e = await this.end(ms)
    assert.deepEqual(e, { code: 0, signal: null }, `an orderly close must exit 0, received ${JSON.stringify(e)}`)
    this.sound()
  }
  async kill() { try { process.kill(this.child.pid, 'SIGKILL') } catch {} await this.exited }
  sound() { assert.deepEqual(this.problems, [], 'every reply must follow the documented envelope') }
  transcript() {
    return `skai ${this.args.slice(4).join(' ')} exit=${JSON.stringify(this.exit)}\n    ` + this.lines.slice(-14).join('\n    ') +
      (this.stderr ? `\n    stderr: ${this.stderr.slice(-600).trim().replaceAll('\n', '\n    ')}` : '')
  }
}

// One journal + applications directory, deleted when its check ends.
const dirs = new Set()
process.on('exit', () => { for (const d of dirs) fs.rmSync(d, { recursive: true, force: true }) })
for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.once(sig, () => process.exit(1))
class World {
  constructor() {
    this.dir = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), `skai-v7-checks-${process.pid}-`))
    dirs.add(this.dir)
    this.journal = path.join(this.dir, 'journal')
    this.apps = path.join(this.dir, 'apps')
    fs.cpSync(APPS, this.apps, { recursive: true, dereference: true })
    for (const [name, app] of Object.entries(customApps)) this.install(name, app)
    this.runs = []; this.children = []; this.notes = []
  }
  // files: path inside the application -> text
  install(name, { root = name, version = 1, files }) {
    this.file(name, 'app.json', JSON.stringify({ name, version, root }))
    for (const [f, text] of Object.entries(files)) this.file(name, f, text)
  }
  file(app, f, text) { const p = path.join(this.apps, app, f); fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, text) }
  // Parallel work may go on after its check has failed. It must not start anything new then.
  #alive() { if (this.gone) throw Error('this check has ended') }
  open(options) { this.#alive(); const s = new Skai(this, options); this.runs.push(s); return s }
  // Opens and mounts the canvas as "c", or our scripted application (lib/apps.js).
  async canvas(options) { const s = this.open(options); await s.mount(); return s }
  async lab(options) { const s = this.open(options); await s.mount('c', 'lab'); return s }
  child() { this.#alive(); const w = new World(); this.children.push(w); return w }
  fork() { const w = this.child(); if (fs.existsSync(this.journal)) fs.copyFileSync(this.journal, w.journal); return w }
  note(text) { this.notes.push(text) }
  size() { return fs.existsSync(this.journal) ? fs.statSync(this.journal).size : 0 }
  async destroy() {
    this.gone = true
    for (const c of this.children) await c.destroy()
    for (const s of this.runs) if (!s.exit) { killGroup(s.child); await within(s.exited, 2000) }
    fs.rmSync(this.dir, { recursive: true, force: true, maxRetries: 3, retryDelay: 50 })
    dirs.delete(this.dir)
  }
  lastRun() { return [...this.children.map(c => c.lastRun()).filter(Boolean), ...this.runs].at(-1) }
}

function suite(name, body) { describe(name, { concurrency: Number(process.env.SKAI_CONCURRENCY || 4) }, body) }

// One check: a name taken from the spec, its own world, a deadline and cleanup.
function check(name, options, fn) {
  if (typeof options === 'function') { fn = options; options = {} }
  const ms = options.ms || 40000
  it(name, { timeout: ms + 15000 }, async t => {
    const w = new World()
    let timer
    try {
      const deadline = new Promise((_, reject) => { timer = setTimeout(() => reject(Error(`check did not finish within ${ms} ms`)), ms) })
      const work = fn(w)
      work.catch(() => {})
      await Promise.race([work, deadline])
      for (const s of w.runs) s.sound()
    } catch (e) {
      const run = e.run || w.lastRun()
      if (run) e.message += `\n  last run: ${run.transcript()}`
      throw e
    } finally {
      clearTimeout(timer)
      for (const n of new Set(w.notes)) t.diagnostic(`${name}: ${n}`)
      await w.destroy()
    }
  })
}

// At most n heavy cases at once across the whole suite.
function limiter(n) {
  let free = n; const queue = []
  return async f => {
    if (free > 0) free--; else await new Promise(r => queue.push(r))
    try { return await f() } finally { const next = queue.shift(); if (next) next(); else free++ }
  }
}
const heavy = limiter(Number(process.env.SKAI_PARALLEL || 4))
const each = (list, f) => Promise.all(list.map((x, i) => heavy(() => f(x, i))))

// Runs one(n) for n = 1, 2, 3… until it reports a run that finished normally.
async function everyStep(one, { batch = 4, max = 2000 } = {}) {
  for (let n = 1; n <= max; n += batch) {
    const done = await each(Array.from({ length: batch }, (_, i) => n + i), async k => {
      try { return await one(k) } catch (e) { e.message = `with -crash-at ${k}: ${e.message}`; throw e }
    })
    const first = done.indexOf(true)
    if (first >= 0) return n + first
  }
  throw Error(`expected some -crash-at N up to ${max} to be past the end of the run; every one was killed`)
}
// Ends a -crash-at run. True if it finished normally, false if it was killed.
async function finished(s) {
  const e = await s.end()
  if (e.signal === 'SIGKILL') return false
  assert.deepEqual(e, { code: 0, signal: null }, `-crash-at must end in SIGKILL or a normal exit, received ${JSON.stringify(e)}`)
  return true
}

async function until(f, what, ms = 4000) {
  const end = Date.now() + ms; let last
  do { try { const v = await f(); if (v) return v } catch (e) { last = e } await sleep(25) } while (Date.now() < end)
  throw Error(`expected ${what} within ${ms} ms${last ? `: ${last.message}` : ''}`)
}
function descendants(pid) {
  const rows = execFileSync('ps', ['-axo', 'pid=,ppid=,stat='], { encoding: 'utf8' }).trim().split('\n').map(l => l.trim().split(/\s+/))
  const found = []; const walk = p => rows.forEach(([c, pp, st]) => { if (+pp === p && !st.startsWith('Z')) { found.push(+c); walk(+c) } })
  walk(pid); return found
}
const alive = pid => { try { process.kill(pid, 0); return true } catch (e) { return e.code === 'EPERM' } }

module.exports = { suite, check, everyStep, finished, each, heavy, refused, fail, is, same, changed, until, descendants, alive, within, uuid, short, assert, fs, path,
  canonical, hash, handleOf, BIN, APPS, CANVAS, killGroup }
