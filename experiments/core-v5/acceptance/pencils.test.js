'use strict'
const { suite, check, val, ok, is, refused, until, uuid, sleep, short, assert, mark } = require('./lib/harness.js')
const { paper } = require('./lib/paper.js')
const box = (id, more) => ({ id, text: id, width: 100, height: 40, ...more })
const committed = (r, why = 'stroke') => { assert.equal(val(r)?.status, 'committed', `${why}: received ${short(r)}`); assert.ok(Number.isInteger(val(r).revision)); assert.equal(r.saved, true, `${why} is saved, received ${short(r)}`) }
const opened = async (s, c = 'talk') => { const r = await s.dispatch('canvas', 'open', { conversation: c }); assert.ok(!refused(r), short(r)); return r }
const has = async (s, id, c = 'talk') => JSON.stringify((await s.look(`canvas/${c}`))[`canvas/${c}`].values).includes(JSON.stringify(id))

suite('pencils, strokes and counter', () => {
  check('stroke validates as V4 did, saves the mark in the strokes child and replies committed', async w => {
    let s = w.open(); await s.canvas(); for (let i = 0; i < 3; i++) committed(await s.dispatch('canvas', 'stroke', mark(i)))
    for (const v of [{ ...mark(), color: 'red' }, { ...mark(), size: 0 }, { ...mark(), size: '4' }, { ...mark(), points: [[1, 2]] }, { ...mark(), points: [[1, 2], [3]] }, { ...mark(), points: [[1, 2], [3, null]] }, {}]) { const r = await s.dispatch('canvas', 'stroke', v); assert.ok(refused(r), `expected ${short(v)} to be refused, received ${short(r)}`) }
    assert.deepEqual(await s.revs('canvas/strokes'), [3]); await s.close(); s = w.open(); await s.canvas(); committed(await s.dispatch('canvas', 'stroke', mark(3))); assert.deepEqual(await s.revs('canvas/strokes'), [4]); await s.close()
  })
  check('strokes add gives ok and its revision', async w => {
    const s = w.open(); await s.mount('p', 'strokes'); for (let i = 1; i < 3; i++) is(await s.dispatch('p', 'add', mark(i)), { status: 'ok', revision: i }, 'add'); assert.ok(refused(await s.dispatch('p', 'add', { ...mark(), size: -1 }))); assert.deepEqual(await s.revs('p'), [2]); await s.close()
  })
  check('counter adds without a flush and saves with one', async w => {
    const s = w.open(); await s.mount('c', 'counter'); let r = await s.dispatch('c', 'add', { by: 5 }); is(r, { status: 'accepted', revision: 1, total: 5 }, 'add'); assert.equal(r.saved, false)
    r = await s.dispatch('c', 'save'); is(r, { status: 'flushed', total: 5 }, 'save'); assert.equal(r.saved, true); for (const by of [1.5, '1', null]) assert.ok(refused(await s.dispatch('c', 'add', { by }))); assert.equal((await s.revs('c'))[0], 1); await s.close()
  })
  check('open creates a conversation, twice changes nothing, and conversations are independent', async w => {
    let s = w.open(); await s.canvas(); await opened(s); await opened(s, 'other'); const a = paper(s, 'canvas', 'talk'), b = paper(s, 'canvas', 'other'); await a.do('add', box('q')); await b.do('add', box('q', { x: 3 }))
    const names = ['canvas', 'canvas/talk', 'canvas/other']; const before = await s.revs(...names); await sleep(50); s.changed.length = 0; await opened(s); await sleep(100); assert.deepEqual(await s.revs(...names), before); assert.deepEqual(s.changed, [], 'opening twice changes nothing'); await s.close()
    s = w.open(); await s.canvas(); await opened(s); assert.deepEqual(await s.revs(...names), before); await s.close()
  })
  check('note, move and pin pass through to the conversation with its physics, and are saved', async w => {
    let s = w.open(); await s.canvas(); await opened(s); let p = paper(s, 'canvas', 'talk'); const go = async (op, v) => { const r = await p.send(op, v); p.apply(op, v, r); assert.equal(r.saved, true, `${op} is saved, received ${short(r)}`) }
    await go('add', box('a')); await go('add', box('b', { near: 'a', x: 5, y: 5 })); await go('pin', { id: 'b', pinned: true }); await go('move', { id: 'a', x: 5, y: 5 }); await go('add', box('c', { x: 5, y: 5 })); const notes = p.notes; await s.close()
    s = w.open(); await s.canvas(); p = paper(s, 'canvas', 'talk'); p.notes = notes; await go('add', box('d', { x: 0, y: 0 })); await p.verify('after a restart'); await s.close()
  })
  check('requests about a conversation that was never opened are refused and change nothing', async w => {
    const s = w.open(); await s.canvas()
    for (const [op, v] of [['note', box('a')], ['move', { id: 'a', x: 1, y: 1 }], ['pin', { id: 'a', pinned: true }], ['strike', { id: 'a', mark: mark() }], ['ask', box('a')]]) { const r = await s.dispatch('canvas', op, { conversation: 'none', ...v }); assert.ok(refused(r), `${op}: received ${short(r)}`) }
    assert.ok((await s.revs('canvas/strokes'))[0] in { null: 1, 0: 1 }); assert.deepEqual(await s.revs('canvas/none'), [null]); await s.close()
  })
  check('strike draws and pins together, or does neither', async w => {
    let s = w.open(); await s.canvas(); await opened(s); let p = paper(s, 'canvas', 'talk'); await p.do('add', box('a')); const n = ['canvas/strokes', 'canvas/talk']; const zero = await s.revs(...n)
    for (const [why, v] of [['an unknown note', { id: 'x', mark: mark() }], ['a bad mark', { id: 'a', mark: { ...mark(), size: 0 } }]]) { const r = await s.dispatch('canvas', 'strike', { conversation: 'talk', ...v }); assert.ok(refused(r), `${why}: received ${short(r)}`); assert.deepEqual((await s.revs(...n)).map(x => x || 0), zero.map(x => x || 0), `${why}: neither may happen`) }
    let m = await p.do('add', box('b', { x: 2, y: 2 })); assert.ok('a' in m, 'a is not pinned, so it gives way')
    const r = await s.dispatch('canvas', 'strike', { conversation: 'talk', id: 'a', mark: mark() }); assert.ok(!refused(r), short(r)); p.notes.get('a').pinned = true; const at = p.notes.get('a'); assert.deepEqual((await s.revs('canvas/strokes')), [1])
    m = await p.do('add', box('c', { x: at.x + 1, y: at.y + 1 })); assert.ok(!('a' in m), `a is pinned now, received ${short(m)}`); await s.close(); s = w.open(); await s.canvas(); assert.deepEqual(await s.revs('canvas/strokes'), [1]); await s.close()
  })
})

