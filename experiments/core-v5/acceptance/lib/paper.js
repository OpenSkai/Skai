'use strict'
// A model of one conversation's paper, built only from requests and replies.
const { val, ok, refused, short, assert } = require('./harness.js')
const GAP = 16, EPS = 1e-6
const hit = (a, b) => a.x < b.x + b.width + GAP - EPS && a.x + a.width + GAP - EPS > b.x && a.y < b.y + b.height + GAP - EPS && a.y + a.height + GAP - EPS > b.y
// The closest free position to (x, y) is there, on an edge of a blocker, or where two edges meet.
const least = (n, x, y, blocks) => {
  const xs = [x], ys = [y]; for (const b of blocks) { xs.push(b.x - n.width - GAP, b.x + b.width + GAP); ys.push(b.y - n.height - GAP, b.y + b.height + GAP) }
  const free = xs.flatMap(x => ys.map(y => ({ ...n, x, y }))).filter(p => !blocks.some(b => hit(p, b)))
  return METRICS.map(m => Math.min(...free.map(p => m(p.x - x, p.y - y))))
}
const METRICS = [Math.hypot, (a, b) => Math.abs(a) + Math.abs(b), (a, b) => Math.max(Math.abs(a), Math.abs(b))]
class Paper {
  constructor() { this.notes = new Map(); this.log = [] }
  // Checks one successful reply against every rule in the spec.
  apply(op, v, r) {
    const why = `${op} ${short(v)}`, moved = ok(r, why).moved; assert.ok(moved && typeof moved === 'object', `${why}: expected moved, received ${short(r)}`)
    const before = new Map([...this.notes].map(([k, n]) => [k, { ...n }])); let want = null
    if (op === 'add') { const near = v.near === undefined ? { x: 0, y: 0 } : this.notes.get(v.near); want = { x: near.x + (v.x ?? 0), y: near.y + (v.y ?? 0) }; this.notes.set(v.id, { width: v.width, height: v.height, pinned: false }); assert.ok(moved[v.id], `${why}: a new note must be in moved, received ${short(moved)}`) }
    if (op === 'move') want = { x: v.x, y: v.y }
    for (const [id, p] of Object.entries(moved)) {
      const n = this.notes.get(id); assert.ok(n && Number.isFinite(p.x) && Number.isFinite(p.y), `${why}: moved ${id} to ${short(p)}`)
      const old = before.get(id); if (id !== v.id) assert.ok(old.x !== p.x || old.y !== p.y, `${why}: ${id} is listed but did not move`)
      if (old?.pinned && id !== v.id) assert.fail(`${why}: pinned ${id} moved from ${old.x},${old.y} to ${p.x},${p.y}`)
      n.x = p.x; n.y = p.y
    }
    if (op === 'pin') { this.notes.get(v.id).pinned = v.pinned; assert.deepEqual(Object.keys(moved).filter(id => before.get(id).x !== moved[id].x || before.get(id).y !== moved[id].y), [], `${why}: nothing has to move`) }
    const all = [...this.notes]; all.forEach(([a, p], i) => all.slice(i + 1).forEach(([b, q]) => assert.ok(!hit(p, q), `${why}: ${a} ${short(p)} and ${b} ${short(q)} are closer than ${GAP} on both axes`)))
    if (want) { const s = this.notes.get(v.id), pins = all.filter(([id, n]) => id !== v.id && n.pinned).map(([, n]) => n); const best = least(s, want.x, want.y, pins); const at = METRICS.map(m => m(s.x - want.x, s.y - want.y))
      assert.ok(at.some((d, i) => d <= best[i] + EPS), `${why}: asked for ${short(want)}, landed at ${s.x},${s.y}, ${at[0]} away; pinned notes allow ${best[0]}. Pinned: ${short(pins)}`) }
    return moved
  }
}
// Sends to a notes instance, or through pencils when `conversation` is given.
const paper = (s, target, conversation) => {
  const p = new Paper(); const real = op => conversation && op === 'add' ? 'note' : op
  p.send = (op, v, o) => s.dispatch(target, real(op), conversation ? { conversation, ...v } : v, o)
  p.do = async (op, v, o) => p.apply(op, v, await p.send(op, v, o))
  // Reads where a note really is: a far probe lands exactly at its offset from it.
  p.where = async (id, at) => { const probe = `probe ${id} ${at}`; const m = ok(await p.send('add', { id: probe, text: '', width: 1, height: 1, near: id, x: 0, y: at }), 'probe').moved[probe]; assert.ok(m, 'a probe must be in moved'); return { x: m.x, y: m.y - at } }
  p.verify = async (why, base = 100000) => { let i = 0; for (const [id, n] of p.notes) { const q = await p.where(id, base + 1000 * i++); assert.ok(Math.abs(q.x - n.x) < 1e-3 && Math.abs(q.y - n.y) < 1e-3, `${why}: expected ${id} at ${n.x},${n.y}, found it at ${q.x},${q.y}`) } }
  return p
}
const random = seed => () => { seed = seed + 0x6d2b79f5 | 0; let t = Math.imul(seed ^ seed >>> 15, 1 | seed); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296 }
// A repeatable list of operations in a small area, so that notes collide.
const scenario = (seed, length) => {
  const r = random(seed), int = (a, b) => a + Math.floor(r() * (b - a + 1)), ids = [], pinned = new Set(), out = []
  for (let i = 0; i < length; i++) {
    const k = r(), pick = () => ids[int(0, ids.length - 1)]; const free = ids.filter(id => !pinned.has(id))
    if (ids.length < 3 || k < 0.4) { const id = `n${i}`; out.push(['add', { id, text: `note ${i}`, width: int(20, 120), height: int(10, 60), ...(ids.length && r() < 0.5 && { near: pick() }), ...(r() < 0.8 && { x: int(-120, 120), y: int(-80, 80) }) }]); ids.push(id) }
    else if (k < 0.75 && free.length) out.push(['move', { id: free[int(0, free.length - 1)], x: int(-200, 200) / 2, y: int(-160, 160) / 2 }])
    else { const id = pick(), on = !pinned.has(id); out.push(['pin', { id, pinned: on }]); on ? pinned.add(id) : pinned.delete(id) }
  }
  return out
}
module.exports = { Paper, paper, scenario }
