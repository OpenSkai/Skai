'use strict'
const { suite, check, everyStep, finished, heavy, refused, same, assert, short, CANVAS } = require('./lib/harness.js')
const { draw, word, copy, combine, move, remove, undo, stem, arch, dot } = require('./lib/paper.js')

// Nothing random is in any handle, so the same acts give the same handles in every
// journal. One undisturbed run therefore says exactly what every other must be.
const idOf = (kind, i) => `00000000-0000-4000-8000-${kind}${String(i).padStart(11, '0')}`
// by, what is sent given the versions so far, and which earlier act's frame is used (a new one if left out)
const paper = [
  ['human', () => draw(stem, 5, 5)],
  ['ai', () => word('hi', 50, 5)],
  ['human', r => move(r[0], 9, 9)],
  ['ai', r => move(r[0], 1, 1), 1],              // lost: from the frame it already used
  ['human', r => draw(arch, 0, 8, r[0])],
  ['human', r => combine('char', { letter: 'n' }, [r[2], r[4]])],
  ['ai', () => word('hi日')],                    // lost: no such letter
  ['ai', () => ({ value: 1, parts: ['h/' + '0'.repeat(64)] })],  // refused
  ['human', r => undo(r[5])],
  ['ai', r => remove(r[1])],
  ['human', r => copy(r[2], 7, 7)],              // named by the `last` the undo gave back
  ['human', r => undo(r[8])]
]
const node = (value, parts = []) => ({ core: 'node', value, parts }), run = value => ({ value, parts: [] })
const scripted = [
  ['human', () => run({ do: [node({ value: { n: 1 } }), node({ value: { n: 2 }, do: [node({ value: { n: 1 } })], parts: [0] })], parts: [0, 1], value: { a: 1 } })],
  ['ai', () => run({ do: [node({ value: { n: 3 } }), { refuse: 'halfway', now: ['before'] }] })],
  ['ai', () => run({ value: { a: 2 } }), 1]
]
// The two frames say everything: the root's current handle and each actor's whole work.
const look = async s => JSON.stringify([await s.state(), await s.frame(), await s.frame({ by: 'ai' })])
const send = (s, kind, list, i, ref) => s.send('act', { target: 'c', frame: ref.frames[i], output: list[i][1](ref.handles) }, { id: idOf(kind, i), by: list[i][0] })
const agree = (r, want, why) => { if (refused(want)) assert.ok(refused(r), `${why}: expected a refusal, received ${short(r)}`); else same(r, want, why) }
async function reference(w, app, kind, list) {
  const x = w.child(), s = x.open(), ref = { frames: [], handles: [], replies: [], states: [] }; await s.mount('c', app); ref.states.push(await look(s))
  for (let i = 0; i < list.length; i++) { const [by, , from] = list[i]; ref.frames.push(from === undefined ? await s.frame({ by }) : ref.frames[from]); const r = await send(s, kind, list, i, ref); ref.replies.push(r); ref.handles.push(r.value.handle); ref.states.push(await look(s)) }
  await s.close(); await x.destroy(); return ref
}
const mounted = async (s, app) => { s.meet('c', app); const r = await s.send('mount', { name: 'c', app }); if (r) assert.equal(r.value.status, 'mounted', short(r)); return !!r }
// Frames are not flushed by themselves, so one may be gone. Asking again must give the same one.
const again = async (s, list, i, ref) => { const r = await s.send('frame', { target: 'c' }, { by: list[i][0] }); if (r) assert.equal(r.value.handle, ref.frames[i], `the frame of act ${i + 1}, asked for again`); return r }
async function retry(s, kind, list, i, ref) { let r = await send(s, kind, list, i, ref); if (r && refused(r) && !refused(ref.replies[i]) && list[i][2] === undefined && await again(s, list, i, ref)) r = await send(s, kind, list, i, ref); return r }
const status = ref => ref.replies.map(r => r.value.status).join()

const works = [['drawing, typing, moving, losing, combining, being refused, undoing, removing and copying', CANVAS, '1', paper, 'landed,landed,landed,lost,landed,landed,lost,failed,landed,landed,landed,landed'], ['an application of our own', 'lab', '2', scripted, 'landed,lost,landed']]
for (const lose of [false, true]) suite(`kill at every step${lose ? ' with -lose-unflushed' : ''}`, () => {
  for (const [name, app, kind, list, want] of works) check(`${name}: each act happened entirely or not at all, and its retry is exact`, { ms: 120000 }, async w => {
    const ref = await reference(w, app, kind, list), reached = new Set(); assert.equal(status(ref), want)
    const last = await everyStep(async n => {
      const x = w.child(); let s = x.open({ crashAt: n, lose }), got = 0, saved = 0
      if (await mounted(s, app)) for (; got < list.length; got++) { if (list[got][2] === undefined && !await again(s, list, got, ref)) break; const r = await send(s, kind, list, got, ref); if (!r) break; agree(r, ref.replies[got], `act ${got + 1}`); if (r.saved && !refused(r)) saved = got + 1 }
      const end = await finished(s); s.sound(); if (end) assert.equal(got, list.length)
      s = x.open(); assert.ok(await mounted(s, app)); const now = await look(s), may = ref.states.slice(saved, got + 2)
      assert.ok(may.includes(now), `${got} replies arrived, the last saved one was ${saved}: expected the state after ${saved} to ${got + 1} acts, received ${ref.states.includes(now) ? `the one after ${ref.states.indexOf(now)}` : short(now, 900)}`); reached.add(ref.states.indexOf(now))
      for (let round = 0; round < 2; round++) { for (let i = 0; i < list.length; i++) agree(await retry(s, kind, list, i, ref), ref.replies[i], `retry ${round + 1} of act ${i + 1}`); assert.equal(await look(s), ref.states.at(-1), 'after the retries') }
      await s.crawl([await s.frame(), await s.frame({ by: 'ai' })]); await s.close(); s = x.open(); assert.ok(await mounted(s, app)); assert.equal(await look(s), ref.states.at(-1), 'after another restart'); agree(await send(s, kind, list, 0, ref), ref.replies[0], 'a retry after another restart'); await s.close(); await x.destroy(); return end
    }); assert.ok(last > list.length * 4, `expected at least four step points an act, the run finished with -crash-at ${last}`); assert.ok(reached.size > Math.min(3, list.length - 1), 'expected kills to leave several different states')
  })
})

suite('kill over and over', () => {
  // The same journal is killed at step 1, then 2, then 3…, so recovery is killed too.
  check('one journal killed at every step in turn converges to each act exactly once', { ms: 120000 }, async w => {
    const ref = await reference(w, CANVAS, '1', paper); let saved = 0, end = false
    for (let n = 1; !end; n++) {
      assert.ok(n < 1500, 'expected -crash-at N to pass the end of the run'); const s = w.open({ crashAt: n, lose: n % 2 === 0 })
      try { end = await heavy(async () => {
        if (await mounted(s, CANVAS)) for (let i = 0; i < paper.length; i++) { const r = await retry(s, '1', paper, i, ref); if (!r || refused(r) && !refused(ref.replies[i]) && s.exit) break; agree(r, ref.replies[i], `act ${i + 1}${i < saved ? ', saved before' : ''}`); if (r.saved && !refused(r)) saved = Math.max(saved, i + 1) }
        return finished(s)
      }); s.sound(); w.runs.pop() } catch (e) { e.message = `with -crash-at ${n}: ${e.message}`; e.run = s; throw e }
    }
    const s = w.open(); await s.mount(); assert.equal(await look(s), ref.states.at(-1)); await s.close()
  })
})