suite('asking on the canvas', () => {
  check('ask replies asked at once; the answer arrives near the question with its size; drawing continues meanwhile', async w => {
    let s = w.open({ delay: '1500ms' }); await s.canvas(); await opened(s); await s.dispatch('canvas', 'stroke', mark()); let p = paper(s, 'canvas', 'talk'); await p.do('add', box('old', { x: 0, y: 60 }))
    const t = Date.now(); const id = uuid(), q = { conversation: 'talk', id: 'q', text: 'What did I draw?', width: 90, height: 30 }; const r = await s.dispatch('canvas', 'ask', q, { id }); is(r, { status: 'asked' }, 'ask'); assert.ok(await has(s, 'q'), 'the question is a note already')
    for (let i = 1; i < 4; i++) committed(await s.dispatch('canvas', 'stroke', mark(i)), 'a stroke while Think waits'); assert.ok(!refused(await s.dispatch('canvas', 'move', { conversation: 'talk', id: 'q', x: 400, y: 400 }))); assert.ok(!refused(await s.dispatch('canvas', 'strike', { conversation: 'talk', id: 'old', mark: mark(4) })))
    assert.ok(Date.now() - t < 1400, `that took ${Date.now() - t} ms, as long as Think`); assert.ok(!await has(s, 'q/answer'), 'the answer should still be out'); assert.deepEqual((await s.dispatch('canvas', 'ask', q, { id })).args, r.args, 'a retry while it runs')
    await until(() => has(s, 'q/answer'), 'the answer'); const text = JSON.stringify((await s.look('canvas/talk'))['canvas/talk'].values); assert.ok(text.includes('"q/answer"') && text.split('What did I draw?').length > 2, `the answer should be a note containing the question, received ${short(text)}`)
    const a = await p.where('q/answer', 50000), at = await p.where('q', 60000); assert.ok(Math.hypot(a.x - at.x, a.y - at.y) < 1000, `expected the answer near the question at ${short(at)}, found ${short(a)}`)
    // Its size: a note 16 units past its right or lower edge fits without moving it; one unit closer does not.
    const rev = await s.revs('canvas/talk'); await sleep(300); assert.deepEqual(await s.revs('canvas/talk'), rev, 'one delivery'); await s.dispatch('canvas', 'move', { conversation: 'talk', id: 'q/answer', x: 5000, y: 5000 })
    for (const [i, at, moves] of [[0, { x: 5106, y: 5000 }, false], [1, { x: 5000, y: 5046 }, false], [2, { x: 5105, y: 5000 }, true]]) { const m = ok(await p.send('add', { id: `edge${i}`, text: '', width: 5, height: 5, ...at })).moved; assert.equal('q/answer' in m, moves, `the answer should be 90 by 30: a note at ${short(at)} gave ${short(m)}`); if (moves) break }
    await s.close(); s = w.open(); await s.canvas(); assert.deepEqual(await s.revs('canvas/strokes'), [5]); await s.close()
  })
  check('two conversations can wait for answers at once, and each gets its own', async w => {
    const s = w.open({ delay: '300ms' }); await s.canvas(); for (const c of ['one', 'two']) await opened(s, c); await Promise.all(['one', 'two'].map(c => s.dispatch('canvas', 'ask', { conversation: c, ...box('q'), text: `about ${c}` })))
    for (const [c, not] of [['one', 'two'], ['two', 'one']]) { await until(() => has(s, 'q/answer', c), `an answer in ${c}`); const t = JSON.stringify((await s.look(`canvas/${c}`))[`canvas/${c}`].values); assert.ok(!t.includes(`about ${not}`), `${c} got the wrong answer: ${short(t)}`) } await s.close()
  })
})
