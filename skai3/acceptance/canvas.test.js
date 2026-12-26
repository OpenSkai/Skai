'use strict'
// The canvas: situations 1 to 9, 19, 23 and 35.
const { check, assert, stroke, erase, combine, undo, nameOf, places, shown, content, sameView } = require('./lib/harness.js')
const only = (v, ...l) => assert.deepEqual(shown(v), l)
const both = w => w.editors('human', 'ai')

check('stroke-reopen', '1. Draw a stroke, close, open: the same place, handle and numbers, bit for bit', async w => {
  const made = { value: { points: [[0.1, 0.30000000000000004], [5e-324, 1.7976931348623157e308], [-7.25, 1e21], [123456789012.125, 1e-7]], color: '#0a1B2c', size: 0.1 } }
  let s = both(w).open(); const r = await s.lands('human', made), one = await s.look(); await s.close()
  assert.deepEqual(r.done, { landed: '*' }); only(one, ['#' + r.act, nameOf(made)]); assert.deepEqual(one.places[0][2], 0); assert.equal(one.state, r.state)
  s = w.open(); const two = await s.look(); sameView(two, one); assert.deepEqual(content(two, '#' + r.act), { ...made, parts: [] }); await s.close(); w.sound()
})
check('same-stroke-twice', '2. Draw the same stroke twice from one scene: one handle, two places, and the core\'s two crossings have the same f, x and z and different n', async w => {
  const s = both(w).open(), on = await s.look(), a = await s.lands('human', stroke(), { on }), b = await s.lands('human', stroke(), { on }), l = await s.look()
  only(l, ['#' + a.act, nameOf(stroke())], ['#' + b.act, nameOf(stroke())]); assert.deepEqual(l.places.map(p => p[2]), [0, 1]); assert.equal(Object.keys(l.handles).length, 1); await s.close()
  const { log, byN } = w.audit(), cut = n => { const { f, x, z } = log.crossings[n - 1]; return { f, x, z } }; assert.deepEqual(cut(a.act), cut(b.act)); assert.notEqual(a.act, b.act)
  const [x, y] = [a, b].map(r => byN.get(r.act).crossings[1]); assert.deepEqual(cut(x.n), cut(y.n)); assert.notEqual(x.n, y.n); assert.deepEqual([x.after, y.after], [a.act, b.act])
})
check('human-and-ai-same', '3. A human and an AI draw the same: one handle, and two places that lead to each', async w => {
  const s = both(w).open(), a = await s.lands('human', stroke()), b = await s.lands('ai', stroke()), l = await s.look('ai')
  only(l, ['#' + a.act, nameOf(stroke())], ['#' + b.act, nameOf(stroke())]); assert.equal(Object.keys(l.handles).length, 1); assert.deepEqual(l.mine, [b.act]); await s.close()
  const { log } = w.audit(); assert.deepEqual([a, b].map(r => log.handles.get(log.crossings[r.act - 1].f).value), [{ actor: 'human' }, { actor: 'ai' }])
})
check('erase-race', '4. Both are shown the same state. Both erase the same stroke. The second is lost, is told so, and finds it in its next view and after a restart', async w => {
  let s = both(w).open(); const A = await s.lands('human', stroke()), p = '#' + A.act, f = await s.look(), g = await s.look('ai'); assert.equal(f.state, g.state)
  const e = erase([p], [places(f).get(p)]); assert.deepEqual((await s.lands('human', e, { on: f })).done, { erased: [p] })
  const lost = await s.loses('ai', e, { on: g }), at = 'lost/#' + lost.act; let l = await s.look('ai'); only(l, [at, places(l).get(at)])
  const c = content(l, at); assert.deepEqual(c.parts, [nameOf(e)]); assert.ok(c.value.lost.length > 0); assert.ok(l.mine.includes(lost.act)); await s.close()
  s = w.open(); sameView(await s.look('ai'), l)
  // The actor sees it in every later state until it undoes the losing act. Nobody else can remove it.
  await s.lands('human', stroke(3)); assert.ok(places(await s.look('ai')).has(at)); await s.refused('human', undo(lost.act))
  for (const by of ['human', 'ai']) { await s.refused(by, erase([at], [places(l).get(at)])); await s.refused(by, combine([at], [places(l).get(at)], 1)) }
  assert.deepEqual((await s.lands('ai', undo(lost.act))).done, { undone: lost.act }); assert.ok(!places(await s.look('ai')).has(at)); await s.close(); w.sound()
})
check('old-scene-erase', '5. The AI looks, fifty strokes are drawn, its erase of an older stroke lands. Its scene is still what it was', async w => {
  const s = both(w).open(), A = await s.lands('human', stroke()), p = '#' + A.act, f = await s.look('ai'), on = await s.look()
  for (let i = 1; i <= 50; i++) await s.lands('human', stroke(i), { on })
  const e = await s.lands('ai', erase([p], [places(f).get(p)]), { on: f }); assert.deepEqual(e.done, { erased: [p] }); sameView(await s.look('ai', 'canvas', { state: f.state }), f); assert.equal((await s.look('ai')).places.length, 50); await s.close()
  const a = w.audit(); assert.deepEqual(a.H(a.byN.get(e.act).scene).parts, [f.state])
})
check('combine-into-word', '6. Three strokes are combined with as: {"letter":"h"}, and that with another into a word. From the word every act and scene can be found', async w => {
  const s = both(w).open(), n = []; for (let i = 0; i < 4; i++) n.push((await s.lands(i % 2 ? 'ai' : 'human', stroke(i))).act)
  const p = n.map(x => '#' + x), hs = n.map((_, i) => nameOf(stroke(i))), h1 = await s.lands('ai', combine(p.slice(0, 3), hs.slice(0, 3), { letter: 'h' })), L1 = '#' + h1.act; assert.deepEqual(h1.done, { landed: '*' })
  let l = await s.look('ai'); assert.deepEqual(content(l, L1), { value: { as: { letter: 'h' }, of: p.slice(0, 3) }, parts: hs.slice(0, 3) })
  const wd = await s.lands('human', combine([p[3], L1], [hs[3], places(l).get(L1)], { word: ['h', null] })), W = '#' + wd.act
  l = await s.look(); assert.deepEqual(shown(l).map(x => x[0]), [W]); assert.equal(Object.keys(l.handles).length, 6); assert.equal(l.places[0][2], 5, 'the sixth place that was filled'); await s.close()
  // From the word alone: places name acts, acts are crossings with a scene and an actor.
  const a = w.audit(), found = [], walk = place => { const k = +place.slice(1), c = a.log.crossings[k - 1]; found.push(k); assert.ok('scene' in a.H(c.x).value && 'actor' in a.H(c.f).value); (a.H(c.z).value.combine ?? []).forEach(walk) }
  walk(l.places[0][0]); assert.deepEqual(found.sort((a, b) => a - b), [...n, h1.act, wd.act])
})
check('undo-and-back', '7. Draw, draw, undo, undo, then undo both undos: everything is back and in its first order. The AI can undo none of it. After a restart, mine still says what there is to undo', async w => {
  let s = both(w).open(); const a = (await s.lands('human', stroke(1))).act, b = (await s.lands('human', stroke(2))).act, before = await s.look()
  const u = (await s.lands('human', undo(b))).act, v = (await s.lands('human', undo(a))).act; only(await s.look()); for (const n of [a, b, u, v]) await s.refused('ai', undo(n))
  // First the last drawn, so that the order cannot come from when they returned.
  const x = await s.lands('human', undo(u)); only(await s.look(), ['#' + b, nameOf(stroke(2))]); const y = await s.lands('human', undo(v)), l = await s.look(); assert.deepEqual(l.places, before.places); assert.deepEqual(l.mine, [a, b, u, v, x.act, y.act])
  for (const n of [a, b, u, v, x.act, y.act]) await s.refused('ai', undo(n)); await s.close()
  s = w.open(); const m = await s.look(); assert.deepEqual(m.mine, l.mine); assert.deepEqual(m.places, before.places); assert.deepEqual((await s.look('ai')).mine, []); assert.deepEqual((await s.lands('human', undo(b))).done, { undone: b }); await s.close()
  assert.deepEqual(w.audit().fold(l.state).places.get('#' + a), [nameOf(stroke(1)), a], 'put back as whose it was'); w.sound()
})
check('changed-and-back', '8. The AI sees A. The human erases A and undoes that. The AI\'s erase of A lands', async w => {
  const s = both(w).open(), p = '#' + (await s.lands('human', stroke())).act, on = await s.look('ai'), A = places(on).get(p), e = await s.lands('human', erase([p], [A])); await s.lands('human', undo(e.act))
  assert.deepEqual((await s.lands('ai', erase([p], [A]), { on })).done, { erased: [p] }); await s.close()
})
check('equal-stroke-new-place', '9. The human erases A and draws an equal stroke: a new place. The AI is lost', async w => {
  const s = both(w).open(), p = '#' + (await s.lands('human', stroke())).act, on = await s.look('ai'), A = places(on).get(p); await s.lands('human', erase([p], [A])); const q = '#' + (await s.lands('human', stroke())).act
  const r = await s.loses('ai', erase([p], [A]), { on }), l = await s.look('ai'); assert.equal(places(l).get(q), A); assert.deepEqual(content(l, 'lost/#' + r.act).parts, [nameOf(erase([p], [A]))]); await s.close()
})
check('undo-after-others', '19. The AI erases A and undoes that. The human erases A. The AI undoes its erase again: lost', async w => {
  const s = both(w).open(), p = '#' + (await s.lands('human', stroke())).act, A = nameOf(stroke()), e = await s.lands('ai', erase([p], [A])), u = await s.lands('ai', undo(e.act)), h = await s.lands('human', erase([p], [A]))
  await s.loses('ai', undo(e.act)); assert.ok(!places(await s.look()).has(p), 'the human\'s erase stays')
  // The same emptiness, left by another act. Its undo is no longer as it left it either. The human's own act still can be undone.
  await s.loses('ai', undo(u.act)); await s.lands('human', undo(h.act)); assert.equal(places(await s.look()).get(p), A); await s.close(); w.sound()
})
check('not-in-the-scene', '23. The human sees A only, B is drawn after. An act from that scene names B, with the right handle: refused', async w => {
  const s = both(w).open(), A = '#' + (await s.lands('human', stroke(1))).act, on = await s.look(), B = '#' + (await s.lands('ai', stroke(2))).act
  await s.refused('human', erase([B], [nameOf(stroke(2))]), { on }); await s.refused('human', combine([A, B], [1, 2].map(i => nameOf(stroke(i))), 1), { on }); await s.lands('human', erase([B], [nameOf(stroke(2))])); await s.lands('human', erase([A], [nameOf(stroke(1))]), { on }); await s.close()
})
check('null-in-a-mark', '35. A mark with [[null,1],[2,3]] goes all the way to the core, which refuses it', async w => {
  const s = both(w).open(), made = { value: { points: [[null, 1], [2, 3]], color: '#112233', size: 1 } }, r = await s.refused('human', made); await s.close(); const a = w.audit(), c = a.byN.get(r.act).crossings; assert.equal(c.length, 2); assert.equal(a.H(c[1].x).parts[3], nameOf(made)); assert.deepEqual(a.H(nameOf(made)).value, made.value)
})
check('undo-twice', 'For an undo: a place that act changed is not as that act left it. An undo of an undo restores as whose it was', async w => {
  const s = both(w).open(), a = (await s.lands('human', stroke())).act, u = (await s.lands('human', undo(a))).act, r = await s.loses('human', undo(a)); await s.lands('human', undo(r.act)); await s.lands('human', undo(u)); await s.lands('human', undo(a)); await s.close()
})
check('lost-parts', 'lost/* gets what the actor made and what is there now, in the order named, without repeats or empty places', async w => {
  const s = both(w).open(), n = []; for (let i = 0; i < 4; i++) n.push('#' + (await s.lands('human', stroke(i % 3))).act); const A = i => nameOf(stroke(i)), on = await s.look('ai')
  await s.lands('human', erase([n[2]], [A(2)])); const many = erase([n[3], n[1], n[2], n[0]], [A(0), A(1), A(2), A(0)]), q = await s.loses('ai', many, { on }), l = await s.look('ai')
  assert.deepEqual(content(l, 'lost/#' + q.act).parts, [nameOf(many), A(0), A(1)]); assert.deepEqual([n[0], n[1], n[3]].map(p => places(l).get(p)), [A(0), A(1), A(0)], 'not half of it')
  const c = combine([n[2], n[1], n[0]], [A(2), A(1), A(0)], 'x'), k = await s.loses('ai', c, { on }); assert.deepEqual(content(await s.look(), 'lost/#' + k.act).parts, [nameOf(c), A(1), A(0)]); await s.close()
})
check('unnamed-does-not-matter', 'What was not named does not matter: two erases of different strokes from one state both land', async w => {
  const s = both(w).open(), p = '#' + (await s.lands('human', stroke(1))).act, q = '#' + (await s.lands('human', stroke(2))).act, f = await s.look(), g = await s.look('ai')
  await s.lands('human', erase([p], [nameOf(stroke(1))]), { on: f }); await s.lands('ai', erase([q], [nameOf(stroke(2))]), { on: g }); only(await s.look()); await s.close()
})
check('undo-of-combine', 'An undo puts back each place that act changed, and is lost if one of them is not as it left it. Combine has one part for each place, also for equal strokes', async w => {
  const s = both(w).open(), n = [], i3 = [0, 1, 0]; for (const i of i3) n.push('#' + (await s.lands('human', stroke(i))).act); const before = (await s.look()).places, all = i3.map(i => nameOf(stroke(i)))
  const c = await s.lands('ai', combine(n, all, null)), l = await s.look(), C = places(l).get('#' + c.act); assert.deepEqual(l.handles[C].parts, all); await s.lands('ai', undo(c.act)); assert.deepEqual((await s.look()).places, before)
  const d = await s.lands('ai', combine(n, all, null)), D = places(await s.look()).get('#' + d.act); assert.equal(C, D); await s.lands('human', erase(['#' + d.act], [D])); await s.loses('ai', undo(d.act)); assert.equal(shown(await s.look()).filter(p => !p[0].startsWith('lost/')).length, 0, 'an undo of a part is not done'); await s.close()
})
check('refusals', 'refused: it makes no sense, is empty, names a place twice, names a lost/ place, has another number of parts than places, names a handle that the place did not hold in the scene, or undoes something that is not this actor\'s or changed nothing. Nothing is put', async w => {
  const s = both(w).open(), a = (await s.lands('human', stroke())).act, p = '#' + a, A = nameOf(stroke()), ai = (await s.lands('ai', stroke(1))).act, on = await s.look(), m = stroke().value
  const no = [erase([], []), erase([p, p], [A, A]), erase([p], []), erase([p], [A, A]), erase('#1', [A]), erase([1], [A]), erase(null, []), erase(['lost/#1'], [A]), erase([p], [nameOf(stroke(1))]), erase(['#999'], [A]),
    combine([], [], 1), combine([p, p], [A, A], 1), combine([p], [], 1), combine(['lost/#5', p], [A, A], 1), combine([p, '#' + ai], [A, A], 1), undo(999999), undo(0), undo(-1), undo(1.5), undo('1'), undo(null), undo([a]), undo(1), undo(ai),
    ...[null, 'x', [], {}, 7, { scribble: 1 }, true].map(value => ({ value })),
    ...[{ points: [] }, { points: [[0, 0]] }, { points: 'x' }, { points: null }, { points: [[0, 0], [1]] }, { points: [[0, 0], [1, 2, 3]] }, { points: [[0, 0], ['1', 2]] }, { points: [[0, 0], [null, 2]] }, { points: [[0, 0], 5] },
      { color: 'red' }, { color: '#12345' }, { color: '#1234567' }, { color: '#12345g' }, { color: '1234567' }, { color: 0 }, { color: null }, { size: 0 }, { size: -1 }, { size: '2' }, { size: null }].map(x => ({ value: { ...m, ...x } })),
    ...['points', 'color', 'size'].map(k => { const v = { ...m }; delete v[k]; return { value: v } })]
  let last; for (const made of no) last = await s.refused('human', made, { on }); await s.refused('human', undo(last.act)); const l = await s.look(); assert.equal(l.state, on.state); assert.deepEqual(l.mine, [a])
  for (const v of [{ ...m, color: '#ABCDEF' }, { ...m, size: 1e-300 }, { ...m, points: [[0, 0], [0, 0]] }]) await s.lands('human', { value: v }); await s.close(); w.sound()
})
