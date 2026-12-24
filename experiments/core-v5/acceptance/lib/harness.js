'use strict'
// Black-box driver for the skai executable. It knows only what SPEC.md documents.
const { describe, it } = require('node:test')
const assert = require('node:assert/strict')
const { spawn, execFileSync } = require('node:child_process')
const { randomUUID } = require('node:crypto')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const customPrograms = require('./programs.js')

const BIN = path.resolve(process.env.SKAI_BIN)
const PROGRAMS = path.resolve(process.env.SKAI_PROGRAMS)
const REQUEST_MS = Number(process.env.SKAI_REQUEST_TIMEOUT_MS || 10000)
const sleep = ms => new Promise(r => setTimeout(r, ms))
const uuid = () => randomUUID()
const short = (v, n = 400) => { const s = typeof v === 'string' ? v : JSON.stringify(v); return s === undefined ? 'undefined' : s.length > n ? s.slice(0, n) + '…' : s }

const live = new Set()
const killGroup = child => { try { process.kill(-child.pid, 'SIGKILL') } catch {} }
process.on('exit', () => { for (const c of live) killGroup(c) })

// One running supervisor.
class Skai {
  constructor(world, { crashAt, lose, delay, stats, programs, wrap } = {}) {
    this.world = world
    this.replies = []      // every parsed reply, in arrival order
    this.changed = []      // every "changed" message
    this.stream = []       // both, in arrival order
    this.problems = []     // protocol violations seen in any reply
    this.lines = []        // transcript for failure messages
    this.stderr = ''
    this.waiting = new Map()  // id -> resolvers in the order sent
    this.unclaimed = new Map()
    this.sent = new Map()
    this.exit = null
    const args = ['-project', world.project, '-journal', world.journal, '-programs', programs || world.programs]
    if (delay) args.push('-think-delay', delay)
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
    this.stream.push(r)
    if (r?.op === 'changed' && !('id' in r)) {
      const whole = v => Number.isSafeInteger(v) && v >= 0
      if (typeof r.name !== 'string' || typeof r.saved !== 'boolean' || !r.revisions || !Object.values(r.revisions).every(whole)) this.problems.push(`malformed changed message ${short(r)}`)
      this.changed.push(r); return
    }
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
    const a = r.args
    if (typeof a?.handle !== 'string' || !a.handle) bad('args.handle is not a string')
    if (typeof a?.definition?.producer !== 'string') bad('args.definition.producer is not a string')
    if (!Array.isArray(a?.definition?.dependencies)) bad('args.definition.dependencies is not an array')
    if (typeof a?.definition?.output !== 'string') bad('args.definition.output is not a string')
    if (!a || !('value' in a)) bad('args.value is missing')
  }
  raw(text) { this.lines.push('> ' + short(text)); this.child.stdin.write(text + '\n') }
  // Sends without waiting. Resolves to the reply, or null if the process ended first.
  send(op, args, id = uuid(), ms = REQUEST_MS) { return this.sendLine({ id, op, args }, ms) }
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
  async ask(op, args, id, ms) {
    const r = await this.send(op, args, id, ms)
    assert.ok(r, `expected a reply to ${op} ${short(args)}, but the supervisor exited: ${JSON.stringify(this.exit)}`)
    return r
  }
  // options: id, view (a list of names, beside target), ms
  dispatch(target, op, args = {}, { id, view, ms } = {}) { return this.ask('dispatch', { target, op, args, ...(view && { view }) }, id, ms) }
  trySend(target, op, args = {}, { id, view, ms } = {}) { return this.send('dispatch', { target, op, args, ...(view && { view }) }, id, ms) }
  async mount(name, program = name, bind) {
    const r = await this.ask('mount', { name, program, ...(bind && { with: bind }) })
    assert.equal(val(r).status, 'mounted', `expected ${name} to mount, received ${short(r)}`)
    assert.ok(Number.isSafeInteger(val(r).revision), `mount result needs a revision, received ${short(r)}`)
    assert.ok(['ok', 'conflict'].includes(val(r).copy), `mount result needs copy ok or conflict, received ${short(r)}`)
    return val(r)
  }
  async canvas(name = 'canvas') { await this.mount('think'); return this.mount(name, 'pencils', { think: 'think' }) }
  // Runs a scripted request on one of our `tree` programs (lib/programs.js).
  run(target, steps, end, options) { return this.dispatch(target, 'run', { do: steps, end }, options) }
  // What a view shows of each name, through a program that echoes its view.
  async look(...names) {
    if (!this.eye) { await this.mount('eye', 'tree'); this.eye = true }
    const r = await this.dispatch('eye', 'see', {}, { view: names }); const v = val(r).view
    assert.ok(Array.isArray(v) && v.length === names.length, `expected a view of ${names}, received ${short(r)}`)
    for (const e of v) assert.ok(Array.isArray(e.changes) && e.revision === e.changes.length, `a view entry needs matching revision and changes, received ${short(e)}`)
    return Object.fromEntries(names.map((n, i) => [n, { ...v[i], values: v[i].changes.map(c => c.value) }]))
  }
  // Revisions by name; an instance that does not exist (yet) counts as null.
  async revs(...names) {
    const out = []
    for (const n of names) {
      if (!this.eye) { await this.mount('eye', 'tree'); this.eye = true }
      const r = await this.dispatch('eye', 'see', {}, { view: [n] })
      if (refused(r)) out.push(null); else out.push(val(r).view[0].revision)
    }
    return out
  }
  // Orderly close. Returns the exit status without judging it.
  async end(ms = REQUEST_MS) {
    this.child.stdin.end()
    this.lines.push('-- stdin closed')
    const e = await Promise.race([this.exited, sleep(ms).then(() => null)])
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
    return `skai ${this.args.slice(6).join(' ')} exit=${JSON.stringify(this.exit)}\n    ` + this.lines.slice(-14).join('\n    ') +
      (this.stderr ? `\n    stderr: ${this.stderr.slice(-600).trim().replaceAll('\n', '\n    ')}` : '')
  }
}

