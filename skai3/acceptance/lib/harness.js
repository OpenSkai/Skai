'use strict'
// Black-box driver for skai3. It knows only what SPEC.md documents.
// Every check ends by comparing everything it was answered with our own reading of the log it left.
const { it } = require('node:test')
const assert = require('node:assert/strict')
const { spawn, spawnSync } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const L = require('./log.js')

if (!process.env.SKAI3_BIN) throw Error('SKAI3_BIN must name the skai3 executable')
const BIN = path.resolve(process.env.SKAI3_BIN)
const LOGS = process.env.SKAI3_LOGS && path.resolve(process.env.SKAI3_LOGS)
const REQUEST_MS = Number(process.env.SKAI3_REQUEST_MS || 15000)
const sleep = ms => new Promise(r => setTimeout(r, ms))
const within = (p, ms) => Promise.race([p, new Promise(r => setTimeout(r, ms, null).unref())])
const { short, hash, only } = L
const isHandle = h => typeof h === 'string' && /^h\/[0-9a-f]{64}$/.test(h)
const live = new Set()
const killGroup = c => { try { process.kill(-c.pid, 'SIGKILL') } catch {} }
process.on('exit', () => { for (const c of live) killGroup(c) })

class Skai {
  constructor(world, { crashAt, lose } = {}) {
    Object.assign(this, { world, lines: [], stderr: '', waiting: new Map(), early: new Map(), kinds: new Map(), orphans: [], problems: [], exit: null, looks: [], acts: [], count: 0 })
    const args = ['-log', world.log]
    if (world.hasCores) args.push('-cores', world.cores)
    if (world.grants) args.push('-grants', world.grants)
    if (crashAt) args.push('-crash-at', String(crashAt))
    if (lose) args.push('-lose-unsynced')
    this.args = args
    this.child = spawn(BIN, args, { stdio: ['pipe', 'pipe', 'pipe'], detached: true, cwd: world.dir })
    live.add(this.child)
    this.child.stdin.on('error', () => {})
    this.child.stderr.on('data', d => { this.stderr = (this.stderr + d).slice(-20000) })
    let rest = ''
    this.child.stdout.setEncoding('utf8').on('data', d => { const l = (rest + d).split('\n'); rest = l.pop(); for (const x of l) this.#line(x) })
    this.exited = new Promise(resolve => {
      const ended = (code, signal) => {
        if (this.exit) return
        this.exit = { code, signal }; this.lines.push(`-- exit code=${code} signal=${signal}`)
        live.delete(this.child); if (!world.keepCommands) killGroup(this.child)
        for (const l of this.waiting.values()) l.forEach(f => f(null)); this.waiting.clear(); resolve(this.exit)
      }
      this.child.on('error', e => { this.stderr += e.message; ended(-1, null) })
      this.child.on('close', ended)
      this.child.on('exit', (c, s) => setTimeout(() => ended(c, s), 700).unref())
    })
  }
  #line(text) {
    this.lines.push('< ' + short(text, 500))
    let r; try { r = JSON.parse(text) } catch { return this.problems.push(`stdout is not JSON: ${short(text)}`) }
    const bad = why => this.problems.push(`${why}: ${short(r)}`)
    if (!L.isObject(r)) return bad('an answer is an object')
    const kind = this.kinds.get(r.id)
    if (kind === undefined) { if (typeof r.error !== 'string') bad('an answer nobody asked for'); this.orphans.push(r) } else if ('error' in r) { if (!only(r, ['id', 'error']) || typeof r.error !== 'string') bad('the form of an error') } else {
      const act = r => Number.isInteger(r.act) && (only(r, ['id', 'act', 'failed']) ? typeof r.failed === 'string' : only(r, ['id', 'act', 'unresolved']) ? Number.isInteger(r.unresolved) : only(r, ['id', 'act', 'done', 'state', 'frame']) && (r.state === null || isHandle(r.state)) && isHandle(r.frame))
      const ok = kind === 'look' ? only(r, ['id', 'state', 'places', 'mine', 'handles']) : kind === 'act' ? act(r) : kind === 'stats' ? only(r, ['id', 'syncs', 'bytes', 'entries', 'crossings', 'open']) : false
      if (!ok) bad(`the form of an answer to ${kind}`)
      if (kind === 'look') this.looks.push(r); if (kind === 'act') this.acts.push(r)
    }
    const l = this.waiting.get(r.id)
    if (l?.length) l.shift()(r); else this.early.set(r.id, [...(this.early.get(r.id) || []), r])
  }
  raw(text) { this.lines.push('> ' + short(String(text), 500)); if (!this.exit) this.child.stdin.write(Buffer.isBuffer(text) ? Buffer.concat([text, Buffer.from('\n')]) : text + '\n') }
  // Resolves to the next answer with this id, in order of arrival; null if the process ended first.
  next(id, ms = REQUEST_MS) {
    const e = this.early.get(id); if (e?.length) return Promise.resolve(e.shift())
    if (this.exit) return Promise.resolve(null)
    return new Promise((resolve, reject) => {
      let f; const t = setTimeout(() => { const l = this.waiting.get(id) || []; l.splice(l.indexOf(f), 1); reject(Error(`no answer to ${id} within ${ms} ms`)) }, ms)
      f = v => { clearTimeout(t); resolve(v) }; this.waiting.set(id, [...(this.waiting.get(id) || []), f])
    })
  }
  send(o, ms) { o = { id: `q${++this.count}-${this.world.runs.length}`, ...o }; if (this.exit) return Promise.resolve(null); this.kinds.set(o.id, o.op); const p = this.next(o.id, ms); this.raw(o.text ?? JSON.stringify(o)); return p }
  // The same, but the process may not end.
  async ask(o, ms) { const r = await this.send(o, ms); assert.ok(r, `the supervisor ended instead of answering ${short(o)}`); return r }
  async good(o, ms) { const r = await this.ask(o, ms); assert.ok(!('error' in r), `${short(o)} was an error: ${short(r)}`); return r }
  // Must be an error, and nothing is recorded.
  async refuse(o, why = 'must be an error') {
    const was = this.world.size(), r = await this.ask(o); assert.ok('error' in r, `${why}: ${short(o)} gave ${short(r)}`)
    assert.equal(this.world.size(), was, `${why}: an error records nothing`); return r
  }
  look(by = 'human', core = 'canvas', state) { return this.good({ op: 'look', by, core, ...(state && { state }) }) }
  // One act. The frame is a new look if left out.
  async act(by, made, { frame, core = 'canvas', id, ms } = {}) {
    frame ??= (await this.look(by, core)).state
    return this.good({ op: 'act', by, core, frame, made, ...(id && { id }) }, ms)
  }
  async done(by, made, o) { const r = await this.act(by, made, o); assert.ok('done' in r, `${short(made)} should be done, received ${short(r)}`); return r }
  async lands(by, made, o) { const r = await this.done(by, made, o); assert.ok(!('lost' in Object(r.done)) && !('refused' in Object(r.done)) && r.state, `${short(made)} should land, received ${short(r)}`); return r }
  async loses(by, made, o) { const r = await this.done(by, made, o); assert.ok(typeof r.done?.lost === 'string' && r.state, `${short(made)} should be lost, received ${short(r)}`); return r }
  async refused(by, made, o) { const r = await this.done(by, made, o); assert.equal(typeof r.done?.refused, 'string', `${short(made)} should be refused, received ${short(r)}`); assert.equal(r.state, null, 'nothing is put'); return r }
  async fails(by, made, o) { const r = await this.act(by, made, o); assert.equal(typeof r.failed, 'string', `${short(made)} should fail, received ${short(r)}`); return r }
  stats() { return this.good({ op: 'stats' }) }
  async end(ms = REQUEST_MS) { this.child.stdin.end(); const e = await within(this.exited, ms); assert.ok(e, `still running ${ms} ms after stdin closed`); return e }
  async close(ms) { assert.deepEqual(await this.end(ms), { code: 0, signal: null }, 'closing stdin exits 0') }
  async kill() { try { process.kill(this.child.pid, 'SIGKILL') } catch {} await this.exited }
  transcript() { return `skai3 ${this.args.slice(2).join(' ')}\n    ${this.lines.slice(-12).join('\n    ')}\n    stderr: ${this.stderr.slice(-500)}` }
}

const dirs = new Set()
process.on('exit', () => { for (const d of dirs) fs.rmSync(d, { recursive: true, force: true }) })
for (const s of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.once(s, () => process.exit(1))

class World {
  constructor() {
    this.dir = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), 'skai3-check-')); dirs.add(this.dir)
    this.log = path.join(this.dir, 'log'); this.cores = path.join(this.dir, 'cores'); this.runs = []; this.children = []; this.notes = []
  }
  // Cores of ours, by file name in lib/cores.
  use(...names) { for (const n of names) this.core(n, fs.readFileSync(path.join(__dirname, 'cores', n + '.star'), 'utf8')); return this }
  core(name, source) { this.hasCores = true; fs.mkdirSync(this.cores, { recursive: true }); fs.writeFileSync(path.join(this.cores, name + '.star'), source); return this }
  grant(...list) { this.grants = path.join(this.dir, 'grants.json'); this.granted = [...(this.granted || []), ...list.map(([actor, name, command]) => ({ actor, name, command }))]; fs.writeFileSync(this.grants, JSON.stringify(this.granted)); return this }
  // A command that notes each run and its input, then answers. It waits while `wait` exists and `go` does not.
  job(actor, name = 'job', answer = '{"ok":[1,2.5,"é"]}') {
    const d = path.join(this.dir, name); fs.mkdirSync(d); const s = path.join(d, 'job.sh')
    fs.writeFileSync(s, `cp "$2" "$1/log-then" 2>/dev/null\necho run >> "$1/runs"\ncat > "$1/stdin"\ni=0\nwhile [ -e "$1/wait" ] && [ ! -e "$1/go" ] && [ $i -lt 1500 ]; do sleep 0.02; i=$((i+1)); done\ncat "$1/answer"\n`)
    fs.writeFileSync(path.join(d, 'answer'), answer + '\n'); this.grant([actor, name, ['/bin/sh', s, d, this.log]])
    const file = f => path.join(d, f)
    return { runs: () => fs.existsSync(file('runs')) ? fs.readFileSync(file('runs'), 'utf8').trim().split('\n').length : 0, stdin: () => fs.readFileSync(file('stdin'), 'utf8'), logThen: () => fs.readFileSync(file('log-then')),
      hold: () => fs.writeFileSync(file('wait'), ''), go: () => fs.writeFileSync(file('go'), ''), started: () => until(() => fs.existsSync(file('stdin')), 'the command to start') }
  }
  script(name, text) { const p = path.join(this.dir, name); fs.writeFileSync(p, text); return p }
  open(o) { if (this.gone) throw Error('this check has ended'); const s = new Skai(this, o); this.runs.push(s); return s }
  child() { const w = new World(); this.children.push(w); return w }
  size() { return fs.existsSync(this.log) ? fs.statSync(this.log).size : 0 }
  bytes() { return fs.readFileSync(this.log) }
  audit() { return L.audit(this.bytes(), this) }
  note(t) { this.notes.push(t) }
  // Everything answered, in any run, against what we read in the log.
  settle() {
    if (this.altered || !fs.existsSync(this.log)) return
    for (const s of this.runs) assert.deepEqual(s.problems, [], 'every answer has a documented form')
    const a = this.audit()
    for (const s of this.runs) {
      for (const r of s.acts) {
        const { id, ...got } = r, want = a.answers.get(id); assert.ok(want, `answered, but not in the log: ${short(r)}`)
        if ('unresolved' in got) { const m = a.log.crossings[got.unresolved - 1]; assert.ok(got.act === want.act && m && 'after' in m && !('z' in m), `unresolved names a started crossing: ${short(r)}`) } else assert.deepEqual(got, want, `the answer to ${id} is what the log says`)
      }
      for (const r of s.looks) checkLook(r, a)
    }
    return a
  }
  async destroy() {
    this.gone = true
    for (const c of this.children) await c.destroy()
    for (const s of this.runs) if (!s.exit) { killGroup(s.child); await within(s.exited, 2000) }
    fs.rmSync(this.dir, { recursive: true, force: true, maxRetries: 3, retryDelay: 50 }); dirs.delete(this.dir)
  }
}

