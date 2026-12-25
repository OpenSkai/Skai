'use strict'
// Our own version of the canvas rules, from SPEC.md "The canvas" only. Slow and plain.
// places, scene: name -> [handle or null, act], as it is now and as the actor saw it.
// acts: n -> { by, changes: { place: [was, now] } }.
// Answers { done: test, put: { place: [content, act] } or null, kind }.
// A content is a handle's name, null, or { test(handle) } where the spec leaves something open.
const isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v)
const keys = (v, ...k) => isObject(v) && Object.keys(v).length === k.length && k.every(x => Object.hasOwn(v, x))
const eq = (a, b) => JSON.stringify(a) === JSON.stringify(b)
const number = n => typeof n === 'number' && Number.isFinite(n)
const text = v => typeof v === 'string' && v.length > 0
const repeats = l => new Set(l).size !== l.length

function mark(v) {
  return Array.isArray(v.points) && v.points.length >= 2 && v.points.every(p => Array.isArray(p) && p.length === 2 && p.every(number)) &&
    typeof v.color === 'string' && /^#[0-9a-fA-F]{6}$/.test(v.color) && number(v.size) && v.size > 0
}

function canvas({ places, scene, acts, n, by, made, madeHandle }) {
  const v = made.value, me = '#' + n, now = p => { const e = places.get(p); return e ? [e[0], e[1]] : [null, 0] }
  const refused = { kind: 'refused', done: d => keys(d, 'refused') && typeof d.refused === 'string', put: null }
  const lost = (named, loose) => {
    const there = [...new Set(named.map(p => now(p)[0]).filter(h => h !== null))]
    const test = h => isObject(h.value) && keys(h.value, 'lost', 'by') && typeof h.value.lost === 'string' && (h.value.by === by || eq(h.value.by, { actor: by })) &&
      h.parts[0] === madeHandle && eq(loose ? h.parts.slice(1).sort() : h.parts.slice(1), loose ? [...there].sort() : there)
    return { kind: 'lost', done: d => keys(d, 'lost') && typeof d.lost === 'string', put: { ['lost/' + me]: [{ test, says: `lost by ${by}, then ${there}` }, n] } }
  }
  const empty = l => Object.fromEntries(l.map(p => [p, [null, n]]))
  if (keys(v, 'points', 'color', 'size')) return mark(v) ? { kind: 'landed', done: d => eq(d, { landed: '*' }), put: { [me]: [madeHandle, n] } } : refused
  const list = keys(v, 'erase') ? v.erase : keys(v, 'combine', 'as') ? v.combine : null
  if (list) {
    if (!Array.isArray(list) || !list.length || !list.every(text) || repeats(list) || list.some(p => p.startsWith('lost/')) || made.parts.length !== list.length) return refused
    // It was there in the scene, and it is there now.
    if (list.some((p, i) => (scene.get(p)?.[0] ?? null) !== made.parts[i])) return refused
    if (list.some((p, i) => now(p)[0] === null || now(p)[0] !== made.parts[i])) return lost(list)
    if ('erase' in v) return { kind: 'erased', done: d => eq(d, { erased: list }), put: empty(list) }
    const was = list.map(p => now(p)[0])
    const test = h => keys(h.value, 'as', 'of') && eq(sorted(h.value), sorted({ as: v.as, of: list })) && eq(h.parts, was)
    return { kind: 'combined', done: d => eq(d, { landed: '*' }), put: { ...empty(list), [me]: [{ test, says: `the combination of ${list}` }, n] } }
  }
  if (keys(v, 'undo')) {
    const act = Number.isInteger(v.undo) && v.undo < n ? acts.get(v.undo) : null
    if (!act || act.by !== by) return refused
    const changed = Object.keys(act.changes).sort()
    if (changed.some(p => !eq(now(p), act.changes[p][1].slice(0, 2)))) return lost(changed, true)
    return { kind: 'undone', done: d => eq(d, { undone: v.undo }), put: Object.fromEntries(changed.map(p => [p, act.changes[p][0].slice(0, 2)])) }
  }
  return refused
}
const sorted = v => Array.isArray(v) ? v.map(sorted) : isObject(v) ? Object.fromEntries(Object.keys(v).sort().map(k => [k, sorted(v[k])])) : v
const fits = (want, handle, H) => want === null || typeof want === 'string' ? want === handle : handle !== null && want.test(H(handle))

// What is wrong with an outcome, or ''. changes: { place: [was, now] }.
function differs(want, done, changes, H) {
  if (!want.done(done)) return `expected it to be ${want.kind}, received done ${JSON.stringify(done)}`
  const names = Object.keys(changes ?? {}).sort(), due = Object.keys(want.put ?? {}).sort()
  if (!eq(names, due)) return `${want.kind}: expected ${due} to change, received ${names}`
  for (const p of due) {
    const [h, act] = want.put[p], got = changes[p][1]
    if (!fits(h, got[0], H) || act !== got[1]) return `${want.kind}: ${p} should hold ${JSON.stringify(h?.says ?? h)} as act ${act} left it, received ${JSON.stringify(got)} ${JSON.stringify(got[0] && H(got[0]))?.slice(0, 300)}`
  }
  return ''
}
module.exports = { canvas, differs, fits }
