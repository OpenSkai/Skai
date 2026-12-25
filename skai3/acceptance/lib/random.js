'use strict'
// Situations 18 and 27: three actors at random, against a second version of the rules that never sees the log, and a page that follows.
const { check, assert, stroke, nameOf, hash, stateHandle, places, short, record, shownBy, same } = require('./harness.js')
const rules = require('./rules.js')
const rng = seed => () => { seed |= 0; seed = seed + 0x6D2B79F5 | 0; let t = Math.imul(seed ^ seed >>> 15, 1 | seed); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296 }

async function run(w, seed, steps) {
  w.quiet = true; w.editors('human', 'ai') // The guest has no grant to edit.
  const rand = rng(seed), pick = l => l[Math.floor(rand() * l.length)], actors = ['human', 'ai', 'guest'], first = hash({ state: 'canvas' }), grants = new Set(['human', 'ai']), tally = {}
  const m = { now: first, places: new Map(), order: [], acts: new Map(), by: new Map(), seen: Object.fromEntries(actors.map(a => [a, []])) }; let step = 0, differed = 0, pages = 0
  // What two versions say. The first step where they differ ends the run: after it they are of different worlds.
  const agree = (what, input, theirs, ours) => { if (same(theirs ?? null, ours ?? null)) return; differed++; record(w, `${what}: the program`, { seed, step, input }, theirs); record(w, `${what}: our second version`, { seed, step, input }, ours); assert.deepEqual(theirs, ours, `seed ${seed}, step ${step}, ${what}: ${short(input)}`) }
  const view = () => m.order.map((p, i) => [p, m.places.get(p)[0], i]).filter(p => p[1] !== null), mine = by => [...m.acts].filter(([, a]) => a.by === by).map(([n]) => n)
  let s, page, held = false
  const look = async by => { const l = await s.look(by); agree('look', { by }, { state: l.state, places: l.places, mine: l.mine }, { state: m.now, places: view(), mine: mine(by) }); return l }
  const saw = (by, on) => m.seen[by].push({ on, scene: new Map(on.places.map(([p, h]) => [p, [h, 0]])) })
  // After each view, what the page has is what a full look at that state has.
  const checkPage = async () => { if (page.checked === page.last) return; page.checked = page.last; pages++; const l = await s.look('human', 'canvas', { state: page.page.state, session: page.session }); agree('the page', { view: page.last.view }, page.page.shown(), shownBy(l)); m.seen.human.push({ on: page.last, scene: new Map(page.page.shown().places.map(([p, h]) => [p, [h, 0]])) }) }
  // Our second version of what is told first: the answer, and then every view that has the act.
  const first_ = (input, r, told) => { const list = s.told.slice(told), at = list.findIndex(t => t.answer?.id === r.id), had = list.findIndex(t => t.view?.state === r.state); if (had < 0) return; tally.told = (tally.told || 0) + 1; agree('what is told first', input, had < at ? 'the view' : 'the answer', 'the answer') }
  // The look that was sent right behind an act has its state.
  const after = l => { if (l) agree('the look behind an act', {}, { state: l.state, places: l.places }, { state: m.now, places: view() }) }
  const catchUp = async () => { if (held) return; await page.upTo(m.now); await checkPage() }
  const hold = v => { held = v; page.report = !v; if (!v) s.installed(page.last) }
  const start = async () => { s = w.open(); held = false; page = await s.follow('human', 'canvas', { session: await s.open('human') }); await checkPage(); for (const a of actors) { const l = await look(a); saw(a, l) } }
  await start()
  for (step = 1; step <= steps; step++) {
    if (rand() < 0.12) hold(!held); await catchUp()
    const by = pick(actors); if (rand() < 0.35) saw(by, await look(by)); const from = rand() < 0.6 ? m.seen[by].at(-1) : pick(m.seen[by].slice(-6)), at = rand(), there = [...from.scene].filter(p => !p[0].startsWith('lost/')).map(p => [p[0], p[1][0]]).sort(() => rand() - 0.5), some = there.slice(0, 1 + Math.floor(rand() * 3)); let made
    if (at < 0.35 || (at < 0.7 && !some.length)) made = { value: stroke(Math.floor(rand() * 6)).value }
    else if (at < 0.52) made = { value: { erase: some.map(p => p[0]) }, parts: some.map(p => p[1]) }
    else if (at < 0.64) made = { value: { combine: some.map(p => p[0]), as: pick([null, 'x', { letter: 'h' }]) }, parts: some.map(p => p[1]) }
    else if (at < 0.93) { const l = mine(by), all = [...m.acts.keys()]; made = { value: { undo: rand() < 0.85 && l.length ? (rand() < 0.6 ? l.at(-1 - Math.floor(rand() * Math.min(3, l.length))) : pick(l)) : all.length ? pick(all) : 1 } } }
    // Something that is there now, and may not have been in the scene.
    else if (at < 0.97 && view().length) { const p = pick(view()); made = { value: { erase: [p[0]] }, parts: [p[1]] } } else made = pick([{ value: { erase: [] } }, { value: 3 }, { value: { undo: 'x' } }, { value: { erase: ['#1', '#1'] }, parts: [first, first] }, { value: { combine: ['lost/#1'], as: 1 }, parts: [first] }])
    made.parts ??= []; const h = nameOf(made), behind = rand() < 0.3, here = await s.session(by), told = s.told.length, asked = s.act(by, made, { on: from.on }), next_ = behind ? s.good({ op: 'look', session: here, core: 'canvas' }) : null, r = await asked, l_ = await next_, n = r.act, want = rules.canvas({ places: m.places, scene: from.scene, acts: m.acts, n, by, made, madeHandle: h })
    const asks = Object.entries(want.put ?? {}).filter(([p, [c, act]]) => { const now = m.places.get(p) ?? [null, 0]; return now[1] && m.by.get(now[1]) !== by && !(now[0] === c && now[1] === act) }), kind = asks.length && !grants.has(by) ? 'failed' : want.kind, input = { by, made, act: n }; m.by.set(n, by); tally[kind] = (tally[kind] || 0) + 1
    if (kind === 'failed') { agree('act', input, { failed: typeof r.failed }, { failed: 'string' }); after(l_); continue }
    if (!want.done(r.done)) agree('act', input, r, want.kind); if (!want.put) { agree('act', input, r.state, null); after(l_); continue }
    // Contents the core words freely (why it lost) are taken from a look by somebody who does not act.
    let l = null; const changes = {}
    for (const p of Object.keys(want.put).sort()) {
      let [c, act] = want.put[p]; if (c !== null && typeof c === 'object') { l ??= await s.look('watcher'); const got = places(l).get(p); if (!got || !c.test(l.handles[got])) agree('content', { ...input, p }, got && l.handles[got], c.says); c = got } changes[p] = [m.places.get(p) ?? [null, 0], [c, act]]
    }
    const next = stateHandle(m.now, n, by, changes); m.now = hash(next.value, next.parts); m.acts.set(n, { by, changes }); for (const p in changes) { m.places.set(p, changes[p][1]); if (changes[p][1][0] !== null && !m.order.includes(p)) m.order.push(p) } agree('state', input, r.state, m.now); after(l_); await catchUp(); first_(input, r, told)
    if (rand() < 0.03) { if (rand() < 0.5) await s.close(); else await s.kill(); await start() }
  }
  hold(false); await catchUp(); await s.close(); s = w.open(); for (const a of actors) await look(a); await s.close(); w.sound()
  record(w, 'three actors and a page, at random', { seed, steps }, { acts: tally, 'views compared': pages, 'steps that differed': differed })
  for (const k of ['landed', 'erased', 'combined', 'undone', 'lost', 'refused', 'failed']) assert.ok(tally[k] >= 2, `too few ${k}: ${short(tally)}`); assert.ok(tally.told > steps / 5, `only ${tally.told} views had an act of this connection`); assert.ok(pages > steps / 5, `only ${pages} views`); w.note(JSON.stringify({ ...tally, pages }))
}
const seeds = (process.env.SKAI3_SEEDS || '1,2,3,4').split(','), steps = Number(process.env.SKAI3_RANDOM || 250)
module.exports = k => seeds.forEach((seed, i) => { if (i % 2 === k) check('random-' + seed, `18, 27. State after random acts by three actors is the same after a restart, and the same as in a slow second version of these rules. The answer to an act is told before any view that has it. One page follows: after each view it has what a full look at that state has. Wrong if state after a restart differs from state before it, or if a page shows, for a state, something else than a full look at that state has (seed ${seed})`, w => run(w, +seed, steps), { ms: 55000 }) })
