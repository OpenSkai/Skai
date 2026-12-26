#!/usr/bin/env node
// Measures two builds of skai3 alike, over their pipes. MEASURE.md says what and why.
//
//   node measure.js OLD NEW OUT [part…] [options]    adds raw samples to the file OUT, one JSON object per line
//   node measure.js table OUT                        prints them as Markdown
//
// Without parts it does all of them, in this order:
//   prepare  strokes-small strokes-large  open-small open-large  memory-small memory-large
//   burst  undo  runaway  queue  clean
// `prepare` comes first. If it runs out of time, run it again: it goes on where it was. `clean` removes the logs.
//
// Options, for trying it out:
//   --canvas N    strokes on the large canvas, instead of 2000
//   --samples N   instead of 200. What takes longer gets fewer in the same proportion
//   --seconds N   when a part stops beginning new cycles, instead of 45
//   --keep        leave the log of every run in the logs folder until `clean`

const { spawn, execFileSync } = require('child_process')
const { createHash } = require('crypto')
const { isDeepStrictEqual } = require('util')
const fs = require('fs')
const os = require('os')
const path = require('path')
const v8 = require('v8')
const vm = require('vm')

const SMALL = 10
const POINTS = 60
const WARM = 2                 // strokes after every start that are not counted as ordinary ones
const SYNC_BYTES = 3500
const ANSWER_LIMIT = 15e3      // ms that one answer may take
const PROCESS_LIMIT = 75e3     // ms that one process may live, whatever it does
const PART_LIMIT = 90e3        // ms that a part may take before everything is ended
const MARKER = 'made-by-measure.js'

v8.setFlagsFromString('--expose-gc')
const collectGarbage = vm.runInNewContext('gc')

const now = () => performance.now()
const sleep = ms => new Promise(done => setTimeout(done, ms))

class Wrong extends Error {}
function must(right, message, got) {
  if (!right) throw new Wrong(got === undefined ? message : `${message}. Got: ${JSON.stringify(got)?.slice(0, 2000)}`)
}

// ---------------------------------------------------------------- handles and strokes

function canonical(v) {
  if (Array.isArray(v)) return `[${v.map(canonical).join()}]`
  if (v === null || typeof v !== 'object') return JSON.stringify(v)
  return `{${Object.keys(v).sort().map(k => `${JSON.stringify(k)}:${canonical(v[k])}`).join()}}`
}

const nameOf = ({ value, parts = [] }) =>
  'h/' + createHash('sha256').update(canonical({ parts, value })).digest('hex')

