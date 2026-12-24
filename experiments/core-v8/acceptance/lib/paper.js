'use strict'
// What an actor can send to the canvas, and where everything on it is, by the rules in SPEC.md.
const { assert, short, hash } = require('./harness.js')
const center = hash('canvas')  // the canvas's beginning
const mark = path => ({ value: { path }, parts: [] })
const some = x => x ? [x] : []
const place = (thing, dx = 0, dy = 0, from) => ({ value: { op: 'place', dx, dy }, parts: [thing, ...some(from)] })
const draw = (path, dx, dy, from) => place(mark(path), dx, dy, from)
const type = (core, args, dx = 0, dy = 0, from) => ({ value: { op: 'place', dx, dy, core, args }, parts: some(from) })
const word = (text, dx, dy, from) => type('word', { text }, dx, dy, from)
const char = (letter, dx, dy, from) => type('char', { letter }, dx, dy, from)
const copy = (last, dx = 0, dy = 0, from) => ({ value: { op: 'copy', dx, dy }, parts: [last, ...some(from)] })
const combine = (core, args, lasts) => ({ value: { op: 'combine', core, args }, parts: lasts })
const move = (last, dx = 0, dy = 0, from) => ({ value: { op: 'move', dx, dy }, parts: [last, ...some(from)] })
const remove = last => ({ value: { op: 'remove' }, parts: [last] })
const undo = version => ({ value: { op: 'undo' }, parts: [version] })

const number = n => typeof n === 'number' && Number.isFinite(n)
const isMark = h => Array.isArray(h.value?.path)
// item -> [x, y], following "from", which may lead through what is gone but never in a loop.
function positions(items) {
  const all = new Map(items.map(i => [i.item, i])), out = new Map()
  assert.equal(all.size, items.length, 'item names must be unique')
  const at = (name, path = []) => {
    if (out.has(name)) return out.get(name)
    assert.ok(!path.includes(name), `"from" forms a loop: ${short([...path, name])}`)
    const i = all.get(name); assert.ok(i, `"from" names ${name}, which is neither an item nor the canvas's beginning`)
    const [x, y] = i.from === center ? [0, 0] : at(i.from, [...path, name])
    out.set(name, [x + i.dx, y + i.dy]); return out.get(name)
  }
  for (const i of items) {
    assert.deepEqual(Object.keys(i).sort(), ['dx', 'dy', 'from', 'gone', 'item', 'last', 'thing'], `an item, received ${short(i)}`)
    assert.ok(number(i.dx) && number(i.dy) && typeof i.gone === 'boolean', short(i)); at(i.item)
  }
  const lasts = items.filter(i => !i.gone).map(i => i.last); assert.equal(new Set(lasts).size, lasts.length, 'among the items that are not gone, no two have the same `last`')
  return out
}
// Every mark inside a thing, in the thing's own coordinates.
async function marksIn(s, thing) {
  const h = await s.read(thing); if (isMark(h)) return [{ mark: thing, points: h.value.path }]
  const { at } = h.value, out = []; assert.ok(Array.isArray(at) && at.length === h.parts.length, `expected one place for each part of ${short(h)}`)
  for (const [i, p] of at.entries()) {
    assert.deepEqual(Object.keys(p).sort(), ['dx', 'dy'], `a place inside a thing is {dx, dy}, received ${short(p)}`); assert.ok(number(p.dx) && number(p.dy), short(p))
    for (const m of await marksIn(s, h.parts[i])) out.push({ mark: m.mark, points: m.points.map(([x, y]) => [p.dx + x, p.dy + y]) })
  }
  return out
}
// Every mark that is on the canvas, not gone, with its points where they really are.
async function strokes(s, items) {
  const at = positions(items), out = []
  for (const i of items.filter(i => !i.gone)) { const [x, y] = at.get(i.item); for (const m of await marksIn(s, i.thing)) out.push({ item: i.item, mark: m.mark, points: m.points.map(p => [p[0] + x, p[1] + y]) }) }
  return out
}
const near = (a, b) => a.length === b.length && a.every(([x, y], i) => Math.abs(x - b[i][0]) < 1e-6 && Math.abs(y - b[i][1]) < 1e-6)
// The same marks in the same places, whatever items they belong to now.
function unmoved(before, after, why) {
  const left = [...after]
  for (const m of before) { const i = left.findIndex(n => n.mark === m.mark && near(m.points, n.points)); assert.ok(i >= 0, `${why}: mark ${m.mark.slice(0, 10)} is no longer at ${short(m.points, 80)}`); left.splice(i, 1) }
  assert.equal(left.length, 0, `${why}: ${left.length} marks appeared`)
}
// Every act behind a handle, found only by following parts. The way back through the
// version before (a version's first part) and through frames is not taken: those lead
// to everything that ever happened. act -> { actor, frame, output }
async function origins(s, from) {
  const acts = new Map(), done = new Set(), stack = [...from]
  while (stack.length) {
    const name = stack.pop(); if (done.has(name)) continue; done.add(name)
    const h = await s.read(name)
    if (h.value === 'run') { const [actor, frame, output] = h.parts, who = (await s.read(actor)).value.actor; assert.equal(typeof who, 'string', 'the function of an act is an actor'); acts.set(name, { actor: who, frame, output }); stack.push(output); continue }
    const kinds = []; for (const p of h.parts) kinds.push((await s.read(p)).value)
    const version = h.parts.length > 1 && kinds.slice(1).includes('run')
    stack.push(...h.parts.slice(version ? 1 : 0))
  }
  return acts
}
const stem = [[0, 0], [0.5, 7], [0, 15]], arch = [[0, 0], [4, -5.25], [7, 1], [7, 8]], dot = [[0, 0]]
module.exports = { center, copy, mark, place, draw, type, word, char, combine, move, remove, undo, isMark, positions, marksIn, strokes, unmoved, origins, stem, arch, dot }
