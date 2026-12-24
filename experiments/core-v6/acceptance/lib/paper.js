'use strict'
// Where everything on the canvas is, worked out from state and handles by the rules in SPEC.md "Places".
const { assert, short } = require('./harness.js')
const made = (h, core) => new RegExp(`^${core}@`).test(h.definition.producer)
const finite = n => typeof n === 'number' && Number.isFinite(n)

function goodPlace(p, inside) {
  assert.deepEqual(Object.keys(p).sort(), inside ? ['dx', 'dy', 'scale'] : ['dx', 'dy', 'from', 'scale'], `a place${inside ? ' in a char or word leaves out "from"' : ''}, received ${short(p)}`)
  assert.ok(finite(p.dx) && finite(p.dy) && finite(p.scale) && p.scale > 0, `a place needs finite dx, dy and a scale above 0, received ${short(p)}`)
}
// item -> its position, following "from". Every "from" must be on the canvas, without loops.
function positions(items) {
  const all = new Map(items.map(i => [i.item, i])), out = new Map()
  assert.equal(all.size, items.length, 'item names must be unique')
  const at = (name, path = []) => {
    if (out.has(name)) return out.get(name)
    assert.ok(!path.includes(name), `"from" forms a loop: ${short([...path, name])}`)
    const i = all.get(name); assert.ok(i, `"from" names ${name}, which is not on the canvas`)
    const base = i.from === null ? { x: 0, y: 0 } : at(i.from, [...path, name])
    const p = { x: base.x + i.dx, y: base.y + i.dy, scale: i.scale }; out.set(name, p); return p
  }
  for (const i of items) {
    assert.deepEqual(Object.keys(i).sort(), ['dx', 'dy', 'from', 'item', 'scale', 'thing'], `an item, received ${short(i)}`)
    goodPlace({ from: i.from, dx: i.dx, dy: i.dy, scale: i.scale }); at(i.item)
  }
  return out
}
// Every mark inside a thing, in the thing's own coordinates.
async function marksIn(s, thing, target) {
  const h = await s.read(thing, target)
  if (made(h, 'mark')) return [{ mark: thing, points: h.value.path }]
  const { at } = h.value, parts = h.definition.dependencies, out = []
  assert.ok(Array.isArray(at) && at.length === parts.length, `expected one place for each part of ${short(h)}`)
  for (const [i, p] of at.entries()) {
    goodPlace(p, true)
    for (const m of await marksIn(s, parts[i], target)) out.push({ mark: m.mark, points: m.points.map(([x, y]) => [p.dx + p.scale * x, p.dy + p.scale * y]) })
  }
  return out
}
// Every mark on the canvas with its points where they really are.
async function strokes(s, items, target) {
  const at = positions(items), out = []
  for (const i of items) { const p = at.get(i.item); for (const m of await marksIn(s, i.thing, target)) out.push({ item: i.item, mark: m.mark, points: m.points.map(([x, y]) => [p.x + p.scale * x, p.y + p.scale * y]) }) }
  return out
}
const near = (a, b) => a.length === b.length && a.every(([x, y], i) => Math.abs(x - b[i][0]) < 1e-6 && Math.abs(y - b[i][1]) < 1e-6)
// The same marks in the same places, whatever items they belong to now.
function unmoved(before, after, why) {
  const left = [...after]
  for (const m of before) {
    const i = left.findIndex(n => n.mark === m.mark && near(m.points, n.points))
    assert.ok(i >= 0, `${why}: mark ${m.mark.slice(0, 10)} was at ${short(m.points, 80)}, now at ${short(after.filter(n => n.mark === m.mark).map(n => n.points), 200)}`)
    left.splice(i, 1)
  }
  assert.equal(left.length, 0, `${why}: ${left.length} marks appeared`)
}
const shift = (list, dx, dy) => list.map(m => ({ ...m, points: m.points.map(([x, y]) => [x + dx, y + dy]) }))
const at = (dx = 0, dy = 0, scale = 1, from = null) => ({ from, dx, dy, scale })
// Paths starting at [0,0], so nothing depends on how a shifted path combines with a place.
const stem = [[0, 0], [0.5, 7], [0, 15]], arch = [[0, 0], [4, -5.25], [7, 1], [7, 8]], dot = [[0, 0]]
module.exports = { made, goodPlace, positions, marksIn, strokes, near, unmoved, shift, at, stem, arch, dot }
