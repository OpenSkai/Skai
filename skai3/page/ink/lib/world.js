'use strict'
// One log, and the pages that follow each other on it. Lines wait in two queues, and the caller says which goes next.
const path = require('path'), fs = require('fs')
const { Differs, clone } = require('./base')
const { Supervisor } = require('./supervisor')
const { Paper, readings } = require('./paper')
if (!process.env.SKAI_INK) throw new Error('SKAI_INK has to name ink.js')
const Ink = require(path.resolve(process.env.SKAI_INK))

const SECONDS = 100, DEADLINE = Date.now() + SECONDS * 1000   // no test process is left behind, whatever it is given
const FUNCTION = 'on, then drawn, saved, last and aside'
const write = o => { if (process.env.SKAI_RUNS) fs.appendFileSync(process.env.SKAI_RUNS, JSON.stringify(o) + '\n') }

class World {
  constructor({ plan, actor, id, run, entries = [] } = {}) {
    this.sup = new Supervisor({ actor, plan })
    this.made = 0
    this.sample = id && id()                 // all ids of one test are as long as each other
    this.newId = id || (() => 'r' + ++this.made)
    this.open = readings(); this.run = run || null
    this.history = []; this.up = []; this.down = []; this.lines = []; this.ids = []
    this.everMade = new Map(); this.finished = new Set(); this.events = 0; this.lives = 0; this.k = 0
    this.start(entries)
  }
  start(entries) {
    this.up = []; this.down = []; this.lines = []; this.ids = []; this.lives++
    this.ink = Ink({ id: () => { const i = this.newId(); this.ids.push(i); return i } })
    this.page = new Paper(this.sup, this.open)
    this.page.sample = this.sample
    this.event({ line: this.sup.connect() })
    this.event({ recover: clone(entries) })
  }
  event(ev, light) {                        // light: the paper is not compared; for the many points of one mark
    if (Date.now() > DEADLINE) { console.error('this file took longer than ' + SECONDS + ' seconds, and ends itself'); process.exit(1) }
    const before = this.ids.length, given = clone(ev)
    let effects, drawn, saved, last, aside
    this.events++
    const h = { life: this.lives, event: given }
    if (!light) this.history.push(h)
    try {
      effects = clone(this.ink.on(ev))
      drawn = light ? undefined : clone(this.ink.drawn())
      saved = this.ink.saved()
      aside = this.ink.aside()
      last = light ? undefined : this.ink.last()
      if (last !== undefined) last = clone(last)
    } catch (e) { throw new Differs('on(event) → [effects]', 'no exception', String(e && e.stack)) }
    const ids = this.ids.slice(before), output = { effects, drawn, saved, last, aside }
    h.ids = ids; h.output = output
    if (this.run && !light) write({ case: this.run.case, function: FUNCTION, input: { life: this.lives, event: given, ids }, output, spec: this.run.spec })
    this.page.step(given, effects, ids, drawn, saved, last, aside)
    for (const e of effects) {
      if (e.send) this.up.push(e.send)
      if (e.drop !== undefined) this.finished.add(e.drop)
      if (e.keep && !this.everMade.has(e.keep.request.id)) this.everMade.set(e.keep.request.id, clone(e.keep))
    }
    return effects
  }
  // ---- the pipe
  take() { this.down.push(...this.sup.line(this.up.shift())) }                                        // the supervisor reads one line
  takeAll() { while (this.up.length) this.take() }
  ready() { while (!this.down.length && this.up.length) this.take(); return this.down.length > 0 }     // it reads no more than it must
  deliver(i = 0) { const [l] = this.down.splice(i, 1); this.lines.push(clone(l)); return this.event({ line: l }) }
  next() { return this.ready() ? this.deliver() : null }
  other(by, value, parts) { const [r, lines] = this.sup.other(by, value, parts); this.down.push(...lines); return r }
  end(id = this.sup.running()[0]) { this.down.push(...this.sup.end(id)) }                               // a command that an act waited for ends
  settle(check = true) {
    for (let i = 0; this.ready(); i++) { if (i > 5000) throw new Differs('it comes to an end', 'quiet', 'still talking after 5000 lines'); this.deliver() }
    if (check) this.page.quiet()
  }
  // the supervisor ends and the pipes with it (Studio tells the page to end its mark), or the page's own process dies and
  // the supervisor and its commands go on; then the next start
  restart(crash) {
    if (!crash) this.event({ quit: true })
    const file = [...this.page.kept.values()]
    this.sup.disconnect(crash)
    this.start(file)
  }
  // ---- the pen
  look() { const k = ++this.k; return { view: { x: k, y: -k / 3, scale: 1 + k / 7, width: 800 + k, height: 600 }, brush: { color: '#' + (0x100000 + k * 4099).toString(16).slice(-6), size: 1 + k / 4 } } }
  pen(x = this.k * 10 + .5, y = 7.25) { return this.event({ down: [x, y], ...this.look() }) }
  stroke(x = this.k * 10 + .5, y = 7.25) { this.pen(x, y); this.event({ move: [x + 3, y + 1 / 3] }); return this.event({ up: true }) }
  undo() { return this.event({ undo: true, ...this.look() }) }
  // nothing that was ever made is lost, and nothing is there twice
  whole() {
    for (const [id, e] of this.everMade) if (!this.finished.has(id) && !this.page.kept.has(id)) throw new Differs('Nothing is lost: it was answered, or it is kept', e, null)
    const names = new Set()
    for (const a of this.sup.acts.values()) if (a.id) { if (names.has(a.id)) throw new Differs('nothing is there twice', 1, a.id); names.add(a.id) }
  }
  placesOf(by = this.sup.actor) {           // where somebody's marks are now
    return this.sup.paper(this.sup.now).filter(p => { const n = /^#(\d+)$/.exec(p.place); return n && this.sup.acts.get(+n[1]).by === by })
  }
}

// a step where the two versions differed, with both, for somebody who was not there
function differs(name, spec, input, world, e) {
  const last = world && world.history[world.history.length - 1]
  write({ case: name, function: FUNCTION, input: { ...input, events: world ? world.history.map(h => ({ life: h.life, event: h.event, ids: h.ids })) : null },
    output: { differed: world ? world.history.length : null, page: last ? last.output : null, second: { rule: e.rule || String(e), expected: e.expected, got: e.got } }, spec })
}
// a check that is a script: every event is a line
function script(name, spec, f) {
  return () => {
    let w = null
    const make = o => (w = new World({ ...o, run: { case: name, spec } }))
    try { f(make) } catch (e) { differs(name, spec, {}, w, e); throw e }
  }
}
module.exports = { World, Ink, script, write, differs, FUNCTION }