// A look, against the state folded from the log here.
function checkLook(r, a) {
  const f = a.fold(r.state), H = a.H, want = {}, stateful = h => a.stateCore.has(h), maybe = new Set()
  assert.deepEqual(r.places, L.shownPlaces(f), 'look shows the places that are not empty, in the order they were first filled')
  const to = a.log.crossings.filter(c => c.f === L.OP.look && c.z === r.state).map(c => H(c.x).value.to)
  assert.ok([...new Set(to)].some(by => L.same(r.mine, f.acts.filter(x => x.by === by).map(x => x.n))), `mine is this actor's acts that made a state: ${short(r.mine)}`)
  const walk = h => { if (h in want) return; if (stateful(h)) return void maybe.add(h); want[h] = { value: H(h).value, parts: H(h).parts }; H(h).parts.forEach(walk) }
  r.places.forEach(p => walk(p[1]))
  const got = { ...r.handles }; for (const h of maybe) { if (h in got) assert.deepEqual(got[h], H(h)); delete got[h] }
  assert.deepEqual(got, want, 'handles has the contents and everything under them, and stops at a state')
}
const places = r => new Map(r.places)
const content = (r, place) => { const h = places(r).get(place); assert.ok(h, `${place} should be shown, received ${short(r.places)}`); return r.handles[h] }

