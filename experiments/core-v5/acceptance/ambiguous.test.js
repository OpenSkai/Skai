'use strict'
// SPEC.md allows more than one reading of these. Each accepts every reasonable
// reading and reports the one it saw as a diagnostic. See AMBIGUOUS.md.
const { suite, check, each, val, mark, refused, ok, is, same, until, uuid, sleep, short, assert, fs, add, persist, create, call, sub, start, flush, fail } = require('./lib/harness.js')
const wired = async (w, o) => { const s = w.open(o); await s.mount('think'); await s.mount('w', 'wired', { brain: 'think' }); return s }
const values = async (s, t = 'w') => ok(await s.dispatch(t, 'show')).values

suite('ambiguous', () => {
  check('ambiguous: the host asks Think directly, and is killed while it waits', async w => {
    let s = w.open(); await s.mount('think'); await s.mount('c', 'counter'); const r = await s.dispatch('think', 'ask', { text: 'direct' }, { view: ['c'] }); assert.ok(refused(r) || val(r).text?.includes('direct'), short(r)); w.note(`a direct ask gives ${val(r).status}`); await s.close(); if (refused(r)) return
    const id = uuid(); s = w.open({ delay: '30s' }); await s.mount('think'); const p = s.trySend('think', 'ask', { text: 'lost' }, { id, ms: 60000 }); await sleep(500); await s.kill(); await p
    s = w.open({ delay: '10ms' }); await s.mount('think'); const again = await s.dispatch('think', 'ask', { text: 'lost' }, { id }); assert.ok(['ok', 'interrupted', 'denied', 'failed'].includes(val(again).status), short(again)); w.note(`its retry after a kill gives ${val(again).status}`); await s.close()
  })
  check('ambiguous: a failed core had started work, and its caller carried on', async w => {
    const s = await wired(w); await s.mount('n', 'counter'); await s.mount('top', 'outer', { inner: 'w', tally: 'n' }); ok(await s.run('top', [sub('inner', [persist('x'), start('brain', 'ask', { text: 'orphan' })], fail), persist('t')])); await sleep(300); const v = await values(s); assert.ok(!v.includes('x'), short(v)); w.note(v.length ? 'the start still ran and was delivered' : 'the start was discarded with the changes'); await s.close()
  })
  check('ambiguous: an instance called twice, failing the second time: is the first call discarded?', async w => {
    const s = w.open(); await s.mount('t', 'tree'); ok(await s.run('t', [create('kid', 'tree'), sub('kid', [persist('first')]), sub('kid', [persist('second')], fail)])); const v = (await s.look('t/kid'))['t/kid'].values; assert.ok(!v.includes('second'), short(v)); assert.deepEqual(await values(s, 't/kid'), v, 'the core and the record agree'); w.note(v.length ? 'only the failing call is discarded' : 'everything it did in the tree is discarded'); await s.close()
  })
  check('ambiguous: two starts in one request cannot be told apart by `start`', async w => {
    const s = await wired(w); ok(await s.run('w', [start('brain', 'ask', { text: 'one' }), start('brain', 'ask', { text: 'two' })])); const v = await until(async () => { const v = await values(s); return v.length >= 2 && v }, 'two deliveries'); await sleep(150); assert.equal((await values(s)).length, 2); w.note(`start is ${v[0].got.start === v[1].got.start ? 'the same for both' : 'different for each'}; order: ${v.map(x => /one/.test(x.got.result.text) ? 'one' : 'two')}`); await s.close()
  })
  check('ambiguous: a start whose `then` is not an internal operation', async w => {
    const s = await wired(w); for (const then of ['show', 'nothing']) { const r = await s.run('w', [start('brain', 'ask', { text: 'x' }, undefined, then)]); assert.ok(val(r)?.status, short(r)); w.note(`then:${then} gives ${val(r).status}`) } await sleep(100); await s.close()
  })
  check('ambiguous: a start aimed at something that never leaves Skai', async w => {
    const s = await wired(w); await s.mount('n', 'counter'); await s.mount('top', 'outer', { inner: 'w', tally: 'n' }); const r = await s.run('top', [start('tally', ...add(1))]); await sleep(200); w.note(`starting a counter: ${val(r).status}, counter at ${(await s.revs('n'))[0]}, asker holds ${short(await values(s, 'top'), 120)}`); await s.close()
  })
  check('ambiguous: must a bound instance be mounted for calls and starts to reach it?', async w => {
    let s = await wired(w); await s.close(); s = w.open(); const m = await s.ask('mount', { name: 'w', program: 'wired' }); w.note(`mounting an owner while its binding is not mounted: ${val(m).status}`); if (!refused(m)) { const r = await s.run('w', [start('brain', 'ask', { text: 'x' })]); await sleep(300); w.note(`starting work there: ${val(r).status}, delivered ${(await values(s)).length}`) } await s.close()
  })
  check('ambiguous: is an answer delivered while the asker is unmounted?', async w => {
    let s = await wired(w, { delay: '200ms' }); ok(await s.run('w', [persist('q'), start('brain', 'ask', { text: 'x' })])); await s.ask('unmount', { name: 'w' }); s.changed.length = 0; await sleep(700); const told = s.changed.length; const m = await s.mount('w', 'wired'); assert.ok(m.revision <= 2); await until(async () => (await values(s)).length === 2, 'the delivery once mounted'); w.note(`revision on remounting ${m.revision}, ${told} changed message(s) while unmounted`); await s.close()
  })
  check('ambiguous: closing while Think is out', async w => {
    let s = await wired(w, { delay: '700ms' }); ok(await s.run('w', [persist('q'), start('brain', 'ask', { text: 'x' })])); await s.close(); s = await wired(w); await until(async () => (await values(s)).length === 2, 'the delivery'); const v = await values(s); w.note(`the answer is ${v[1].got.result.status}`); await s.close()
  })
  check('ambiguous: which handle does a change deep in a tree carry?', async w => {
    const s = w.open(); await s.mount('t', 'tree'); const v = ok(await s.run('t', [persist(1), persist(2), create('kid', 'tree'), sub('kid', [persist(3)])])); const x = await s.look('t', 't/kid'), h = x.t.changes.map(c => c.handle), k = x['t/kid'].changes[0].handle
    assert.ok(h.includes(v.handle), `a change should keep the handle of the request that caused it (${v.handle}), received ${short(h)}`); w.note(`two changes of one request ${h[0] === h[1] ? 'share a handle' : 'have different handles'}; the child's is ${k === v.handle ? "the root request's" : k === v.results[3].handle ? 'its own call' : 'another'}`); await s.close()
  })
  check('ambiguous: names in a core view, in changed and in think revisions', async w => {
    const s = await wired(w); const v = ok(await s.run('w', [create('kid', 'tree'), call('kid', 'see', {}, ['self', 'kid']), start('brain', 'ask', { text: 'x' }, ['self', 'kid'])])).results[1]; await until(async () => (await values(s)).length, 'the answer'); w.note(`view: ${short(v.view?.map(e => e.name) ?? v)}; think: ${short((await values(s))[0].got.result.revisions)}; changed: ${short(s.changed.at(-1).revisions)}`); await s.close()
  })
  check('ambiguous: creating a child twice, or with an awkward name', async w => {
    const s = w.open(); await s.mount('t', 'tree'); ok(await s.run('t', [create('kid', 'counter'), call('kid', ...add(1))])); for (const [n, p] of [['kid', 'counter'], ['kid', 'tree'], ['self', 'counter'], ['a/b', 'counter'], ['', 'counter'], ['..', 'counter']]) { const r = await s.run('t', [create(n, p)]); w.note(`create ${n || '(empty)'} as ${p}: ${val(r).results?.[0]?.status ?? val(r).status}`) }
    assert.deepEqual(await s.revs('t/kid'), [1], 'an existing child is undisturbed'); await s.close(); assert.deepEqual(fs.readdirSync(w.project).filter(f => !/^\w+\.skai\.json$/.test(f)), [])
  })
  check('ambiguous: the host naming a grandchild', async w => {
    const s = w.open(); await s.mount('t', 'tree'); ok(await s.run('t', [create('a', 'tree'), sub('a', [create('b', 'counter')])])); const r = await s.dispatch('t/a/b', ...add(1)); assert.ok(refused(r) || val(r).total === 1, short(r)); w.note(`t/a/b: ${val(r).status}`); await s.close()
  })
  check('ambiguous: adding a note id that exists, and moving a pinned note', async w => {
    const s = w.open(); await s.mount('n', 'notes'); const a = { id: 'a', text: '', width: 10, height: 10 }; ok(await s.dispatch('n', 'add', a)); const r = await s.dispatch('n', 'add', { ...a, x: 50 }); ok(await s.dispatch('n', 'pin', { id: 'a', pinned: true })); const m = await s.dispatch('n', 'move', { id: 'a', x: 90, y: 0 }); w.note(`adding it again: ${val(r).status}; moving it pinned: ${short(val(m), 120)}`); await s.close()
  })
  check('ambiguous: what pencils shows when an answer was interrupted', async w => {
    let s = w.open({ delay: '30s' }); await s.canvas(); await s.dispatch('canvas', 'open', { conversation: 'talk' }); is(await s.dispatch('canvas', 'ask', { conversation: 'talk', id: 'q', text: 'x', width: 10, height: 10 }), { status: 'asked' }, 'ask'); await sleep(400); await s.kill(); s = w.open(); await s.canvas(); await sleep(400); const v = (await s.look('canvas/talk'))['canvas/talk'].values; w.note(`the conversation holds ${short(v, 300)}`); ok(await s.dispatch('canvas', 'note', { conversation: 'talk', id: 'b', text: '', width: 10, height: 10 })); await s.close()
  })
  check('ambiguous: which revision does a pencils stroke report?', async w => {
    const s = w.open(); await s.canvas(); await s.dispatch('canvas', 'open', { conversation: 'talk' }); const r = []; for (let i = 0; i < 2; i++) r.push(val(await s.dispatch('canvas', 'stroke', mark(i))).revision); w.note(`two strokes report ${r}; canvas is at ${(await s.revs('canvas'))[0]}, strokes at ${(await s.revs('canvas/strokes'))[0]}`); await s.close()
  })
  check('ambiguous: a retry before its instance is mounted again', async w => {
    let s = w.open(); await s.mount('c', 'counter'); const id = uuid(), a = await s.dispatch('c', ...add(1), { id }); await s.close(); s = w.open(); const early = await s.dispatch('c', ...add(1), { id }); if (val(early).status !== 'denied') same(early, a, 'early retry'); await s.mount('c', 'counter'); same(await s.dispatch('c', ...add(1), { id }), a, 'once mounted'); w.note(`before mounting: ${val(early).status}`); await s.close()
  })
  check('ambiguous: is content with reordered keys the same content?', async w => {
    const s = w.open(); await s.mount('t', 'strokes'); const id = uuid(), m = mark(), a = await s.dispatch('t', 'add', m, { id }), r = await s.dispatch('t', 'add', { points: m.points, size: m.size, color: m.color }, { id }); if (val(r).status !== 'denied') same(r, a, 'reordered'); assert.deepEqual(await s.revs('t'), [1]); w.note(`reordered keys: ${val(r).status}`); await s.close()
  })
  check('ambiguous: two supervisors on one journal', async w => {
    const a = w.open(); await a.mount('c', 'counter'); const b = w.open(); const r = await b.send('mount', { name: 'c', program: 'counter' }, uuid(), 3000).catch(() => 'waiting'); w.note(`the second ${r === 'waiting' ? 'waits' : r ? 'opens too' : 'refuses to open'}`); if (!r) { is(await a.dispatch('c', ...add(1)), { status: 'accepted', revision: 1, total: 1 }, 'the first is undisturbed'); await a.close() }
  })
  check('ambiguous: damage to, or loss of, the very last flushed records', async w => {
    for (let i = 0; i < 2; i++) { const s = w.open(); await s.mount('t', 'tree'); await s.run('t', [persist(i)], flush); await s.close() } const good = fs.readFileSync(w.journal), seen = {}
    await each([1, 20, 60].flatMap(back => ['flip', 'cut'].map(how => [how, back])), async ([how, back]) => { const x = w.fork(), b = Buffer.from(good); b[b.length - back] ^= 1; fs.writeFileSync(x.journal, how === 'flip' ? b : good.subarray(0, good.length - back)); const s = x.open(), r = await s.send('mount', { name: 't', program: 'tree' }); if (!r) { assert.ok((await s.end()).code); seen[`${how} ${back}`] = 'refused' } else { seen[`${how} ${back}`] = `revision ${val(r).revision}, copy ${val(r).copy}`; assert.ok(val(r).revision <= 2); await s.close() } })
    w.note(`bytes from the end: ${JSON.stringify(seen)}`)
  })
  check('ambiguous: does a view include a request sent just before it that has not finished?', async w => {
    const s = w.open(); await s.mount('t', 'tree'); await s.mount('eye', 'tree'); s.eye = true; const a = s.run('t', [persist(1)]), seen = await s.look('t'); ok(await a); assert.ok(seen.t.revision <= 1); w.note(seen.t.revision ? 'included: requests wait for earlier ones' : 'not included'); await s.close()
  })
})
