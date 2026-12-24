'use strict'
// Situation 18: three actors at random, against a second version of the rules that never sees the log.
const { check, assert, stroke, nameOf, hash, stateHandle, places, short } = require('./lib/harness.js')
const rules = require('./lib/rules.js')
const rng = seed => () => { seed |= 0; seed = seed + 0x6D2B79F5 | 0; let t = Math.imul(seed ^ seed >>> 15, 1 | seed); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296 }

async function run(w, seed, steps) {
  const rand = rng(seed), pick = l => l[Math.floor(rand() * l.length)], actors = ['human', 'ai', 'guest'], first = hash({ state: 'canvas' })
  const m = { now: first, places: new Map(), order: [], acts: new Map(), shown: Object.fromEntries(actors.map(a => [a, []])), H: new Map() }, tally = {}
  const saw = (by, state, view) => { if (!m.shown[by].some(f => f.state === state)) m.shown[by].push({ state, view }) }
  const view = () => m.order.filter(p => m.places.get(p)[0] !== null).map(p => [p, m.places.get(p)[0]])
  let s = w.open()
  const look = async by => { const l = await s.look(by); assert.equal(l.state, m.now); assert.deepEqual(l.places, view()); assert.deepEqual(l.mine, [...m.acts].filter(([, a]) => a.by === by).map(([n]) => n)); return l }
  for (let i = 0; i < steps; i++) {
    const by = pick(actors); if (!m.shown[by].length || rand() < 0.35) { await look(by); saw(by, m.now, view()) }
    const frame = rand() < 0.6 ? m.shown[by].at(-1) : pick(m.shown[by].slice(-6)), at = rand(), there = [...frame.view].filter(p => !p[0].startsWith('lost/')).sort(() => rand() - 0.5), some = there.slice(0, 1 + Math.floor(rand() * 3))
    let made
    if (at < 0.35 || (at < 0.7 && !some.length)) made = { value: stroke(Math.floor(rand() * 6)).value }
    else if (at < 0.52) made = { value: { erase: some.map(p => p[0]) }, parts: some.map(p => p[1]) }
    else if (at < 0.64) made = { value: { combine: some.map(p => p[0]), as: pick([null, 'x', { letter: 'h' }]) }, parts: some.map(p => p[1]) }
    else if (at < 0.95) { const mine = [...m.acts].filter(([, a]) => a.by === by).map(([n]) => n), all = [...m.acts.keys()]; made = { value: { undo: rand() < 0.85 && mine.length ? (rand() < 0.6 ? mine.at(-1 - Math.floor(rand() * Math.min(3, mine.length))) : pick(mine)) : all.length ? pick(all) : 1 } } }
    else made = pick([{ value: { erase: [] } }, { value: 3 }, { value: { undo: 'x' } }, { value: { erase: ['#1', '#1'] }, parts: [first, first] }, { value: { combine: ['lost/#1'], as: 1 }, parts: [first] }])
    made.parts ??= []; const h = nameOf(made); m.H.set(h, made)
    const r = await s.act(by, made, { frame: frame.state }), n = r.act, want = rules.canvas({ places: m.places, acts: m.acts, n, by, made, madeHandle: h }), say = `seed ${seed}, act ${i} (n ${n}) by ${by}: ${short(made)}`
    tally[want.kind] = (tally[want.kind] || 0) + 1; assert.ok(want.done(r.done), `${say}: should be ${want.kind}, received ${short(r)}`)
    if (!want.put) { assert.deepEqual([r.state, r.frame], [null, frame.state], say); continue }
    // Contents the core words freely (why it lost) are taken from a look by somebody who does not act.
    let l = null; const changes = {}
    for (const p of Object.keys(want.put).sort()) {
      let [c, act] = want.put[p]; if (c !== null && typeof c === 'object') { l ??= await s.look('watcher'); const got = places(l).get(p); assert.ok(got && c.test(l.handles[got]), `${say}: ${p} should hold ${c.says}, received ${short(l.handles[got])}`); m.H.set(got, l.handles[got]); c = got }
      changes[p] = [(m.places.get(p) ?? [null, 0]), [c, act]]
    }
    const knew = m.shown[by].some(f => f.state === m.now), next = stateHandle(m.now, n, by, changes); m.now = hash(next.value, next.parts); m.acts.set(n, { by, changes })
    for (const p in changes) { m.places.set(p, changes[p][1]); if (changes[p][1][0] !== null && !m.order.includes(p)) m.order.push(p) }
    assert.equal(r.state, m.now, `${say}: the state`); assert.equal(r.frame, knew ? m.now : frame.state, `${say}: the frame`); if (knew) saw(by, m.now, view())
    if (rand() < 0.04) { if (rand() < 0.5) await s.close(); else await s.kill(); s = w.open(); for (const a of actors) { await look(a); saw(a, m.now, view()) } }
  }
  await s.close(); s = w.open(); for (const a of actors) await look(a); await s.close()
  for (const k of ['landed', 'erased', 'combined', 'undone', 'lost', 'refused']) assert.ok(tally[k] >= 3, `too few ${k}: ${short(tally)}`); w.note(JSON.stringify(tally))
}
for (const seed of (process.env.SKAI3_SEEDS || '1,2,3').split(',')) check('random-' + seed, `18. State after random acts by three actors is the same after restarts, and as in a second version of the rules (seed ${seed})`, w => run(w, +seed, Number(process.env.SKAI3_RANDOM || 250)))
