'use strict'
// Black-box driver for the skai executable. It knows only what SPEC.md documents.
// Adapted from the V7 suite's harness.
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
const manifest = d => { try { return JSON.parse(fs.readFileSync(path.join(APPS, d, 'app.json'))) } catch { return {} } }
const CANVAS = fs.readdirSync(APPS).find(d => manifest(d).root === 'canvas')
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
// The name of a handle: the hash of its value and parts, and of nothing else.
const hash = (value, parts = []) => 'h/' + createHash('sha256').update(canonical({ parts, value })).digest('hex')
// The name of an output, whose parts may themselves be spelled out.
const nameOf = x => typeof x === 'string' ? x : hash(x.value, x.parts.map(nameOf))
const actorHandle = name => hash({ actor: name })
const coreHandle = (core, app = manifest(CANVAS).name, version = manifest(CANVAS).version) => hash({ core, app, version })
const runHandle = (f, input, output) => hash('run', [f, input, output])
const isHandle = h => typeof h === 'string' && /^h\/[0-9a-f]{64}$/.test(h)

const refused = r => r?.value?.status === 'failed'
const fail = (r, why = 'request') => assert.ok(refused(r), `${why}: expected a refusal, received ${short(r)}`)
const is = (r, expected, why) => assert.deepEqual(r?.value, expected, `${why}: expected ${short(expected)}, received ${short(r?.value)}`)
const same = (r, original, why) => assert.deepEqual({ ...r, saved: 0 }, { ...original, saved: 0 }, `${why}: expected exactly the original reply ${short(original)}, received ${short(r)}`)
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
    this.roots = new Map(); this.cores = new Map()  // by target: the root's name, its core's handle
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
  // Notes the root's name and its core's handle, as the application's own files give them.
  meet(name, app) { const m = JSON.parse(fs.readFileSync(path.join(this.world.apps, app, 'app.json'))); this.roots.set(name, m.root); this.cores.set(name, coreHandle(m.root, m.name, m.version)) }
  async mount(name = 'c', app = CANVAS) { this.meet(name, app); is(await this.ask('mount', { name, app }), { status: 'mounted' }, `mount ${name}`) }
  // Asks for a frame, and checks that it says which names were asked for.
  async frame({ by = 'human', of, target = 'c' } = {}) {
    const r = await this.ask('frame', { target, ...(of && { of }) }, { by }), h = r.value?.handle
    assert.ok(isHandle(h) && Object.keys(r.value).length === 1, `expected {"handle"} for a frame, received ${short(r)}`)
    const f = await this.read(h, target)
    assert.deepEqual(f.value, { frame: of ?? [this.roots.get(target), by] }, 'a frame says which names it is of')
    assert.equal(f.parts.length, f.value.frame.length + 1, 'a frame has its actor, then one part for each name'); assert.equal(f.parts[0], actorHandle(by), 'the first part of a frame is the actor it was given to')
    return h
  }
  // Sends one act, as it is. The reply is not judged, except for its form.
  async act(output, { frame, target = 'c', ...options } = {}) {
    const r = await this.ask('act', { target, frame, output }, options), v = r.value
    if (refused(r)) return r
    assert.deepEqual(Object.keys(v).sort(), v.status === 'landed' ? ['handle', 'status'] : ['handle', 'status', 'why'], `the form of a reply to act, received ${short(r)}`)
    assert.ok(['landed', 'lost'].includes(v.status) && isHandle(v.handle), short(r))
    if (v.status === 'lost') assert.equal(typeof v.why, 'string', short(r))
    return r
  }
  // One act from a frame (a new one if left out), with everything the spec says is
  // recorded about it recomputed here and read back. Nothing else may act meanwhile.
  async step(output, { by = 'human', frame, target = 'c', id } = {}) {
    output = JSON.parse(JSON.stringify(output))
    const now = await this.frame({ by, target }), [me, root, work] = (await this.read(now, target)).parts; frame ??= now
    const r = await this.act(output, { frame, by, target, id })
    if (refused(r)) { assert.equal(await this.frame({ by, target }), now, 'a refused act changes nothing'); return { status: 'refused', why: r.value.error, frame, root, reply: r } }
    const { status, handle, why } = r.value, made = nameOf(output), act = runHandle(actorHandle(by), frame, made), input = hash('act', [root, act])
    const landing = runHandle(this.cores.get(target), input, handle), after = hash('work', [work, handle])
    for (const h of [actorHandle(by), frame, made, act, input, landing, after]) await this.read(h, target)
    const outcome = await this.read(handle, target)
    if (status === 'landed') {
      assert.equal(outcome.parts[0], root, 'the first part of a version is the one before it'); assert.ok(outcome.parts.includes(act), `a version has its act among its parts, received ${short(outcome)}`)
    } else { assert.deepEqual(outcome.value, { lost: why }); assert.equal(outcome.parts[0], act, 'a lost handle is made of the act first') }
    const next = await this.read(await this.frame({ by, target }), target)
    assert.deepEqual(next.parts, [me, status === 'landed' ? handle : root, after], 'the next frame: the root\'s current handle and the actor\'s work')
    return { status, handle, why, now: status === 'lost' ? outcome.parts.slice(1) : [], act, frame, input, landing, root, reply: r }
  }
  // Must land; gives the new version.
  async land(output, options) { const r = await this.step(output, options); assert.equal(r.status, 'landed', `expected ${short(output)} to land, received ${short(r.reply)}`); return r.handle }
  // Must be lost, and the root must stay as it was.
  async lose(output, options, why = '') { const was = await this.state(undefined, options?.target), r = await this.step(output, options); assert.equal(r.status, 'lost', `${why}: expected ${short(output)} to be lost, received ${short(r.reply)}`); assert.deepEqual(await this.state(undefined, options?.target), was); return r }
  // Must not land, whether lost or refused. The spec leaves open which.
  async miss(output, options, why = '') { const was = await this.state(undefined, options?.target), r = await this.step(output, options); assert.notEqual(r.status, 'landed', `${why}: ${short(output)} landed`); assert.deepEqual(await this.state(undefined, options?.target), was); return r }
  // Must be refused.
  async refuse(output, options, why = '') { const r = await this.step(output, options); assert.equal(r.status, 'refused', `${why}: expected ${short(output)} to be refused, received ${short(r.reply)}`); return r }
  async state(handle, target = 'c') {
    const r = await this.ask('state', { target, ...(handle && { handle }) }), v = r.value
    assert.deepEqual(Object.keys(v ?? {}).sort(), ['handle', 'state'], `expected {"handle","state"}, received ${short(r)}`)
    if (handle) assert.equal(v.handle, handle)
    return v
  }
  async items(handle, target) { const { state } = await this.state(handle, target); assert.deepEqual(Object.keys(state), ['items'], short(state)); return state.items.map(i => ({ ...i, gone: i.gone ?? false })) }
  // Those that are on the canvas: `items` also lists what is gone.
  async live(handle, target) { return (await this.items(handle, target)).filter(i => !i.gone) }
  async item(name, target) { const i = (await this.items(undefined, target)).find(x => x.item === name); assert.ok(i, `expected item ${name} on the canvas`); return i }
  // The current handle of an actor's work.
  async work(by = 'human', target) { return (await this.read(await this.frame({ by, target }), target)).parts[2] }
  // Reads a handle, and checks every time that its name is the hash of its content.
  async read(handle, target = 'c') {
    const key = target + ' ' + handle
    if (this.known.has(key)) return this.known.get(key)
    const r = await this.ask('read', { target, handle }), v = r.value
    assert.deepEqual(Object.keys(v ?? {}).sort(), ['handle', 'parts', 'value'], `expected to read ${handle}, received ${short(r)}`)
    assert.equal(v.handle, handle, 'read must give the handle asked for')
    assert.ok(Array.isArray(v.parts) && v.parts.every(isHandle), `parts are names of handles, received ${short(v)}`)
    assert.equal(hash(v.value, v.parts), handle, `the name must be the hash of ${short(v)}`)
    this.known.set(key, v)
    return v
  }
  async unreadable(handle, why, target = 'c') { fail(await this.ask('read', { target, handle }), why) }
  // Everything reachable from these handles.
  async crawl(from, target = 'c') {
    const seen = new Map(), stack = [...from]
    while (stack.length) { const h = stack.pop(); if (seen.has(h)) continue; const v = await this.read(h, target); seen.set(h, v); stack.push(...v.parts) }
    return seen
  }
  // The root's versions from its beginning to this one.
  async chain(handle, target = 'c') {
    const out = []
    for (let h = handle; h;) { out.push(h); h = (await this.read(h, target)).parts[0] }
    return out.reverse()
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
    this.dir = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), `skai-v8-checks-${process.pid}-`))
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

module.exports = { suite, check, everyStep, finished, each, heavy, refused, fail, is, same, until, descendants, alive, within, uuid, short, assert, fs, path,
  canonical, hash, nameOf, actorHandle, coreHandle, runHandle, isHandle, BIN, APPS, CANVAS, killGroup }
