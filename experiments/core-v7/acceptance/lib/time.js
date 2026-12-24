'use strict'
// A second implementation of SPEC.md "The projection", written to be obvious rather than
// quick, and worked out only from handles read back through the host interface.
const { assert, short } = require('./harness.js')
const isInput = h => h.definition.producer === 'input@1'

// Every handle the projection walks: the root's revisions that are not undone, every
// observer's revisions, and inputs. An input is found through what was made from it, so
// `made` also takes revisions since undone: their inputs are still inputs. The inputs of
// hold and undo cannot be found. Nothing is made from them, so no path runs through one,
// and they refer to an observer, never to the root, so they change no answer.
async function walked(s, { people = ['human', 'ai'], made = [], target = 'c' } = {}) {
  const all = new Map(), root = await s.chain((await s.state(undefined, target)).handle, target)
  for (const h of root) all.set(h, { kind: 'root', ...(await s.read(h, target)) })
  for (const name of people) for (const h of await s.chain((await s.observer(name, target)).handle, target)) all.set(h, { kind: 'observer', ...(await s.read(h, target)) })
  for (const h of new Set([...root, ...made])) for (const d of (await s.read(h, target)).definition.dependencies) { const v = await s.read(d, target); if (isInput(v)) all.set(d, { kind: 'input', ...v }) }
  return all
}
function joined(a, b) {
  return a.definition.dependencies.includes(b.handle) || b.definition.dependencies.includes(a.handle) ||
    (a.kind === 'observer' && a.definition.previous === b.handle) || (b.kind === 'observer' && b.definition.previous === a.handle)
}
// Fewest steps from one handle to every other it can reach.
function times(all, from) {
  const near = new Map([...all.keys()].map(h => [h, []]))
  for (const [h, v] of all) for (const o of new Set([...v.definition.dependencies, v.definition.previous])) if (all.has(o) && joined(v, all.get(o))) { near.get(h).push(o); near.get(o).push(h) }
  const time = new Map([[from, 0]]); let edge = [from]
  for (let t = 1; edge.length; t++) { const next = []; for (const h of edge) for (const o of near.get(h)) if (!time.has(o)) { time.set(o, t); next.push(o) } edge = next }
  return time
}
function seen(all, from) {
  if (from === null) return new Map()
  const time = times(all, from), out = new Map()
  for (const [h, v] of all) if (v.kind === 'root' && time.has(h)) out.set(h, { time: time.get(h), mass: 0 })
  for (const [r, v] of all) if (time.has(r)) for (const h of new Set(v.definition.dependencies)) if (out.has(h)) out.get(h).mass += 1 / (1 + time.get(r))
  return out
}
// The order asked for, by the masses as they were reported.
function ordered(list, why) {
  for (let i = 1; i < list.length; i++) {
    const a = list[i - 1], b = list[i], fine = a.mass !== b.mass ? a.mass > b.mass : a.time !== b.time ? a.time < b.time : a.handle < b.handle
    assert.ok(fine, `${why}: heaviest first, then soonest, then by handle; received ${short(a)} before ${short(b)}`)
  }
}
// Compares one answer of `view` with ours. Without `from` it starts at the observer in `by`.
async function agree(s, all, { from, by = 'human', target = 'c' }, why = 'view') {
  const got = await s.view({ from, by, target }), start = from ?? (await s.observer(by, target)).handle, want = seen(all, start)
  why = `${why}, seen from ${from ?? by}`
  assert.equal(got.from, start, why)
  const have = new Map(got.seen.map(e => [e.handle, e])); assert.equal(have.size, got.seen.length, `${why}: a handle is there twice`)
  // Whether a revision sees itself, at time 0, is not said.
  if (want.has(start) && !have.has(start)) want.delete(start)
  for (const [h, w] of want) { const g = have.get(h); assert.ok(g, `${why}: ${h} has time ${w.time} but is not in seen`); assert.equal(g.time, w.time, `${why}: time of ${h}`); assert.ok(Math.abs(g.mass - w.mass) < 1e-9, `${why}: mass of ${h}: expected ${w.mass}, received ${g.mass}`) }
  for (const h of have.keys()) assert.ok(want.has(h), `${why}: ${h} is in seen, but ${all.get(h)?.kind === 'root' ? 'there is no way to it' : 'is not a revision of the root that is walked'}`)
  ordered(got.seen, why)
  return got
}
module.exports = { walked, times, seen, agree, ordered, isInput }
