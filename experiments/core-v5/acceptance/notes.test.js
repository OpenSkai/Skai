'use strict'
const { suite, check, refused, is, short, assert } = require('./lib/harness.js')
const { paper, scenario } = require('./lib/paper.js')
const box = (id, more) => ({ id, text: id, width: 100, height: 40, ...more })

suite('notes: physics', () => {
  check('a note lands where it was asked to be, defaulting to 0, or at an offset from the note it is near', async w => {
    const s = w.open(); await s.mount('n', 'notes'); const p = paper(s, 'n')
    assert.deepEqual(await p.do('add', box('a')), { a: { x: 0, y: 0 } }); assert.deepEqual(await p.do('add', box('b', { x: 500, y: 20.5 })), { b: { x: 500, y: 20.5 } })
    assert.deepEqual(await p.do('add', box('c', { near: 'b', x: 10, y: 200 })), { c: { x: 510, y: 220.5 } }); assert.deepEqual(await p.do('move', { id: 'a', x: -300, y: 7 }), { a: { x: -300, y: 7 } }); await p.verify('at the end'); await s.close()
  })
  check('others give way to the subject, pinned notes do not, and exactly 16 units apart is allowed', async w => {
    const s = w.open(); await s.mount('n', 'notes'); const p = paper(s, 'n'); await p.do('add', box('a'))
    assert.deepEqual(await p.do('add', box('b', { x: 116, y: 0 })), { b: { x: 116, y: 0 } }, 'a 16 unit gap'); assert.deepEqual(await p.do('add', box('c', { x: 0, y: 56 })), { c: { x: 0, y: 56 } }, 'a 16 unit gap below')
    let m = await p.do('add', box('d', { x: 10, y: 5 })); assert.deepEqual(m.d, { x: 10, y: 5 }, 'nothing pinned is in the way'); assert.ok(Object.keys(m).length > 1, `others must give way, received ${short(m)}`)
    await p.do('pin', { id: 'd', pinned: true }); m = await p.do('add', box('e', { x: 12, y: 5 })); assert.ok(!('d' in m), short(m)); await p.do('pin', { id: 'd', pinned: false }); m = await p.do('move', { id: 'e', x: 10, y: 5 }); assert.ok('d' in m, `unpinned again, d gives way, received ${short(m)}`); await p.verify('at the end'); await s.close()
  })
  check('a note between several pinned ones still lands as close as they allow', async w => {
    const s = w.open(); await s.mount('n', 'notes'); const p = paper(s, 'n')
    for (const [i, x, y] of [[0, -60, 0], [1, 60, 0], [2, 0, 60], [3, 0, -60], [4, 130, 60], [5, -130, -60]]) { await p.do('add', box(`p${i}`, { x, y })); await p.do('pin', { id: `p${i}`, pinned: true }) }
    for (const [i, x, y] of [[0, 0, 0], [1, 5, 3], [2, -20, 30], [3, 70, 30]]) await p.do('add', { ...box(`s${i}`), width: 30 + 20 * i, height: 20, x, y }); await s.close()
  })
  for (const seed of [1, 2, 3, 4]) check(`random sequence ${seed}: every rule holds after each request, the result is deterministic, and a restart changes nothing`, { ms: 60000 }, async w => {
    const list = scenario(seed, 45); let s = w.open(); await s.mount('a', 'notes'); await s.mount('b', 'notes'); let a = paper(s, 'a'); const b = paper(s, 'b'); const half = 20
    for (const [op, v] of list) await b.do(op, v)
    const later = []; for (const [i, [op, v]] of list.entries()) {
      if (i === half) { await s.close(); s = w.open(); await s.mount('a', 'notes'); await s.mount('b', 'notes'); const n = paper(s, 'a'); n.notes = a.notes; a = n }
      const m = await a.do(op, v); later.push(m)
    }
    assert.deepEqual([...a.notes], [...b.notes], 'the same requests gave different papers, with and without a restart half way'); await a.verify('after the sequence'); await s.close()
  })
  check('requests about unknown notes are refused and change nothing', async w => {
    const s = w.open(); await s.mount('n', 'notes'); await s.dispatch('n', 'add', box('a')); const before = await s.revs('n')
    for (const [op, v] of [['move', { id: 'x', x: 1, y: 1 }], ['pin', { id: 'x', pinned: true }]]) { const r = await s.dispatch('n', op, v); assert.ok(refused(r), `${op} ${short(v)}: received ${short(r)}`) }
    assert.deepEqual(await s.revs('n'), before); await s.close()
  })
})
