'use strict'
// A second implementation of landing, losing and undoing, written to be obvious. It keeps
// a full copy of the canvas for every version. It is told each act before the build is
// asked, says what must happen and to what, and is then shown what did.
//
// Two things are left open by the spec, are taken from the build and counted in
// `readings`: how the place of a combined item is written, and what an undo that is lost
// has in `now`. Everything else must agree exactly.
const { assert, short, nameOf } = require('./harness.js')
const { center, positions } = require('./paper.js')
const list = items => [...items.values()].map(({ acts, ...i }) => i)
const loops = (items, start) => { const seen = new Set([start]); for (let f = items.get(start).from; f !== center; f = items.get(f).from) { if (seen.has(f)) return true; seen.add(f) } return false }

class Model {
  constructor(beginning) { this.now = beginning; this.versions = new Map([[beginning, { items: new Map(), chain: 0 }]]); this.readings = {} }
  get items() { return this.versions.get(this.now).items }
  get live() { return list(this.items).filter(i => !i.gone) }
  note(what) { this.readings[what] = (this.readings[what] || 0) + 1 }
  // The current last of an item if it is there, or of what it was combined into.
  there(name) {
    for (let i = this.items.get(name); i; i = this.versions.get(i.last).op === 'combine' ? this.items.get(i.last) : undefined) if (!i.gone) return [i.last]
    return []
  }

  // What must happen to this output, sent by this actor from a frame of this version.
  // `sets` gives, for each item it changes, its new value. "new" stands for the version.
  judge(output, by, seen) {
    const { op, core, dx = 0, dy = 0 } = output.value, parts = output.parts, frame = this.versions.get(seen)?.items ?? new Map(), items = this.items
    if (op === 'undo') return this.#undo(parts[0], by, seen)
    const had = name => frame.has(name) && !frame.get(name).gone, reached = [], named = []; let why
    for (const last of op === 'place' ? [] : op === 'combine' ? parts : [parts[0]]) {
      const find = m => [...m.values()].find(i => i.last === last && !i.gone), i = find(frame) ?? find(items)
      if (!i) { why ??= 'it was gone in its frame'; continue }
      reached.push(i.item); named.push(i); if (!had(i.item)) why ??= 'not in its frame'; if (op === 'copy') continue
      const now = items.get(i.item); if (now.gone) why ??= 'what it changes is gone'; else if (now.last !== last) why ??= 'what it changes has changed'
    }
    const from = op === 'place' ? parts[core ? 0 : 1] : op === 'move' || op === 'copy' ? parts[1] : undefined
    if (from !== undefined && from !== center) { reached.push(from); if (!had(from)) why ??= 'what it leans on was not in its frame'; else if (items.get(from).gone) why ??= 'what it leans on is gone' }
    const lost = why => ({ verdict: 'lost', why, now: why === 'it was gone in its frame' ? null : new Set(reached.flatMap(n => this.there(n))), copied: op === 'copy' ? named[0] && this.there(named[0].item)[0] : undefined })
    if (why) return lost(why)
    const sets = new Map(), next = new Map(items), acts = named.flatMap(i => [...i.acts]), fresh = { item: 'new', last: 'new', from: from ?? center, dx, dy, gone: false, acts }
    if (op === 'place') sets.set('new', { ...fresh, thing: core ? undefined : nameOf(parts[0]) })
    if (op === 'copy') sets.set('new', { ...fresh, thing: named[0].thing })
    if (op === 'move') { const i = items.get(named[0].item); sets.set(i.item, { ...i, last: 'new', from: from ?? i.from, dx, dy }) }
    if (op === 'remove' || op === 'combine') for (const { item } of named) sets.set(item, { ...items.get(item), last: 'new', gone: true })
    if (op === 'combine') { const first = items.get(named[0].item); sets.set('new', { ...fresh, from: first.from, dx: first.dx, dy: first.dy, thing: undefined }) }
    if (op === 'move') { next.set(named[0].item, sets.get(named[0].item)); if (loops(next, named[0].item)) return lost('a loop') }
    return { verdict: 'land', op, sets }
  }
  #undo(version, by, seen) {
    const v = this.versions.get(version), lost = why => ({ verdict: 'lost', why, undo: true, now: null, may: new Set([...(v?.changes?.keys() ?? [])].flatMap(n => this.there(n))) })
    if (!v?.changes) return lost('not a version')
    if (v.by !== by) return lost('somebody else\'s version')
    if (!this.versions.has(seen) || this.versions.get(seen).chain < v.chain) return lost('a version newer than its frame')
    const sets = new Map(), next = new Map(this.items)
    for (const [n, c] of v.changes) { const now = this.items.get(n); if (now.last !== c.after.last || now.gone !== c.after.gone) return lost('changed since the version it undoes'); const to = c.before ?? { ...now, last: 'new', gone: true }; sets.set(n, to); next.set(n, to) }
    for (const n of sets.keys()) if (loops(next, n)) return lost('undo would make a loop')
    return { verdict: 'land', op: 'undo', sets }
  }

  // Shown the build's new state after an act that landed. Checks every item in it.
  landed({ op, sets }, { by, act, frame, version, state, parts }) {
    const was = this.items, next = new Map(was), changes = new Map(), got = new Map(state.map(i => [i.item, i]))
    for (const [n, to] of sets) {
      const name = n === 'new' ? version : n, i = { ...to, item: name, last: to.last === 'new' ? version : to.last }; if (to.last === 'new') i.acts = new Set([...to.acts, act])
      if (n === 'new') {
        const have = got.get(version); assert.ok(have, 'the new item is on the canvas'); i.thing ??= have.thing; assert.ok(parts.includes(i.thing), 'a version has the new thing among its parts')
        if (op === 'combine') { this.note(have.from === i.from ? 'combined: placed from what the first was placed from' : have.from === center ? 'combined: placed from the center' : 'combined: placed from something else'); const at = positions(state), first = at.get([...sets.keys()][0]); assert.ok(at.get(version).every((x, k) => Math.abs(x - first[k]) < 1e-6), 'the new thing is where the first was'); Object.assign(i, { from: have.from, dx: have.dx, dy: have.dy }) }
      }
      next.set(name, i); changes.set(name, { before: was.get(name), after: i })
    }
    assert.deepEqual(state, list(next), 'every item, in the order they were first placed'); positions(state)
    this.versions.set(version, { items: next, changes, by, frame, op, chain: this.versions.size }); this.now = version
  }
}
module.exports = { Model, list, loops }
