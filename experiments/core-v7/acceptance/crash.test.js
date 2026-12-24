'use strict'
const { suite, check, everyStep, finished, heavy, refused, same, assert, short } = require('./lib/harness.js')
const { stem, arch, dot, at } = require('./lib/paper.js')

// Handles are hashes, so the same requests with the same ids give the same handles in
// every journal. One undisturbed run therefore says exactly what every other must be.
const idOf = (kind, i) => `00000000-0000-4000-8000-${kind}${String(i).padStart(11, '0')}`
const place = (core, args, p, items) => ['dispatch', { target: 'c', op: 'place', args: { core, args, ...(p && { place: p }), ...(items && { items }) } }]
const h = (replies, i) => replies[i].value.handle
// Each request may use the replies before it. Every kind the spec lists, and one refusal.
const paper = [
  () => place('mark', { path: stem }, at(5, 5)),
  r => place('mark', { path: arch }, at(0, 8, 2, h(r, 0))),
  () => place('word', { text: 'hi' }, at(50, 5)),
  r => place('char', { letter: 'n' }, null, [h(r, 0), h(r, 1)]),
  r => ['dispatch', { target: 'c', op: 'move', args: { item: h(r, 3), place: at(9, 9, 1, h(r, 2)) } }, 'ai'],
  () => place('word', { text: 'hi日' }, at()),
  r => ['dispatch', { target: 'c', op: 'remove', args: { item: h(r, 2) } }],
  () => ['undo', { target: 'c' }, 'ai'],
  () => ['undo', { target: 'c' }],
  r => ['hold', { target: 'c', handles: [h(r, 0), h(r, 1)] }, 'ai'],
  () => place('mark', { path: dot }, at(1, 1), undefined)
]
const run = (args, by) => ['dispatch', { target: 'c', op: 'run', args }, by], node = (args, parts = []) => ({ core: 'node', args, parts })
const scripted = [
  () => run({ do: [node({ value: { n: 1 } }), node({ value: { n: 2 }, do: [node({ value: { n: 1 } })], parts: [0] })], parts: [0, 1], value: { a: 1 } }),
  () => run({ do: [node({ value: { n: 3 } }), { throw: 'halfway' }], value: { never: 1 } }),
  () => run({ value: { a: 2 } }),
  () => ['undo', { target: 'c' }],
  () => run({ value: { a: 2 } }), // comes out as the very same handle as before the undo
  r => ['hold', { target: 'c', handles: [h(r, 0)] }]
]
const send = (s, kind, list, i, replies) => { const [op, args, by] = list[i](replies); return s.send(op, args, { id: idOf(kind, i), by }) }
// What each observer sees is part of it. Masses are rounded, as nothing says in which order they are added up.
const sees = async (s, by) => { const v = await s.view({ by }); return [v.from, v.seen.map(e => [e.handle, e.time, e.mass.toFixed(9)]).sort()] }
const look = async s => JSON.stringify([await s.state(), await s.observer(), await s.observer('ai'), await sees(s, 'human'), await sees(s, 'ai')])
const agree = (r, want, why) => { if (refused(want)) assert.ok(refused(r), `${why}: expected a refusal, received ${short(r)}`); else same(r, want, why) }
// The reference: every reply, and the state after each one.
async function reference(w, app, kind, list) {
  const x = w.child(), s = x.open(), replies = [], states = []; await s.mount('c', app); states.push(await look(s))
  for (let i = 0; i < list.length; i++) { replies.push(await send(s, kind, list, i, replies)); states.push(await look(s)) }
  const bad = replies.map((r, i) => refused(r) ? i : -1).filter(i => i >= 0); assert.equal(bad.length, 1, `only the deliberate refusal should be refused, received ${short(bad.map(i => replies[i]))}`)
  await s.close(); await x.destroy(); return { replies, states }
}
const mounted = async (s, app) => { const r = await s.send('mount', { name: 'c', app }); if (r) assert.equal(r.value.status, 'mounted', short(r)); return !!r }
const { CANVAS } = require('./lib/harness.js')
const works = [['drawing, typing, combining, moving, removing, undoing and holding', CANVAS, '1', paper], ['an application of our own', 'lab', '2', scripted]]

for (const lose of [false, true]) suite(`kill at every step${lose ? ' with -lose-unflushed' : ''}`, () => {
  for (const [name, app, kind, list] of works) check(`${name}: each request happened entirely or not at all, and its retry is exact`, { ms: 120000 }, async w => {
    const ref = await reference(w, app, kind, list), reached = new Set()
    const last = await everyStep(async n => {
      const x = w.child(); let s = x.open({ crashAt: n, lose }), got = 0, saved = 0
      if (await mounted(s, app)) for (; got < list.length; got++) { const r = await send(s, kind, list, got, ref.replies); if (!r) break; agree(r, ref.replies[got], `request ${got + 1}`); if (r.saved && !refused(r)) saved = got + 1 }
      const end = await finished(s); s.sound(); if (end) assert.equal(got, list.length)
      s = x.open(); assert.ok(await mounted(s, app)); const now = await look(s), floor = saved, may = ref.states.slice(floor, got + 2)
      assert.ok(may.includes(now), `${got} replies arrived, the last saved one was ${saved}: expected the state after ${floor} to ${got + 1} requests, received ${ref.states.includes(now) ? `the one after ${ref.states.indexOf(now)}` : short(now, 900)}`); reached.add(ref.states.indexOf(now))
      for (let round = 0; round < 2; round++) for (let i = 0; i < list.length; i++) agree(await send(s, kind, list, i, ref.replies), ref.replies[i], `retry ${round + 1} of request ${i + 1}`)
      assert.equal(await look(s), ref.states.at(-1), 'after the retries'); await s.close()
      s = x.open(); assert.ok(await mounted(s, app)); assert.equal(await look(s), ref.states.at(-1), 'after another restart'); for (let i = 0; i < list.length; i++) agree(await send(s, kind, list, i, ref.replies), ref.replies[i], `retry of request ${i + 1} after another restart`); assert.equal(await look(s), ref.states.at(-1))
      const st = await s.state(); await s.crawl([st.handle, (await s.observer()).handle, (await s.observer('ai')).handle]); await s.close(); await x.destroy(); return end
    }); assert.ok(last > list.length * 4, `expected at least four step points a request, the run finished with -crash-at ${last}`); assert.ok(reached.size > 3, 'expected kills to leave several different states')
  })
})

suite('kill over and over', () => {
  // The same journal is killed at step 1, then 2, then 3…, so recovery is killed too.
  check('one journal killed at every step in turn converges to each request exactly once', { ms: 120000 }, async w => {
    const ref = await reference(w, CANVAS, '1', paper); let saved = 0, end = false
    for (let n = 1; !end; n++) {
      assert.ok(n < 1500, 'expected -crash-at N to pass the end of the run'); const s = w.open({ crashAt: n, lose: n % 2 === 0 })
      try { end = await heavy(async () => {
        if (await mounted(s, CANVAS)) for (let i = 0; i < paper.length; i++) { const r = await send(s, '1', paper, i, ref.replies); if (!r) break; agree(r, ref.replies[i], `request ${i + 1}${i < saved ? ', saved before' : ''}`); if (r.saved && !refused(r)) saved = Math.max(saved, i + 1) }
        return finished(s)
      }); s.sound(); w.runs.pop() } catch (e) { e.message = `with -crash-at ${n}: ${e.message}`; e.run = s; throw e }
    }
    const s = w.open(); await s.mount(); assert.equal(await look(s), ref.states.at(-1)); await s.close()
  })
})