// One project + journal + programs directory, deleted when its check ends.
const dirs = new Set()
process.on('exit', () => { for (const d of dirs) fs.rmSync(d, { recursive: true, force: true }) })
for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.once(sig, () => process.exit(1))
class World {
  constructor(custom = []) {
    this.dir = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), `skai-v5-checks-${process.pid}-`))
    dirs.add(this.dir)
    this.project = path.join(this.dir, 'project')
    this.journal = path.join(this.dir, 'journal')
    fs.mkdirSync(this.project)
    this.programs = path.join(this.dir, 'programs')
    fs.cpSync(PROGRAMS, this.programs, { recursive: true, dereference: true })
    for (const name of ['tree', 'wired', 'outer', 'pair', ...custom]) this.install(name)
    this.runs = []
    this.children = []
    this.notes = []
  }
  install(name, spec = customPrograms[name]) {
    const dir = path.join(this.programs, name)
    fs.mkdirSync(dir, { recursive: true })
    fs.writeFileSync(path.join(dir, 'program.json'), JSON.stringify({ name, version: 1, ...spec.manifest }))
    fs.writeFileSync(path.join(dir, 'core.js'), spec.source)
  }
  open(options) { const s = new Skai(this, options); this.runs.push(s); return s }
  child(custom) { const w = new World(custom); this.children.push(w); return w }
  // A second world starting from this one's files.
  fork() {
    const w = this.child()
    fs.rmSync(w.programs, { recursive: true }); fs.cpSync(this.programs, w.programs, { recursive: true })
    if (fs.existsSync(this.journal)) fs.copyFileSync(this.journal, w.journal)
    fs.cpSync(this.project, w.project, { recursive: true })
    return w
  }
  note(text) { this.notes.push(text) }
  copyPath(name) { return path.join(this.project, `${name}.skai.json`) }
  copy(name) {
    const p = this.copyPath(name)
    assert.ok(fs.existsSync(p), `expected ${name}.skai.json in the project, found ${short(fs.readdirSync(this.project))}`)
    return JSON.parse(fs.readFileSync(p, 'utf8'))
  }
  size() { return fs.existsSync(this.journal) ? fs.statSync(this.journal).size : 0 }
  async destroy() {
    for (const c of this.children) await c.destroy()
    for (const s of this.runs) if (!s.exit) { killGroup(s.child); await Promise.race([s.exited, sleep(2000)]) }
    fs.rmSync(this.dir, { recursive: true, force: true, maxRetries: 3, retryDelay: 50 })
    dirs.delete(this.dir)
  }
  lastRun() { return [...this.children.map(c => c.lastRun()).filter(Boolean), ...this.runs].at(-1) }
}