// Stroke number i is the same bytes whoever asks, and no other stroke is equal to it.
function stroke(i) {
  let seed = i + 1
  const chance = () => {                                   // mulberry32
    seed = (seed + 0x6D2B79F5) | 0
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
  const round = n => Math.round(n * 100) / 100
  let x = 100 + chance() * 1400, y = 100 + chance() * 900
  const points = []
  for (let k = 0; k < POINTS; k++) {
    points.push([round(x), round(y)])
    x += chance() * 12 - 4
    y += chance() * 12 - 6
  }
  return { value: { color: '#1a2b3c', points, size: 2.5 } }
}

// ---------------------------------------------------------------- one running program

const running = new Set()
const endAll = () => { for (const p of running) p.kill() }

class Program {
  // The clock of `started` runs from just before the process is made.
  constructor(version, binary, log, flags = []) {
    Object.assign(this, { version, log, arrived: [], partial: [], errors: '', why: null, waiting: null })
    this.started = now()
    // Its own process group, so that its children can be ended with it.
    this.child = spawn(binary, ['-log', log, ...flags], { detached: true, stdio: 'pipe' })
    running.add(this)
    this.limit = setTimeout(() => this.fail('was ended by its time limit'), PROCESS_LIMIT)
    this.child.stdout.on('data', chunk => this.receive(chunk, now()))
    this.child.stderr.on('data', chunk => { this.errors += chunk })
    this.child.stdin.on('error', e => this.fail(`does not take requests: ${e.message}`))
    this.child.on('error', e => this.fail(`cannot be run: ${e.message}`))
    this.exited = new Promise(done => this.child.on('close', (code, signal) => {
      this.fail(`has ended with ${code ?? signal}`, false)
      done(code ?? signal)
    }))
  }

  // A line has arrived when the chunk with its end has. It is taken apart later, when no clock runs.
  receive(chunk, time) {
    for (let end; (end = chunk.indexOf(10)) >= 0; chunk = chunk.subarray(end + 1)) {
      this.arrived.push({ time, bytes: Buffer.concat([...this.partial, chunk.subarray(0, end + 1)]) })
      this.partial = []
    }
    if (chunk.length) this.partial.push(chunk)
    this.waiting?.()
  }

  fail(why, kill = true) {
    this.why ??= why
    if (kill) this.kill()
    this.waiting?.()
  }

  kill() {
    if (this.child.pid) try { process.kill(-this.child.pid, 'SIGKILL') } catch {}
  }

  // Gives the time just before the bytes were handed over.
  write(text) {
    const time = now()
    this.child.stdin.write(text)
    return time
  }

  // The next `count` lines, not looked at yet.
  async lines(count) {
    const late = setTimeout(() => this.fail(`did not say ${count} line(s) in ${ANSWER_LIMIT / 1e3} s`), ANSWER_LIMIT)
    while (this.arrived.length < count && !this.why) await new Promise(done => { this.waiting = done })
    this.waiting = null
    clearTimeout(late)
    must(this.arrived.length >= count, `${this.version} ${this.why}`,
      { said: this.arrived.map(l => l.bytes.toString()), stderr: this.errors })
    return this.arrived.splice(0, count)
  }

  read(line) {
    const answer = JSON.parse(line.bytes)
    must(!('error' in answer), `${this.version} answered with an error`, answer)
    return answer
  }

  // One request and its one answer.
  async ask(request) {
    const sent = this.write(JSON.stringify(request) + '\n')
    const [line] = await this.lines(1)
    const answer = this.read(line)
    must(answer.id === request.id, `${this.version} answered another request than ${request.id}`, answer)
    return { answer, time: line.time, ms: line.time - sent, bytes: line.bytes.length }
  }

  // Asking for this is not recorded by either program. It also shows that all that was sent before has been taken.
  async counts() {
    const { answer } = await this.ask({ id: 'stats', op: 'stats' })
    const size = fs.statSync(this.log).size
    must(answer.bytes === size, `${this.version} says another size than its log has (${size})`, answer)
    return { syncs: answer.syncs, bytes: answer.bytes, entries: answer.entries }
  }

  async end() {
    this.child.stdin.end()
    const late = setTimeout(() => this.kill(), ANSWER_LIMIT)
    const exit = await this.exited
    clearTimeout(late)
    clearTimeout(this.limit)
    const left = await this.childrenLeft()
    this.kill()
    running.delete(this)
    must(exit === 0, `${this.version} ended with ${exit}`, this.errors)
    must(!left, `${this.version} left a child behind a second after it ended. It was killed`)
    must(!this.arrived.length && !this.partial.length, `${this.version} said something nobody asked for`,
      this.arrived.map(l => l.bytes.toString()))
    must(!this.errors, `${this.version} said something on stderr`, this.errors)
  }

  async childrenLeft() {
    for (let i = 0; i < 100; i++) {
      try { process.kill(-this.child.pid, 0) } catch (e) { if (e.code === 'ESRCH') return false }
      await sleep(10)
    }
    return true
  }
}

const difference = (after, before) =>
  Object.fromEntries(Object.keys(after).map(k => [k, after[k] - before[k]]))

// ---------------------------------------------------------------- a page

// What both pages do. A page keeps its own idea of the canvas, worked out from what it did, and every
// look and every view is compared with that.
class Page {
  constructor(program, by, core) {
    Object.assign(this, { program, by, core, serial: 0, paper: [] })   // paper: [place, name or null], by rank
  }

  id() { return String(this.serial++).padStart(36, '0') }              // as long as a UUID

  // The first look says what the places are called. What is in them is known beforehand.
  begin(look, names) {
    must(isDeepStrictEqual(look.places.map(p => p[1]), names), `${this.program.version} shows another canvas than was drawn`,
      look.places.length)
    this.paper = look.places.map(([place, name]) => [place, name])
    this.checkContents(look, look.places.slice(-1))
  }

  checkFull(look) {
    must(isDeepStrictEqual(look.places.map(([place, name]) => [place, name]), this.paper.filter(([, name]) => name)),
      `${this.program.version} shows another canvas than its answers made`, look.places.slice(-5))
    this.checkContents(look, look.places.slice(-1))
  }

  // Everything named is there. For `places`, it is also what its name says.
  checkContents(look, places) {
    for (const [, name] of look.places) must(!name || name in look.handles, `${name} is not in the view`)
    for (const [, name] of places) must(!name || nameOf(look.handles[name]) === name, `${name} is something else in the view`)
  }

  // Puts what an act changed on the page's own paper: [place, name or null], `*` being the act's own place.
  // Gives the places as a view would name them.
  change(act, changes) {
    return changes.map(([place, name]) => {
      if (place === '*') this.paper.push([place = `#${act}`, null])
      const rank = this.paper.findIndex(p => p[0] === place)
      this.paper[rank][1] = name
      return [place, name, rank]
    }).sort((a, b) => a[2] - b[2])
  }

  checkAnswer(answer, id, done) {
    must(answer.id === id && Number.isInteger(answer.act) && answer.state && isDeepStrictEqual(answer.done, done),
      `${this.program.version} did not do what was asked, which was ${JSON.stringify(done).slice(0, 200)}`, answer)
  }

  // An act on the canvas: how long, how much. `done` is what the answer has to say, `changes` what it does to the paper.
  async act(made, done, changes) {
    const id = this.id()
    const request = JSON.stringify(this.request(id, made)) + '\n'
    const before = await this.program.counts()
    const { act, numbers } = await this.perform(id, request, done, changes)
    const after = await this.program.counts()
    return { act, numbers: { ...numbers, request_bytes: Buffer.byteLength(request), ...difference(after, before) } }
  }

  draw(i) {
    const made = stroke(i)
    return this.act(made, { landed: '*' }, [['*', nameOf(made)]])
  }
}

// OLD: a page draws from the frame that the answer to its last act gave it. If it `looksAfter`, it also asks for
// a full look after each act, that being the only way to be shown a state.
class OldPage extends Page {
  constructor(program, by, { looksAfter = false } = {}) {
    super(program, by, 'canvas')
    this.looksAfter = looksAfter
  }

  lookRequest() { return { id: 'look', op: 'look', by: this.by, core: this.core } }

  async look() {
    const looked = await this.program.ask(this.lookRequest())
    this.frame = looked.answer.state
    return looked
  }

  request(id, made) { return { id, op: 'act', by: this.by, core: this.core, frame: this.frame, made } }

  async perform(id, request, done, changes) {
    const lookRequest = JSON.stringify(this.lookRequest()) + '\n'
    const sent = this.program.write(request)
    const [line] = await this.program.lines(1)
    const lookSent = this.looksAfter && this.program.write(lookRequest)
    const [lookLine] = this.looksAfter ? await this.program.lines(1) : []

    const answer = this.program.read(line)
    this.checkAnswer(answer, id, done)
    must(answer.frame === answer.state, 'OLD answered with another frame than the state that was made', answer)
    this.frame = answer.frame
    this.change(answer.act, changes)
    const numbers = { answer_ms: line.time - sent, answer_bytes: line.bytes.length }
    if (lookLine) {
      const look = this.program.read(lookLine)
      must(look.id === 'look' && look.state === answer.state, 'OLD shows another state than the act made', look.state)
      this.checkFull(look)
      Object.assign(numbers, { view_ms: lookLine.time - sent, look_ms: lookLine.time - lookSent, view_bytes: lookLine.bytes.length })
      collectGarbage()
    }
    return { act: answer.act, numbers }
  }
}

// NEW: a page follows the canvas, and says at once when it has installed a view. Its next act names that view.
class NewPage extends Page {
  constructor(program, by, { core = 'canvas', follow = true } = {}) {
    super(program, by, core)
    this.follow = follow
  }

  async open() {
    const opened = await this.program.ask({ id: 'open', op: 'open', by: this.by })
    must(/^s\d+$/.test(opened.answer.session) && opened.answer.actor === this.by, 'NEW opened another session', opened.answer)
    this.session = opened.answer.session
    return opened
  }

  // The look a page begins with. Its view is the one that is followed, or that all acts are made from.
  async look() {
    const looked = await this.fullLook(this.follow)
    this.install(looked.answer)
    return looked
  }

  async fullLook(follow = false) {
    const looked = await this.program.ask({ id: 'look', op: 'look', session: this.session, core: this.core, follow })
    must(looked.answer.base === null && looked.answer.session === this.session, 'NEW gave no full look', looked.answer.base)
    return looked
  }

  install({ view, state }) {
    this.view = view
    this.state = state
    if (this.follow) this.program.write(JSON.stringify({ op: 'installed', session: this.session, view }) + '\n')
  }

  request(id, made, pending = []) {
    const scene = { view: { x: 0, y: 0, scale: 1 }, brush: { color: '#1a2b3c', size: 2.5 } }
    return {
      id, op: 'act', session: this.session, delivery: this.view, core: this.core, by: this.by,
      scene: { value: { scene, pending }, parts: [this.state] }, made,
    }
  }

  async perform(id, request, done, changes) {
    const sent = this.program.write(request)
    const [line, viewLine] = await this.program.lines(this.follow ? 2 : 1)

    const answer = this.program.read(line)
    this.checkAnswer(answer, id, done)
    const places = this.change(answer.act, changes)
    const numbers = { answer_ms: line.time - sent, answer_bytes: line.bytes.length }
    if (viewLine) {
      const view = this.program.read(viewLine)
      must(view.base === this.view && view.state === answer.state, 'NEW sent another view than the one that follows', view)
      must(isDeepStrictEqual(view.places, places), 'NEW sent a view with other places than the act changed', view.places)
      this.checkContents(view, places)
      this.install(view)
      Object.assign(numbers, { view_ms: viewLine.time - sent, view_bytes: viewLine.bytes.length })
    }
    return { act: answer.act, numbers }
  }
}

const newPage = (program, options) =>
  program.version === 'OLD' ? new OldPage(program, 'human', options) : new NewPage(program, 'human', options)

// ---------------------------------------------------------------- what the parts share

class Measuring {
  constructor(binaries, out, options) {
    Object.assign(this, { binaries, out, ...options, logs: out + '.logs', copies: 0, bases: {} })
  }

  file(name) { return path.join(this.logs, name) }
  save(line) { fs.appendFileSync(this.out, JSON.stringify(line) + '\n') }
  sample(program, kind, canvas, numbers, more = {}) {
    this.save({ part: this.part, cycle: this.cycle, program, kind, canvas, ...more, numbers })
  }

  share(count) { return Math.max(1, Math.ceil(count * this.samples / 200)) }
  names(count) { return Array.from({ length: count }, (_, i) => nameOf(stroke(i))) }

  base(version, size) {
    const file = this.file(`${version}-${size}.log`)
    must(fs.existsSync(file), `There is no canvas of ${size} strokes for ${version} in ${this.logs}. Run the part \`prepare\` first`)
    return this.bases[file] ??= { bytes: fs.readFileSync(file), names: this.names(size) }
  }

  // A program on its own copy of a prepared log. The copy is synced first, so nobody else pays for writing it.
  start(version, size, flags) {
    const log = this.file(`run-${process.pid}-${this.copies++}-${version}.log`)
    const to = fs.openSync(log, 'wx')
    fs.writeSync(to, this.base(version, size).bytes)
    fs.fsyncSync(to)
    fs.closeSync(to)
    collectGarbage()
    return new Program(version, this.binaries[version], log, flags)
  }

  async end(program) {
    await program.end()
    if (!this.keep) fs.unlinkSync(program.log)
  }

  // A page that was shown the canvas.
  async page(program, size, options) {
    const page = newPage(program, options)
    page.serial = 1e6
    if (page.open) await page.open()
    page.begin((await page.look()).answer, this.base(program.version, size).names)
    collectGarbage()
    await program.counts()
    return page
  }

  // Both get the same strokes after a start before anything counts. The first is kept apart.
  async warm(page, size) {
    for (let i = 0; i < WARM; i++) {
      const { numbers } = await page.draw(2e6 + i)
      const kind = page.looksAfter ? 'first stroke after a start, then a full look' : 'first stroke after a start'
      const { answer_ms, view_ms } = numbers
      if (i === 0) this.sample(page.program.version, kind, size, view_ms === undefined ? { answer_ms } : { answer_ms, view_ms })
    }
  }

  // Appends and syncs, as a program does with an entry.
  syncs(count) {
    this.syncFile ??= fs.openSync(this.file(`sync-${process.pid}`), 'a')
    const bytes = Buffer.alloc(SYNC_BYTES, 'x')
    for (let i = 0; i < count; i++) {
      const before = now()
      fs.writeSync(this.syncFile, bytes)
      fs.fsyncSync(this.syncFile)
      const sync_ms = now() - before
      this.sample('sync', 'plain sync', null, { sync_ms })
    }
  }

  // Begins no cycle that would probably not end in time.
  async cycles(most, body) {
    const began = now()
    let longest = 0
    for (this.cycle = 0; this.cycle < most; this.cycle++) {
      const start = now()
      if (this.cycle && start - began + longest > this.seconds * 1e3) return
      await body(this.cycle)
      longest = Math.max(longest, now() - start)
    }
  }
}

// ---------------------------------------------------------------- the parts

const parts = {
  // Draws the canvases with the programs themselves, one stroke at a time, a hundred with one and a hundred with the other.
  async prepare(m) {
    const end = now() + m.seconds * 1e3
    for (const size of [SMALL, m.canvas]) {
      const versions = ['OLD', 'NEW']
      if (versions.every(v => fs.existsSync(m.file(`${v}-${size}.log`)))) continue
      const names = m.names(size)
      const pages = []
      for (const version of versions) {
        const page = newPage(new Program(version, m.binaries[version], m.file(`${version}.log`)))
        if (page.open) await page.open()
        const { answer } = await page.look()
        page.begin(answer, names.slice(0, answer.places.length))
        pages.push(page)
      }
      const unfinished = () => pages.filter(p => p.paper.length < size)
      while (unfinished().length && now() < end) {
        for (const page of unfinished()) {
          for (let i = 0; i < 100 && page.paper.length < size; i++) {
            page.serial = page.paper.length
            await page.draw(page.paper.length)
          }
        }
      }
      const complete = !unfinished().length
      for (const page of pages) {
        if (complete) {
          const { answer } = await (page.fullLook ? page.fullLook() : page.look())
          page.checkFull(answer)
          page.checkContents(answer, answer.places)
        }
        await page.program.end()
      }
      if (!complete) return `unfinished: ${pages.map(p => `${p.program.version} has ${p.paper.length}`).join(', ')} of ${size} strokes`
      for (const v of versions) fs.copyFileSync(m.file(`${v}.log`), m.file(`${v}-${size}.log`))
    }
  },

  'strokes-small': m => strokes(m, SMALL),
  'strokes-large': m => strokes(m, m.canvas),
  'open-small': m => opening(m, SMALL),
  'open-large': m => opening(m, m.canvas),
  'memory-small': m => memory(m, SMALL),
  'memory-large': m => memory(m, m.canvas),

  // Fifty acts in one write. The page says that it installed a view as soon as it has it.
  async burst(m) {
    const ACTS = 50
    await m.cycles(m.share(20), async cycle => {
      m.syncs(m.share(10))
      for (const size of cycle % 2 ? [m.canvas, SMALL] : [SMALL, m.canvas]) {
        const program = m.start('NEW', size)
        const page = await m.page(program, size)
        await m.warm(page, size)
        const acts = Array.from({ length: ACTS }, (_, i) => ({ id: page.id(), made: stroke(3e6 + i) }))
        const text = acts.map(({ id, made }, i) =>
          JSON.stringify(page.request(id, made, acts.slice(0, i).map(a => a.id))) + '\n').join('')
        const before = await program.counts()

        const sent = program.write(text)
        const views = []
        let answered = 0, state, lastAnswer, lastView, viewsBytes = 0
        while (answered < ACTS || views.at(-1)?.state !== state) {
          const [line] = await program.lines(1)
          const said = program.read(line)
          if ('view' in said) {
            must(said.base === page.view, 'NEW sent a view that does not follow the last', said.base)
            page.install(said)
            views.push(said)
            viewsBytes += line.bytes.length
            lastView = line.time
          } else {
            const { id, made } = acts[answered++]
            page.checkAnswer(said, id, { landed: '*' })
            page.change(said.act, [['*', nameOf(made)]])
            state = said.state
            lastAnswer = line.time
          }
        }
        const after = await program.counts()
        const drawn = page.paper.map(([place, name], rank) => [place, name, rank]).slice(-ACTS)
        must(isDeepStrictEqual(views.flatMap(v => v.places), drawn), 'The views of the burst do not have its strokes, each once', views.map(v => v.places))
        for (const view of views) page.checkContents(view, view.places)
        m.sample('NEW', `burst of ${ACTS} acts`, size, {
          last_answer_ms: lastAnswer - sent, last_view_ms: lastView - sent,
          views: views.length, views_bytes: viewsBytes, request_bytes: Buffer.byteLength(text), ...difference(after, before),
        })
        await m.end(program)
      }
    })
  },

  // An undo of a stroke, of an erase of one stroke, and of an erase of a hundred.
  async undo(m) {
    const many = Math.min(100, m.canvas)
    const step = Math.floor(m.canvas / many)
    const turns = Array(5).fill(['stroke', 1, many, many, 1, 'stroke']).flat()
    await m.cycles(m.share(20), async cycle => {
      m.syncs(m.share(10))
      const program = m.start('NEW', m.canvas)
      const page = await m.page(program, m.canvas)
      await m.warm(page, m.canvas)
      for (const [turn, what] of turns.entries()) {
        let act, back
        if (what === 'stroke') {
          ({ act } = await page.draw(3e6 + turn))
          back = [[`#${act}`, null]]
        } else {
          back = Array.from({ length: what }, (_, i) => [...page.paper[(i * step + cycle * 7 + turn) % m.canvas]])
          const places = back.map(p => p[0])
          const erase = { value: { erase: places }, parts: back.map(p => p[1]) };
          ({ act } = await page.act(erase, { erased: places }, places.map(p => [p, null])))
        }
        const { numbers } = await page.act({ value: { undo: act } }, { undone: act }, back)
        m.sample('NEW', what === 'stroke' ? 'undo of a stroke (1 place)' : `undo of an erase of ${what}`, m.canvas, numbers)
      }
      page.checkFull((await page.fullLook()).answer)
      await m.end(program)
    })
  },

  // A core that would run for very long, and somebody else's strokes behind it, after it, and well after it.
  async runaway(m) {
    const cores = writeCores(m)
    await m.cycles(m.share(20), async () => {
      m.syncs(m.share(30))
      const { program, page, other } = await twoActors(m, 'runaway', cores)
      let i = 0
      const ordinary = async kind => {
        const { numbers: { answer_ms, bytes, syncs } } = await other.draw(4e6 + i++)
        m.sample('NEW', kind, SMALL, { answer_ms, bytes, syncs })
      }
      const isStopped = (line, id) => {
        const answer = program.read(line)
        must(answer.id === id && Number.isInteger(answer.act) && answer.failed, 'The runaway core was not stopped', answer)
      }

      for (let k = 0; k < 12; k++) await ordinary('stroke, the worker being there')

      const { ahead, behind, sent } = await stroke2(page, 'run', other, 5e6, isStopped)
      m.sample('NEW', 'a core that is stopped, and a stroke of somebody else sent with it', SMALL,
        { stopped_ms: ahead - sent, behind_ms: behind - sent, after_stop_ms: behind - ahead })

      for (let k = 0; k < 12; k++) await ordinary('stroke, the worker being there')

      const id = page.id()
      const sentAlone = program.write(JSON.stringify(page.request(id, { value: 'run' })) + '\n')
      const [alone] = await program.lines(1)
      isStopped(alone, id)
      m.sample('NEW', 'a core that is stopped, alone', SMALL, { stopped_ms: alone.time - sentAlone })
      await sleep(500)
      await ordinary('stroke, half a second after a core was stopped')

      other.checkFull((await other.fullLook()).answer)
      const outputs = outputsOf(program.log, 'runaway')
      must(outputs.length === 2 && outputs.every(z => z.value.stopped === 'time'),
        'The log does not say twice that the core was stopped by time', outputs)
      await m.end(program)
    })
  },

  // A core that is busy for a while alone, a stroke alone, and the stroke behind the busy core, all in the same cycle.
  async queue(m) {
    const { program, page, other } = await twoActors(m, 'busy', writeCores(m))
    const isBusy = loops => (line, id) => {
      const answer = program.read(line)
      must(answer.id === id && isDeepStrictEqual(answer.done, { busy: loops }), 'The busy core did something else', answer)
    }
    const busy = async loops => {
      const id = page.id()
      const sent = program.write(JSON.stringify(page.request(id, { value: loops })) + '\n')
      const [line] = await program.lines(1)
      isBusy(loops)(line, id)
      await program.counts()
      return line.time - sent
    }
    let i = 0
    const alone = async () => (await other.draw(4e6 + i++)).numbers.answer_ms

    // How many loops take a hundred milliseconds here and now? It only chooses the loops. What they take is measured below.
    let loops = 50, took
    await busy(loops)
    while ((took = await busy(loops)) < 100) loops *= 2
    const levels = [[10, 200], [50, 60], [200, 20]].map(([ms, count]) =>
      ({ ms, count: m.share(count), loops: Math.max(1, Math.round(loops * ms / took)) }))
    const rounds = m.share(20)
    await m.cycles(rounds, async () => {
      m.syncs(m.share(10))
      for (const { ms, count, loops } of levels) {
        for (let k = 0; k < Math.ceil(count / rounds); k++) {
          const busyBefore = await busy(loops), strokeBefore = await alone()
          const both = await stroke2(page, loops, other, 4e6 + i++, isBusy(loops))
          const strokeAfter = await alone(), busyAfter = await busy(loops)
          const ahead = both.ahead - both.sent, behind = both.behind - both.sent
          const busyAlone = (busyBefore + busyAfter) / 2, strokeAlone = (strokeBefore + strokeAfter) / 2
          m.sample('NEW', `a stroke behind an act of about ${ms} ms`, SMALL, {
            busy_alone_ms: busyAlone, stroke_alone_ms: strokeAlone, behind_ms: behind,
            queue_ms: behind - strokeAlone, queue_more_ms: behind - strokeAlone - busyAlone, own_ms: behind - ahead,
          }, { loops, measured: { busyBefore, strokeBefore, ahead, behind, strokeAfter, busyAfter } })
        }
      }
    })
    other.checkFull((await other.fullLook()).answer)
    await m.end(program)
  },

  clean(m) {
    if (m.syncFile) fs.closeSync(m.syncFile)
    m.syncFile = undefined
    must(fs.existsSync(m.file(MARKER)), `${m.logs} was not made by measure.js`)
    fs.rmSync(m.logs, { recursive: true })
  },
}

async function strokes(m, size) {
  const PER_BLOCK = 10
  async function block(version, kind, options) {
    const program = m.start(version, size)
    const page = await m.page(program, size, options)
    await m.warm(page, size)
    for (let i = 0; i < PER_BLOCK; i++) {
      const { numbers } = await page.draw(3e6 + m.cycle * 100 + i)
      m.sample(version, kind, size, numbers)
    }
    await m.end(program)
  }
  const blocks = {
    sync: () => m.syncs(PER_BLOCK),
    OLD: () => block('OLD', 'stroke'),
    NEW: () => block('NEW', 'stroke'),
    look: () => block('OLD', 'stroke, then a full look', { looksAfter: true }),
  }
  await m.cycles(m.share(10), async () => {
    for (const turn of ['sync', 'OLD', 'NEW', 'look', 'look', 'NEW', 'OLD', 'sync']) await blocks[turn]()
  })
}

async function opening(m, size) {
  await m.cycles(m.share(100), async () => {
    m.syncs(1)
    for (const version of ['OLD', 'NEW', 'NEW', 'OLD']) {
      const program = m.start(version, size)
      const first = await program.ask({ id: 'first', op: 'stats' })
      const page = newPage(program)
      const session = page.open && await page.open()
      const look = await page.look()
      page.begin(look.answer, m.base(version, size).names)
      const numbers = { first_answer_ms: first.time - program.started }
      if (session) numbers.session_ms = session.ms
      Object.assign(numbers, { look_ms: look.ms, first_look_ms: look.time - program.started, look_bytes: look.bytes })
      m.sample(version, 'open', size, numbers)
      await m.end(program)
    }
    m.syncs(1)
  })
}

async function memory(m, size) {
  const STROKES = 50
  async function measure(version, options) {
    const program = m.start(version, size)
    const page = await m.page(program, size, options)
    const opened = peaks(program)
    for (let i = 0; i < STROKES; i++) await page.draw(3e6 + i)
    const drawn = peaks(program)
    const numbers = { opened_peak: opened.supervisor, drawn_peak: drawn.supervisor }
    if (drawn.worker) Object.assign(numbers, { worker_opened_peak: opened.worker, worker_drawn_peak: drawn.worker })
    m.sample(version, `${STROKES} strokes${options ? ', a full look after each' : ''}`, size, numbers)
    await m.end(program)
  }
  await m.cycles(m.share(5), async () => {
    m.syncs(m.share(40))
    await measure('OLD')
    await measure('NEW')
    await measure('OLD', { looksAfter: true })
    await measure('NEW')
    await measure('OLD')
  })
}

// The kernel's own record of the most memory a process ever had, for the program and for its worker.
function peaks(program) {
  const run = (tool, ...args) => execFileSync(tool, args, { encoding: 'utf8', timeout: 10e3, killSignal: 'SIGKILL' })
  const peak = pid => {
    const said = run('/usr/bin/footprint', '-f', 'bytes', '--noCategories', String(pid))
    const bytes = said.match(/phys_footprint_peak: (\d+) B/)
    must(bytes, `footprint says no peak for ${pid}`, said)
    return Number(bytes[1])
  }
  const pid = program.child.pid
  const children = run('/usr/bin/pgrep', '-g', String(pid)).trim().split('\n').map(Number).filter(p => p !== pid)
  must(children.length === (program.version === 'NEW' ? 1 : 0), `${program.version} has another number of children`, children)
  return { supervisor: peak(pid), worker: children.length ? peak(children[0]) : undefined }
}

// NEW with the human, who acts for `core`, and the AI, who draws. Both act from the view they saw first.
async function twoActors(m, core, cores) {
  const program = m.start('NEW', SMALL, ['-cores', cores])
  const other = new NewPage(program, 'ai', { follow: false })
  const page = new NewPage(program, 'human', { core, follow: false })
  other.serial = 1e6
  page.serial = 2e6
  await other.open()
  other.begin((await other.look()).answer, m.base('NEW', SMALL).names)
  await page.open()
  await page.look()
  await m.warm(other, SMALL)
  return { program, page, other }
}

// Two acts in one write: `value` for the page's core, and a stroke of somebody else behind it.
async function stroke2(page, value, other, number, check) {
  const { program } = page
  const first = page.id(), second = other.id(), made = stroke(number)
  const text = JSON.stringify(page.request(first, { value })) + '\n' + JSON.stringify(other.request(second, made)) + '\n'
  const sent = program.write(text)
  const [ahead, behind] = await program.lines(2)
  check(ahead, first)
  const answer = program.read(behind)
  other.checkAnswer(answer, second, { landed: '*' })
  other.change(answer.act, [['*', nameOf(made)]])
  await program.counts()
  return { sent, ahead: ahead.time, behind: behind.time }
}

// Two cores. Neither can tell the time. Counting in a long text takes long and is few Starlark steps.
function writeCores(m) {
  const cores = m.file('cores')
  fs.mkdirSync(cores, { recursive: true })
  fs.writeFileSync(path.join(cores, 'runaway.star'), `def run(input):
    text = "a" * 8000000
    for i in range(200000):
        text.count("b")
    return {"value": {"done": "it was not stopped"}, "parts": []}
`)
  fs.writeFileSync(path.join(cores, 'busy.star'), `def run(input):
    loops = input["parts"][3]["value"]
    text = "a" * 1000000
    for i in range(loops):
        text.count("b")
    return {"value": {"done": {"busy": loops}}, "parts": []}
`)
  return cores
}

// What came out of a core, each time, as the log has it.
function outputsOf(log, core) {
  const handles = {}, outputs = []
  for (const line of fs.readFileSync(log, 'utf8').split('\n').slice(1, -1)) {
    const entry = JSON.parse(line.slice(65))
    for (const h of entry.handles) handles[nameOf(h)] = h
    for (const c of entry.crossings) if (handles[c.f]?.value?.core === core) outputs.push(handles[c.z])
  }
  return outputs
}

// ---------------------------------------------------------------- running parts

const hashOf = file => createHash('sha256').update(fs.readFileSync(file)).digest('hex')

// The folder for the logs belongs to one pair of programs and one canvas.
function begin(m) {
  const setup = { canvas: m.canvas, OLD: hashOf(m.binaries.OLD), NEW: hashOf(m.binaries.NEW) }
  if (!fs.existsSync(m.logs)) {
    fs.mkdirSync(m.logs)
    fs.writeFileSync(m.file(MARKER), JSON.stringify(setup))
  }
  must(fs.existsSync(m.file(MARKER)), `${m.logs} is there and was not made by measure.js`)
  const before = JSON.parse(fs.readFileSync(m.file(MARKER)))
  must(isDeepStrictEqual(before, setup), `${m.logs} was made for other programs or another canvas. Run \`clean\` first`, before)
  return setup
}

async function runPart(m, part) {
  if (part === 'clean') return parts.clean(m)
  const setup = begin(m)
  m.part = part
  m.save({
    begin: part, at: new Date().toISOString(), ...setup, samples: m.samples, seconds: m.seconds,
    machine: `${os.cpus()[0].model}, ${os.cpus().length} cores, ${os.type()} ${os.release()}, Node ${process.version}`, load: os.loadavg(),
  })
  console.error(`${part} …`)
  const began = now()
  let tooLong
  const limit = new Promise((_, stop) => {
    tooLong = setTimeout(() => { endAll(); stop(new Wrong(`${part} took more than ${PART_LIMIT / 1e3} s`)) }, PART_LIMIT)
  })
  try {
    if (part !== 'prepare') {
      // The system checks a program when it is first run. Both are run once, uncounted.
      for (const version of ['OLD', 'NEW']) {
        const program = m.start(version, SMALL)
        await program.counts()
        await m.end(program)
      }
    }
    const unfinished = await Promise.race([parts[part](m), limit])
    const took = (now() - began) / 1e3
    m.save({ end: part, at: new Date().toISOString(), took, unfinished, load: os.loadavg() })
    console.error(`${part}: ${took.toFixed(0)} s${unfinished ? `, ${unfinished}. Run it again to go on` : ''}`)
    return unfinished
  } catch (e) {
    m.save({ stopped: part, at: new Date().toISOString(), why: e.message })
    throw e
  } finally {
    clearTimeout(tooLong)
  }
}

// ---------------------------------------------------------------- the table

function median(values) {
  const v = [...values].sort((a, b) => a - b), half = v.length / 2
  return v.length % 2 ? v[Math.floor(half)] : (v[half - 1] + v[half]) / 2
}

// The smallest sample that at least 95 in 100 samples are not above.
function percentile95(values) {
  return [...values].sort((a, b) => a - b)[Math.ceil(values.length * 95 / 100) - 1]
}

const NUMBERS = {
  answer_ms: 'request written → answer read, ms',
  view_ms: 'request written → view or full look that has it read, ms',
  look_ms: 'full look alone, request → read, ms',
  syncs: 'syncs',
  entries: 'entries in the log',
  bytes: 'bytes of log',
  request_bytes: 'bytes of the request(s)',
  answer_bytes: 'bytes of the answer',
  view_bytes: 'bytes of the view or full look',
  sync_ms: `append ${SYNC_BYTES} bytes and sync, ms`,
  first_answer_ms: 'start → first answer (stats), ms',
  session_ms: 'opening a session, ms',
  first_look_ms: 'start → first full look read, ms',
  look_bytes: 'bytes of the full look',
  opened_peak: 'peak of the supervisor after the first full look, MiB',
  drawn_peak: 'peak of the supervisor after the strokes, MiB',
  worker_opened_peak: 'peak of the worker after the first full look, MiB',
  worker_drawn_peak: 'peak of the worker after the strokes, MiB',
  last_answer_ms: 'written → last answer read, ms',
  last_view_ms: 'written → view with all of it read, ms',
  views: 'views',
  views_bytes: 'bytes of all views',
  stopped_ms: 'request written → answer that it was stopped, ms',
  behind_ms: 'both written → answer to the stroke, ms',
  after_stop_ms: 'answer that it was stopped → answer to the stroke, ms',
  start_ms: 'more than with a worker that was there, by the medians, ms',
  busy_alone_ms: 'the act ahead, when alone, ms',
  stroke_alone_ms: 'the stroke, when alone, ms',
  queue_ms: 'queue delay: the stroke behind less the stroke alone, ms',
  queue_more_ms: 'queue delay less the act ahead when alone, ms',
  own_ms: 'answer to the act ahead → answer to the stroke, ms',
}

const LEFT_OUT = [
  'OLD sends no views. A page of OLD can draw its own stroke from the answer alone: that is the row "stroke", one sync. To be shown a state, whoever made it, it can only ask for a full look: that is "stroke, then a full look", and that look is a crossing that OLD syncs too. NEW sends its view without being asked.',
  'Times are from just before the request is handed to the pipe until Node has read the chunk with the end of the line. Making the request, and parsing and checking what came, are not in them. Node\'s own reading of the pipe is, and for a large look that is part of the number. Node\'s pipes are local sockets, which hold less than an ordinary pipe. Nothing here is drawn on a screen.',
  'The next stroke is sent when the one before was answered, shown and reported. A person draws one in a second or so, when the processor may have slowed down or its caches be cold. That is not in the numbers.',
  'Syncs are what each program says of itself. The bytes were compared with the size of the file. `stats` is asked between acts, of both, outside of the times.',
  'NEW\'s bytes and syncs for a stroke have one report in them, the one for the view before: it is written with the next act. OLD has no reports.',
  'NEW\'s act has the scene in it, with a small view and brush and no pending requests, except in the burst, where each act names those before it. OLD\'s act has none of this.',
  `The strokes at ${SMALL} are drawn with ${SMALL + WARM} to ${SMALL + WARM + 9} on the canvas. Every block starts the program anew on a copy of the same log. The first stroke after a start is listed by itself, and the second is not listed, for both.`,
  'Opening: the log was just written, so it is in memory. Reading it from a cold disk is not in the numbers. Making the process is. NEW writes a `boot` when it opens, and a session after that. The first full look is asked for after the first answer, and for NEW after its session was opened.',
  'Memory is `phys_footprint_peak`, the kernel\'s record for the life of a process, as `footprint` prints it. It leaves out the program\'s own code and other clean pages of files. OLD runs its cores in its one process, so its number has in it what is in the worker\'s in NEW. When Go collects garbage changes it from run to run.',
  'A burst is one write on one connection. NEW takes its requests in order, so a report of the first view waits behind the acts. The report of the last view is not in its bytes; that of the view before the burst is.',
  'Undo: the bytes of log are the whole entry, with the report of the view before in it.',
  'Starting a worker cannot be seen from outside. What is shown is how much longer a stroke takes than with a worker that was there, and compiling the canvas again is in it. For the stroke sent with the stopped core it is counted from the answer that says so. What NEW does before that answer is in the time until that answer, and a worker that is started at once is not waited for by the stroke half a second later. Both actors are on one connection.',
  'Queue delay is the wait behind one act on the same connection. The act ahead takes its time in the worker and in a sync of its own. It was measured alone just before and after, as was the stroke.',
  `The canvas of \`queue\` begins with ${SMALL} strokes and gets three more for each sample. That of \`runaway\` begins with ${SMALL} and gets about thirty.`,
  'p95 is the smallest sample that 95 in 100 are not above. With fewer than 20 samples the largest is shown instead.',
]

// The last whole run of each part. What else is in the file goes into the notes.
function readRuns(out, notes) {
  const runs = {}
  let open
  for (const text of fs.readFileSync(out, 'utf8').split('\n').filter(Boolean)) {
    const line = JSON.parse(text)
    if ('kind' in line) open.lines.push(line)
    else {
      if (open && line.begin) notes.push(`\`${open.begin}\` at ${open.at} did not end, and is not shown`)
      if (line.stopped) notes.push(`\`${line.stopped}\` was stopped at ${line.at}, and is not shown: ${line.why}`)
      if (line.end && !line.unfinished) {
        if (runs[line.end] && line.end !== 'prepare') notes.push(`\`${line.end}\` was run more than once. The last is shown`)
        runs[line.end] = { ...open, took: line.took, loadAfter: line.load }
      }
      open = line.begin && { ...line, lines: [] }
    }
  }
  if (open) notes.push(`\`${open.begin}\` at ${open.at} did not end, and is not shown`)
  return runs
}

function table(out) {
  const notes = [], print = []
  const runs = readRuns(out, notes)
  const all = Object.values(runs)
  must(all.length, `${out} has no part that was completed`, notes)
  for (const key of ['OLD', 'NEW', 'canvas', 'machine'])
    must(new Set(all.map(r => r[key])).size === 1, `The parts in ${out} do not have the same ${key}. Use a new file`, all.map(r => [r.begin, r[key]]))

  const [first] = all
  print.push('# OLD and NEW, measured in turn', '',
    `${first.machine}. OLD is ${first.OLD.slice(0, 16)}, NEW is ${first.NEW.slice(0, 16)} (SHA-256).`, '')
  if (first.canvas !== 2000 || all.some(r => r.samples !== 200))
    print.push(`**This was a trial**, with ${first.canvas} strokes for the large canvas and ${[...new Set(all.map(r => r.samples))].join(', ')} samples. Its numbers say nothing.`, '')

  const show = (name, value) => name.endsWith('_ms') ? value.toFixed(2)
    : name.endsWith('_peak') ? (value / 2 ** 20).toFixed(1)
    : String(Math.round(value * 100) / 100)
  const load = l => l.map(n => n.toFixed(1)).join(' ')
  for (const part of Object.keys(parts)) {
    const run = runs[part]
    if (!run?.lines.length) continue
    print.push(`## ${part}`, '', `${run.at}, ${run.took.toFixed(0)} s. Load average before: ${load(run.load)}, after: ${load(run.loadAfter)}.`, '',
      '| canvas | program | what | number | median | p95 | samples |', '|--:|---|---|---|--:|--:|--:|')
    const rows = new Map()
    for (const { program, kind, canvas, numbers } of run.lines)
      for (const [name, value] of Object.entries(numbers)) {
        const key = JSON.stringify([canvas, program, kind, name])
        if (!rows.has(key)) rows.set(key, [])
        rows.get(key).push(value)
      }
    for (const [key, values] of rows) {
      const [canvas, program, kind, name] = JSON.parse(key)
      const high = values.length < 20 ? `max ${show(name, Math.max(...values))}` : show(name, percentile95(values))
      print.push(`| ${canvas ?? ''} | ${program} | ${kind} | ${NUMBERS[name]} | ${show(name, median(values))} | ${high} | ${values.length} |`)
    }
    if (part === 'runaway') for (const [kind, ms] of workerStarts(rows))
      print.push(`| ${SMALL} | NEW | ${kind} | ${NUMBERS.start_ms} | ${show('start_ms', ms)} | | |`)
    print.push('')
  }
  print.push('## What the numbers leave out', '', ...LEFT_OUT.map(l => `- ${l}`), '')
  const missing = Object.keys(parts).filter(p => p !== 'clean' && !runs[p])
  if (missing.length) notes.push(`Not run to the end: ${missing.join(', ')}`)
  if (fs.existsSync(out + '.logs')) notes.push(`The logs are still in ${out}.logs. The part \`clean\` removes them`)
  if (notes.length) print.push('## About this file', '', ...notes.map(n => `- ${n}`), '')
  return print.join('\n')
}

// Worked out from medians, so it has no samples of its own.
function workerStarts(rows) {
  const typical = (kind, name) => median(rows.get(JSON.stringify([SMALL, 'NEW', kind, name])))
  const there = typical('stroke, the worker being there', 'answer_ms')
  return [
    ['a core that is stopped, and a stroke of somebody else sent with it', 'after_stop_ms'],
    ['stroke, half a second after a core was stopped', 'answer_ms'],
  ].map(([kind, name]) => [kind, typical(kind, name) - there])
}

// ---------------------------------------------------------------- the command line

function commandLine(args) {
  const options = { canvas: 2000, samples: 200, seconds: 45, keep: false }
  const words = []
  for (let i = 0; i < args.length; i++) {
    const name = args[i].replace(/^--/, '')
    if (name === args[i]) words.push(name)
    else if (name === 'keep') options.keep = true
    else {
      must(Object.hasOwn(options, name), `There is no option --${name}`)
      options[name] = Number(args[++i])
      must(Number.isInteger(options[name]) && options[name] > 0, `--${name} needs a whole number above 0`)
    }
  }
  must(options.canvas > SMALL, `--canvas has to be more than ${SMALL}`)
  must(options.seconds <= 60, '--seconds has to be at most 60')
  return { words, options }
}

async function main(args) {
  const { words, options } = commandLine(args)
  if (words[0] === 'table' && words.length === 2) return console.log(table(words[1]))
  must(words.length >= 3, 'node measure.js OLD NEW OUT [part…], or node measure.js table OUT')
  const [old, fresh, out, ...asked] = words
  for (const part of asked) must(Object.hasOwn(parts, part), `There is no part ${part}. There are: ${Object.keys(parts).join(' ')}`)
  const m = new Measuring({ OLD: path.resolve(old), NEW: path.resolve(fresh) }, path.resolve(out), options)
  for (const part of asked.length ? asked : Object.keys(parts)) {
    // When all parts were asked for, an unfinished `prepare` goes on.
    while (await runPart(m, part) && !asked.length);
  }
}

if (require.main === module) {
  process.on('exit', endAll)
  for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.on(signal, () => process.exit(1))
  main(process.argv.slice(2)).catch(e => {
    console.error(e instanceof Wrong ? `Stopped: ${e.message}` : e)
    process.exit(1)
  })
}

module.exports = { median, percentile95, stroke, nameOf }