// Names of functions that must not run at once are not needed: every check has its own folder.
function check(slug, statement, fn, { ms = 45000 } = {}) {
  assert.match(slug, /^[a-z0-9]+(-[a-z0-9]+)*$/)
  it(`${statement} [${slug}]`, { timeout: ms + 10000 }, async t => {
    const w = new World(); let timer
    try {
      const work = (async () => { await fn(w); for (const x of [w, ...w.children]) x.settle() })(); work.catch(() => {})
      await Promise.race([work, new Promise((_, no) => { timer = setTimeout(() => no(Error(`not finished within ${ms} ms`)), ms) })])
    } catch (e) {
      const s = e.run || [w, ...w.children].flatMap(x => x.runs).at(-1)
      if (s) e.message += `\n  last run: ${s.transcript()}`
      throw e
    } finally {
      clearTimeout(timer)
      const keep = w.keep || w.log
      if (LOGS && fs.existsSync(keep)) { fs.mkdirSync(LOGS, { recursive: true }); fs.copyFileSync(keep, path.join(LOGS, slug + '.log')) }
      for (const n of new Set(w.notes)) t.diagnostic(`${slug}: ${n}`)
      await w.destroy()
    }
  })
}

// Runs one(n) for n = 1, 2, 3… a few at a time, until one of them was not killed.
async function everyStep(one, { batch = 4, max = 600 } = {}) {
  for (let n = 1; n <= max; n += batch) {
    const ended = await Promise.all(Array.from({ length: batch }, (_, i) => one(n + i).catch(e => { e.message = `with -crash-at ${n + i}: ${e.message}`; throw e })))
    const i = ended.indexOf(true); if (i >= 0) return n + i - 1
  }
  throw Error(`every -crash-at up to ${max} was killed`)
}
async function until(f, what, ms = 5000) { const end = Date.now() + ms; do { if (await f()) return; await sleep(10) } while (Date.now() < end); throw Error(`expected ${what} within ${ms} ms`) }
// A subcommand that reads a log.
function tool(...args) {
  const r = spawnSync(BIN, args, { encoding: 'utf8', timeout: 30000, maxBuffer: 1 << 28 })
  assert.equal(r.signal, null, `${args[0]} ended by ${r.signal}`)
  return { code: r.status, stderr: r.stderr, stdout: r.stdout, lines: () => r.stdout.split('\n').filter(Boolean).map(l => JSON.parse(l)) }
}
const count = v => Array.isArray(v) ? v.length : v
// verify, which must change nothing.
function verify(file) {
  const was = fs.readFileSync(file), beside = fs.readdirSync(path.dirname(file)).sort(), r = tool('verify', file)
  assert.ok(fs.readFileSync(file).equals(was), 'verify changes nothing'); assert.deepEqual(fs.readdirSync(path.dirname(file)).sort(), beside, 'verify leaves no file')
  const lines = r.lines(), sum = lines.at(-1)
  assert.ok(sum && only(sum, ['checked', 'differ', 'broken', 'open']) && Array.isArray(sum.open), `the last line of verify: ${short(sum)} ${r.stderr}`)
  const differ = lines.slice(0, -1).filter(l => 'recorded' in l), broken = lines.slice(0, -1).filter(l => 'broken' in l)
  assert.equal(differ.length + broken.length, lines.length - 1, `every line of verify has a documented form: ${short(r.stdout)}`)
  assert.equal(count(sum.differ), differ.length, 'differ counts the lines'); assert.ok((count(sum.broken) > 0) === (broken.length > 0), 'broken counts the lines')
  assert.equal(r.code, differ.length + broken.length ? 1 : 0, 'verify exits 1 if any differ or are broken')
  return { ...sum, differ, broken, code: r.code }
}
const stroke = (i = 0) => ({ value: { points: [[i, 0.1], [i + 0.30000000000000004, -7.25], [i + 3, 1e-7]], color: '#1a2B3c', size: 2.5 } })
const nameOf = made => hash(made.value, made.parts ?? [])

module.exports = { ...L, check, World, everyStep, until, tool, verify, stroke, nameOf, places, content, isHandle, sleep, within, assert, fs, path, BIN, count }