function suite(name, body) { describe(name, { concurrency: Number(process.env.SKAI_CONCURRENCY || 4) }, body) }

// One check: a name taken from the spec, its own world, a deadline and cleanup.
function check(name, options, fn) {
  if (typeof options === 'function') { fn = options; options = {} }
  const ms = options.ms || 45000
  it(name, { timeout: ms + 15000 }, async t => {
    const w = new World(options.programs)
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

const val = r => r?.args?.value
const COLORS = ['#354152', '#2159b3', '#118375', '#da8020', '#ca4244', '#864ca5']
const mark = (i = 0) => ({ color: COLORS[i % 6], size: 4, points: [[10 + i, 20], [10.1 + i, 20], [15, 24.25 + i]] })
const refused = r => ['denied', 'failed'].includes(val(r)?.status)
const deny = (r, why) => {
  assert.equal(val(r)?.status, 'denied', `${why}: expected {"status":"denied","error"}, received ${short(r)}`)
  assert.ok(val(r).error, `${why}: a denial needs an error, received ${short(r)}`)
}
const is = (r, expected, why) => assert.deepEqual(val(r), expected, `${why}: expected ${short(expected)}, received ${short(val(r))}`)
// "The original reply, exactly: same handle, value and definition."
const same = (r, original, why) => assert.deepEqual(r?.args, original.args, `${why}: expected exactly the original reply ${short(original.args)}, received ${short(r?.args)}`)
const ok = (r, why = 'request') => { assert.equal(val(r)?.status, 'ok', `${why}: expected status ok, received ${short(r)}`); return val(r) }
// A core's call that must not get through: the core may see a refusal, or its whole request may be refused.
const blocked = (r, why, i = 0) => {
  const got = val(r)?.status === 'ok' ? val(r).results[i] : val(r)
  assert.ok(['denied', 'failed'].includes(got?.status), `${why}: expected a denial, received ${short(r)}`)
}
async function until(f, what, ms = 4000) {
  const end = Date.now() + ms; let last
  do { try { const v = await f(); if (v) return v } catch (e) { last = e } await sleep(25) } while (Date.now() < end)
  throw Error(`expected ${what} within ${ms} ms${last ? `: ${last.message}` : ''}`)
}
const count = async (s, ...view) => {
  const r = await s.dispatch('human', 'eval', { text: 'count()' }, { view })
  return ok(r, 'count()').result
}
// Steps for the scripted programs.
const add = by => ['add', { by }]
const persist = v => ({ persist: v }), create = (name, program) => ({ create: { name, program } }), read = target => ({ read: target })
const call = (target, op, args = {}, view) => ({ call: { target, op, args, ...(view && { view }) } })
const sub = (target, steps, end, view) => call(target, 'run', { do: steps, end }, view)
const start = (target, op, args, view, then = 'got') => ({ start: { target, op, args, ...(view && { view }) }, then })
const flush = { flush: true }, fail = { fail: true }
// A project file's children, by local name. SPEC does not fix list or object.
const kids = c => {
  const list = Array.isArray(c?.children) ? c.children.map(k => [k.instance ?? k.name, k]) : Object.entries(c?.children || {})
  return Object.fromEntries(list.map(([n, k]) => [String(n).split('/').at(-1), k]))
}
const plain = c => { const { children, ...rest } = c; return rest }
function descendants(pid) {
  const rows = execFileSync('ps', ['-axo', 'pid=,ppid=,stat='], { encoding: 'utf8' }).trim().split('\n').map(l => l.trim().split(/\s+/))
  const found = []; const walk = p => rows.forEach(([c, pp, st]) => { if (+pp === p && !st.startsWith('Z')) { found.push(+c); walk(+c) } })
  walk(pid); return found
}
const alive = pid => { try { process.kill(pid, 0); return true } catch (e) { return e.code === 'EPERM' } }

module.exports = { suite, check, everyStep, finished, each, heavy, val, mark, refused, deny, is, same, ok, blocked, until, count, descendants, alive, sleep, uuid, short, assert, fs, path, BIN, PROGRAMS,
  add, persist, create, read, call, sub, start, flush, fail, kids, plain }
