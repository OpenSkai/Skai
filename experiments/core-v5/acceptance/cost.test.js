'use strict'
const { suite, check, finished, mark, refused, short, assert, fs, path, add, persist, create, call, sub, flush } = require('./lib/harness.js')
async function run(w, work, options = {}) {
  const x = w.child(), file = path.join(x.dir, 'stats.json'), s = x.open({ stats: file, ...options }); await work(s); await s.close(); const st = JSON.parse(fs.readFileSync(file, 'utf8'))
  for (const k of ['syncs', 'flushed_bytes', 'steps']) assert.ok(Number.isSafeInteger(st[k]) && st[k] >= 0, `-stats needs an integer ${k}, received ${short(st)}`); assert.ok(st.flushed_bytes <= x.size(), `flushed_bytes ${st.flushed_bytes} exceeds the journal size ${x.size()}`); return st
}
const good = r => assert.ok(!refused(r), short(r))
const cost = (name, each, want, before = async () => {}) => check(name, async w => {
  const work = n => async s => { await before(s); for (let i = 0; i < n; i++) good(await each(s, i)) }
  for (const [n, k] of [[1, 1], [2, 6]]) { const a = await run(w, work(n)), b = await run(w, work(n + k)); assert.equal(b.syncs - a.syncs, k * want, `${k} more requests: expected ${k * want} more syncs, received ${short(a)} then ${short(b)}`) }
})
const talk = async s => { await s.canvas(); good(await s.dispatch('canvas', 'open', { conversation: 'talk' })); good(await s.dispatch('canvas', 'note', { conversation: 'talk', id: 'a', text: '', width: 1, height: 1 })) }

suite('cost', () => {
  cost('a saved stroke needs one journal sync', (s, i) => s.dispatch('canvas', 'stroke', mark(i)), 1, s => s.canvas())
  cost('a strike, which changes two instances, needs one', (s, i) => s.dispatch('canvas', 'strike', { conversation: 'talk', id: 'a', mark: mark(i) }), 1, talk)
  cost('a saved request that creates a child and changes four instances needs one, however many cores ask for a flush', (s, i) => s.run('top', [persist(i), create(`k${i}`, 'tree'), sub(`k${i}`, [persist(i)], flush), call('tally', 'save'), call('tally', ...add(1)), sub('inner', [persist(i)], flush)], flush), 1, async s => { await s.mount('think'); await s.mount('w', 'wired', { brain: 'think' }); await s.mount('n', 'counter'); await s.mount('top', 'outer', { inner: 'w', tally: 'n' }) })
  cost('requests that ask for no flush need none', (s, i) => s.run('t', [persist(i), create(`k${i}`, 'counter'), call(`k${i}`, ...add(1))]), 0, s => s.mount('t', 'tree'))
  check('-stats steps matches -crash-at: the last step kills, one past it finishes normally', async w => {
    const work = async s => { if (await s.send('mount', { name: 'c', program: 'counter' })) for (const q of [add(1), ['save']]) if (!await s.trySend('c', ...q)) return }; const { steps } = await run(w, work), at = async n => { const s = w.child().open({ crashAt: n }); await work(s); return finished(s) }
    assert.equal(await at(1), false, 'step 1 must kill'); assert.equal(await at(steps), false, `step ${steps} of ${steps} must kill`); assert.equal(await at(steps + 1), true, `step ${steps + 1} is past the end`)
  })
})
