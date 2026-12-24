'use strict'
// The canvas: situations 1 to 9 and 19, and every row and rule of "The canvas".
const { check, assert, stroke, nameOf, places, content, hash } = require('./lib/harness.js')
const erase = (l, parts) => ({ value: { erase: l }, parts }), undo = n => ({ value: { undo: n } })
const only = (r, ...l) => assert.deepEqual(r.places, l)

check('stroke-reopen', '1. Draw a stroke, close, open: the same place, handle and numbers, bit for bit', async w => {
  const made = { value: { points: [[0.1, 0.30000000000000004], [5e-324, 1.7976931348623157e308], [-7.25, 1e21], [123456789012.125, 1e-7]], color: '#0a1B2c', size: 0.1 } }
  let s = w.open()
  const r = await s.lands('human', made), one = await s.look(); await s.close()
  assert.deepEqual(r.done, { landed: '*' }); only(one, ['#' + r.act, nameOf(made)]); assert.equal(one.state, r.state)
  s = w.open(); const two = await s.look()
  assert.deepEqual({ ...two, id: 0 }, { ...one, id: 0 }); assert.deepEqual(content(two, '#' + r.act), { ...made, parts: [] }); await s.close()
})
check('same-stroke-twice', '2. The same stroke twice from one frame: one handle, two places, the same f, x and z, a different n', async w => {
  const s = w.open(), f = (await s.look()).state
  const a = await s.lands('human', stroke(), { frame: f }), b = await s.lands('human', stroke(), { frame: f }), l = await s.look()
  only(l, ['#' + a.act, nameOf(stroke())], ['#' + b.act, nameOf(stroke())]); await s.close()
  const { log, byN } = w.audit(), cut = n => { const { n: _, after, id, ...c } = log.crossings[n - 1]; return c }
  assert.deepEqual(cut(a.act), cut(b.act)); assert.notEqual(a.act, b.act)
  const [x, y] = [a, b].map(r => byN.get(r.act).crossings[1]); assert.deepEqual(cut(x.n), cut(y.n)); assert.notEqual(x.n, y.n)
  assert.deepEqual([x.after, y.after], [a.act, b.act])
})
check('human-and-ai-same', '3. A human and an AI draw the same: one handle, and two places that lead to each', async w => {
  const s = w.open(), a = await s.lands('human', stroke()), b = await s.lands('ai', stroke()), l = await s.look('ai')
  only(l, ['#' + a.act, nameOf(stroke())], ['#' + b.act, nameOf(stroke())]); assert.equal(Object.keys(l.handles).length, 1); assert.deepEqual(l.mine, [b.act]); await s.close()
  const { log } = w.audit(); assert.deepEqual([a, b].map(r => log.handles.get(log.crossings[r.act - 1].f).value), [{ actor: 'human' }, { actor: 'ai' }])
})
check('erase-race', '4. The same frame handle for both. Both erase the same stroke. The second is lost, is told, and finds it after a restart', async w => {
  let s = w.open(); const A = await s.lands('human', stroke()), p = '#' + A.act
  const f = await s.look(), g = await s.look('ai'); assert.equal(f.state, g.state)
  const e = erase([p], [places(f).get(p)])
  assert.deepEqual((await s.lands('human', e, { frame: f.state })).done, { erased: [p] })
  const lost = await s.loses('ai', e, { frame: g.state }), at = 'lost/#' + lost.act
  let l = await s.look('ai'); only(l, [at, places(l).get(at)])
  const c = content(l, at); assert.deepEqual(c.parts, [nameOf(e)]); assert.equal(c.value.lost.length > 0, true); assert.ok(l.mine.includes(lost.act)); await s.close()
  s = w.open(); const again = await s.look('ai'); assert.deepEqual({ ...again, id: 0 }, { ...l, id: 0 })
  // Nobody else can remove it, and it cannot be named. The actor can undo it.
  await s.refused('human', undo(lost.act)); await s.refused('ai', erase([at], [places(l).get(at)])); await s.refused('human', { value: { combine: [at], as: 1 }, parts: [places(l).get(at)] })
  assert.deepEqual((await s.lands('ai', undo(lost.act))).done, { undone: lost.act }); only(await s.look('ai')); await s.close()
})
check('old-frame-erase', '5. The AI looks, fifty strokes are drawn, its erase of an older stroke lands. Its frame is still what it was', async w => {
  const s = w.open(), A = await s.lands('human', stroke()), p = '#' + A.act, f = await s.look('ai'); let at = (await s.look()).state
  for (let i = 1; i <= 50; i++) at = (await s.lands('human', stroke(i), { frame: at })).frame
  const e = await s.lands('ai', erase([p], [places(f).get(p)]), { frame: f.state }); assert.deepEqual(e.done, { erased: [p] })
  assert.deepEqual({ ...await s.look('ai', 'canvas', f.state), id: 0 }, { ...f, id: 0 }); assert.equal((await s.look('ai')).places.length, 50); await s.close()
})
check('combine-into-word', '6. Three strokes combined into a letter, and that with another into a word. From the word every act and frame can be found', async w => {
  const s = w.open(), n = [1, 2, 3, 4].map(() => 0); for (const i in n) n[i] = (await s.lands(i % 2 ? 'ai' : 'human', stroke(+i))).act
  const p = n.map(x => '#' + x), hs = n.map((_, i) => nameOf(stroke(i)))
  const h1 = await s.lands('ai', { value: { combine: p.slice(0, 3), as: { letter: 'h' } }, parts: hs.slice(0, 3) }), L1 = '#' + h1.act; assert.deepEqual(h1.done, { landed: '*' })
  let l = await s.look('ai'); assert.deepEqual(content(l, L1), { value: { as: { letter: 'h' }, of: p.slice(0, 3) }, parts: hs.slice(0, 3) })
  const wd = await s.lands('human', { value: { combine: [p[3], L1], as: { word: ['h', null] } }, parts: [hs[3], places(l).get(L1)] }), W = '#' + wd.act
  l = await s.look(); assert.deepEqual(l.places.map(x => x[0]), [W]); assert.equal(Object.keys(l.handles).length, 6); await s.close()
  // From the word alone: places name acts, acts are crossings with a frame and an actor.
  const { log, byN } = w.audit(), found = [], walk = place => { const n = +place.slice(1), a = byN.get(n), c = log.crossings[n - 1]; found.push(n); assert.equal(c.x, a.frame); assert.ok(log.handles.has(c.x)); const m = log.handles.get(c.z).value; (m.combine ?? []).forEach(walk) }
  walk(l.places[0][0]); assert.deepEqual(found.sort((a, b) => a - b), [...n, h1.act, wd.act])
})
check('undo-and-back', '7. Draw, draw, undo, undo, undo both undos: everything is back and in its first order. The AI can undo none of it', async w => {
  let s = w.open(); const a = (await s.lands('human', stroke(1))).act, b = (await s.lands('human', stroke(2))).act, before = await s.look()
  const u = (await s.lands('human', undo(b))).act, v = (await s.lands('human', undo(a))).act; only(await s.look())
  for (const n of [a, b, u, v]) await s.refused('ai', undo(n))
  // First the first drawn, so that the order cannot come from when they returned.
  const x = await s.lands('human', undo(u)); only(await s.look(), ['#' + b, nameOf(stroke(2))]); const y = await s.lands('human', undo(v))
  const l = await s.look(); assert.deepEqual(l.places, before.places); assert.deepEqual(l.mine, [a, b, u, v, x.act, y.act])
  for (const n of [a, b, u, v, x.act, y.act]) await s.refused('ai', undo(n)); await s.close()
  s = w.open(); const m = await s.look(); assert.deepEqual(m.mine, l.mine); assert.deepEqual(m.places, before.places); assert.deepEqual((await s.look('ai')).mine, [])
  assert.deepEqual((await s.lands('human', undo(b))).done, { undone: b }); await s.close()
  const f = w.audit(); assert.deepEqual(f.fold(l.state).places.get('#' + a), [nameOf(stroke(1)), a], 'put back as whose it was')
})
check('changed-and-back', '8. The AI sees A. The human erases A and undoes that. The AI\'s erase of A lands', async w => {
  const s = w.open(), p = '#' + (await s.lands('human', stroke())).act, f = await s.look('ai'), A = places(f).get(p)
  const e = await s.lands('human', erase([p], [A])); await s.lands('human', undo(e.act))
  assert.deepEqual((await s.lands('ai', erase([p], [A]), { frame: f.state })).done, { erased: [p] }); await s.close()
})
check('equal-stroke-new-place', '9. The human erases A and draws an equal stroke: a new place. The AI is lost', async w => {
  const s = w.open(), p = '#' + (await s.lands('human', stroke())).act, f = await s.look('ai'), A = places(f).get(p)
  await s.lands('human', erase([p], [A])); const q = '#' + (await s.lands('human', stroke())).act
  const r = await s.loses('ai', erase([p], [A]), { frame: f.state }), l = await s.look('ai')
  assert.equal(places(l).get(q), A); assert.deepEqual(content(l, 'lost/#' + r.act).parts, [nameOf(erase([p], [A]))]); await s.close()
})
check('undo-after-others', '19. The AI erases A and undoes that. The human erases A. The AI undoes its erase again: lost', async w => {
  const s = w.open(), p = '#' + (await s.lands('human', stroke())).act, A = nameOf(stroke())
  const e = await s.lands('ai', erase([p], [A])), u = await s.lands('ai', undo(e.act)), h = await s.lands('human', erase([p], [A]))
  await s.loses('ai', undo(e.act)); let l = await s.look(); assert.ok(!places(l).has(p), 'the human\'s erase stays')
  // Its undo is no longer as it left it either. The human's own act still can be undone.
  await s.loses('ai', undo(u.act)); await s.lands('human', undo(h.act)); l = await s.look(); assert.equal(places(l).get(p), A); await s.close()
})
check('undo-twice', 'An undo of what is already undone is lost, and an undo of an undo restores as whose it was', async w => {
  const s = w.open(), a = (await s.lands('human', stroke())).act; const u = (await s.lands('human', undo(a))).act
  const r = await s.loses('human', undo(a)); await s.lands('human', undo(r.act)); await s.lands('human', undo(u)); await s.lands('human', undo(a)); await s.close()
})
check('race-names-another', 'A place must hold the same handle the actor named: a wrong handle, an empty place or no such place is lost', async w => {
  const s = w.open(), n = []; for (let i = 0; i < 3; i++) n.push('#' + (await s.lands('human', stroke(i))).act)
  const A = i => nameOf(stroke(i))
  const r = await s.loses('ai', erase([n[0]], [A(1)])); assert.deepEqual(content(await s.look(), 'lost/#' + r.act).parts, [nameOf(erase([n[0]], [A(1)])), A(0)], 'what is there now')
  await s.loses('ai', erase(['#999'], [A(1)])); await s.lands('human', erase([n[2]], [A(2)])); await s.loses('human', erase([n[2]], [A(2)]))
  // In the order named, without repeats or empty places, with those that did hold what was named.
  const same = '#' + (await s.lands('human', stroke(0))).act, many = erase([same, n[1], n[2], n[0]], [A(0), A(1), A(2), A(0)])
  const q = await s.loses('ai', many); assert.deepEqual(content(await s.look(), 'lost/#' + q.act).parts, [nameOf(many), A(0), A(1)])
  const c = { value: { combine: [n[1], n[0]], as: 'x' }, parts: [A(0), A(0)] }, k = await s.loses('ai', c); assert.deepEqual(content(await s.look(), 'lost/#' + k.act).parts, [nameOf(c), A(1), A(0)])
  // Not half of it.
  assert.deepEqual([n[0], n[1], same].map(p => places(k && r && s.looks.at(-1)).get(p)), [A(0), A(1), A(0)]); await s.close()
})
check('unnamed-does-not-matter', 'What was not named does not matter: two erases of different strokes from one frame both land', async w => {
  const s = w.open(), p = '#' + (await s.lands('human', stroke(1))).act, q = '#' + (await s.lands('human', stroke(2))).act
  const f = (await s.look()).state, g = (await s.look('ai')).state
  await s.lands('human', erase([p], [nameOf(stroke(1))]), { frame: f }); await s.lands('ai', erase([q], [nameOf(stroke(2))]), { frame: g }); only(await s.look()); await s.close()
})
check('undo-of-combine', 'An undo puts back each place that act changed, in its first order, and is lost if one of them is not as it left it', async w => {
  const s = w.open(), n = []; for (let i = 0; i < 3; i++) n.push('#' + (await s.lands('human', stroke(i))).act)
  const before = (await s.look()).places, all = n.map((_, i) => nameOf(stroke(i)))
  const c = await s.lands('ai', { value: { combine: n, as: null }, parts: all }), at = '#' + c.act, C = places(await s.look()).get(at)
  await s.lands('ai', undo(c.act)); assert.deepEqual((await s.look()).places, before)
  const d = await s.lands('ai', { value: { combine: n, as: null }, parts: all }), D = places(await s.look()).get('#' + d.act); assert.equal(C, D)
  await s.lands('human', erase(['#' + d.act], [D])); await s.loses('ai', undo(d.act)); assert.equal((await s.look()).places.filter(p => !p[0].startsWith('lost/')).length, 0, 'an undo of a part is not done')
  await s.close()
})
check('refusals', 'Refused: makes no sense, empty, a place twice, a lost/ place, another number of parts, not this actor\'s, or changed nothing. Nothing is put', async w => {
  const s = w.open(), a = (await s.lands('human', stroke())).act, p = '#' + a, A = nameOf(stroke()), st = (await s.look()).state, m = stroke().value
  const no = [erase([], []), erase([p, p], [A, A]), erase([p], []), erase([p], [A, A]), erase('#1', [A]), erase([1], [A]), erase(null, []), erase(['lost/#1'], [A]),
    { value: { combine: [], as: 1 } }, { value: { combine: [p, p], as: 1 }, parts: [A, A] }, { value: { combine: [p], as: 1 } }, { value: { combine: ['lost/#5', p], as: 1 }, parts: [A, A] },
    undo(999999), undo(0), undo(-1), undo(1.5), undo('1'), undo(null), undo([a]), undo(1),
    { value: null }, { value: 'x' }, { value: [] }, { value: {} }, { value: 7 }, { value: { scribble: 1 } }, { value: true },
    ...[{ points: [] }, { points: [[0, 0]] }, { points: 'x' }, { points: null }, { points: [[0, 0], [1]] }, { points: [[0, 0], [1, 2, 3]] }, { points: [[0, 0], ['1', 2]] }, { points: [[0, 0], [null, 2]] }, { points: [[0, 0], 5] },
      { color: 'red' }, { color: '#12345' }, { color: '#1234567' }, { color: '#12345g' }, { color: '1234567' }, { color: 0 }, { color: null }, { size: 0 }, { size: -1 }, { size: '2' }, { size: null }].map(x => ({ value: { ...m, ...x } })),
    ...['points', 'color', 'size'].map(k => { const v = { ...m }; delete v[k]; return { value: v } })]
  let last; for (const made of no) { last = await s.refused('human', made, { frame: st }); assert.equal(last.frame, st) }
  await s.refused('human', undo(last.act)); assert.equal((await s.look()).state, st); assert.deepEqual((await s.look()).mine, [a])
  for (const v of [{ ...m, color: '#ABCDEF' }, { ...m, size: 1e-300 }, { ...m, points: [[0, 0], [0, 0]] }]) await s.lands('human', { value: v }); await s.close()
})
check('frames-shown', 'A frame is a state this actor was shown: what it looked at, and what its own act made of a state it was shown', async w => {
  let s = w.open(); const f0 = (await s.look()).state, g0 = (await s.look('ai')).state; assert.equal(f0, g0)
  const a = await s.lands('human', stroke(1), { frame: f0 }); assert.equal(a.frame, a.state, 'made of a state it was shown')
  const o = { op: 'act', core: 'canvas', made: stroke(9) }
  await s.refuse({ ...o, by: 'ai', frame: a.state }, 'a frame of somebody else')
  const b = await s.act('ai', stroke(2), { frame: g0, id: 'b' }); assert.ok(b.state); assert.equal(b.frame, g0, 'it was not shown the state its act was put on')
  await s.refuse({ ...o, by: 'ai', frame: b.state }, 'a state it was not shown, though its own act made it')
  await s.refuse({ ...o, by: 'human', frame: b.state }, 'not yet shown')
  // Being shown it later does not change an old answer.
  await s.look('ai', 'canvas', a.state); assert.deepEqual(await s.act('ai', stroke(2), { frame: g0, id: 'b' }), b, 'a retry gives the same answer')
  assert.equal((await s.look('ai', 'canvas', b.state)).state, b.state); const c = await s.lands('ai', stroke(3), { frame: b.state }); assert.equal(c.frame, c.state)
  const d = await s.lands('human', stroke(4), { frame: f0 }); assert.equal(d.frame, f0); await s.close()
  s = w.open(); await s.refuse({ ...o, by: 'human', frame: c.state }, 'and after a restart'); await s.lands('ai', stroke(5), { frame: c.frame }); await s.lands('ai', stroke(6), { frame: a.state })
  await s.refuse({ ...o, by: 'nobody', frame: f0 }, 'shown to others only'); await s.close()
})
check('look-at-old-states', 'A look shows the state asked for: its places, and mine up to the one shown', async w => {
  const s = w.open(), first = await s.look(), seen = [first]
  assert.deepEqual([first.places, first.mine, first.handles], [[], [], {}]); assert.equal(first.state, hash({ state: 'canvas' }))
  for (let i = 0; i < 6; i++) { if (i === 3) await s.lands('human', erase([seen[1].places[0][0]], [seen[1].places[0][1]])); else await s.lands(i % 2 ? 'ai' : 'human', stroke(i)); seen.push(await s.look()) }
  for (const l of seen) assert.deepEqual({ ...await s.look('human', 'canvas', l.state), id: 0 }, { ...l, id: 0 }); await s.close()
})
