'use strict'
const { suite, check, finished, mark, is, short, assert, fs, path } = require('./lib/harness.js')
async function run(w, work, options = {}) {
  const x = w.child(); x.programs = w.programs; const file = path.join(x.dir, 'stats.json'); const s = x.open({ stats: file, ...options })
  await work(s); await s.close(); const st = JSON.parse(fs.readFileSync(file, 'utf8'))
  for (const k of ['syncs', 'flushed_bytes', 'steps']) assert.ok(Number.isSafeInteger(st[k]) && st[k] >= 0, `-stats needs an integer ${k}, received ${short(st)}`)
  assert.ok(st.flushed_bytes <= x.size(), `flushed_bytes ${st.flushed_bytes} exceeds the journal size ${x.size()}`)
  return st
}
const strokes = (n, program = 'pencils') => async s => { await s.mount('p', program); for (let i = 0; i < n; i++) is(await s.dispatch('p', 'stroke/create', mark(i)), { status: 'committed', revision: i + 1 }, 'stroke') }
const extra = async (w, work, n, k) => { const a = await run(w, work(n)), b = await run(w, work(n + k)); return [b.syncs - a.syncs, a, b] }

suite('cost', () => {
  check('a saved stroke needs exactly one journal sync', async w => {
    for (const [n, k] of [[1, 1], [2, 5], [3, 20]]) { const [d, a, b] = await extra(w, strokes, n, k); assert.equal(d, k, `${k} more strokes than ${n}: expected ${k} more syncs, received ${short(a)} then ${short(b)}`) }
  })
  check('counter adds cost no syncs, and one save covers them', async w => {
    const adds = n => async s => { await s.mount('c', 'counter'); for (let i = 0; i < n; i++) await s.dispatch('c', 'add', { by: 1 }); await s.dispatch('c', 'save', {}) }
    const [d, a, b] = await extra(w, adds, 2, 10); assert.equal(d, 0, `expected no more syncs, received ${short(a)} then ${short(b)}`)
  })
  check('a program from a new directory that persists and flushes costs one sync per request', { programs: ['ledger'] }, async w => {
    const keeps = n => async s => { await s.mount('l', 'ledger'); for (let i = 0; i < n; i++) await s.dispatch('l', 'keep', { key: `${i}`, to: i }) }
    const [d, a, b] = await extra(w, keeps, 2, 6); assert.equal(d, 6, `received ${short(a)} then ${short(b)}`)
  })
  check('-stats steps matches -crash-at: the last step kills, one past it finishes normally', async w => {
    const { steps } = await run(w, strokes(2)); assert.ok(steps > 0)
    const at = async n => { const s = w.child().open({ crashAt: n }); if (await s.send('mount', { name: 'p', program: 'pencils' })) for (let i = 0; i < 2; i++) if (!await s.trySend('p', 'stroke/create', mark(i))) break; return finished(s) }
    assert.equal(await at(1), false, 'step 1 must kill'); assert.equal(await at(steps), false, `step ${steps} of ${steps} must kill`); assert.equal(await at(steps + 1), true, `step ${steps + 1} is past the end`)
  })
})
