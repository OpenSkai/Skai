'use strict'
const { suite, check, assert, nameOf } = require('./lib/harness.js')
const { center, copy, mark, place, draw, word, combine, move, remove, undo, positions, origins, strokes, unmoved, stem, arch, dot } = require('./lib/paper.js')
const you = { by: 'human' }, ai = { by: 'ai' }

suite('the situations in the spec', () => {
  check('1. you both take a frame and move A: the AI is lost, is told the current last, finds it in its next frame, and lands from there', async w => {
    const s = await w.canvas(), a = await s.land(draw(stem)), mine = await s.frame(you), its = await s.frame(ai)
    const moved = await s.land(move(a, 5, 5), { frame: mine }), r = await s.lose(move(a, 9, 9), { ...ai, frame: its })
    assert.deepEqual(r.now, [moved], 'told A\'s current last')
    const next = await s.frame(ai), [, root, work] = (await s.read(next)).parts
    assert.equal((await s.items(root)).find(i => i.item === a).last, moved, 'the same, in the canvas it is given')
    const lost = await s.read((await s.read(work)).parts[1]); assert.deepEqual([lost.handle, lost.parts], [r.handle, [r.act, moved]], 'the same, in its own work')
    const v = await s.land(move(moved, 9, 9), { ...ai, frame: next }); assert.deepEqual(await s.item(a), { item: a, last: v, thing: nameOf(mark(stem)), from: center, dx: 9, dy: 9, gone: false }); await s.close()
  })
  check('2. you draw fifty strokes while the AI thinks: its answer, placed from your question, lands', async w => {
    const s = await w.canvas(), q = await s.land(word('why')), its = await s.frame(ai)
    for (let i = 0; i < 50; i++) { const r = await s.act(draw(stem, i, 1), { frame: await s.frame(you) }); assert.equal(r.value.status, 'landed') }
    const a = await s.land(word('so', 0, 40, q), { ...ai, frame: its }), item = await s.item(a); assert.deepEqual([item.from, item.dx, item.dy], [q, 0, 40]); assert.equal((await s.items()).length, 52); await s.close()
  })
  check('3. the AI removes A while you place a note from it: you are lost, and your note can still be read', async w => {
    let s = await w.canvas(); const a = await s.land(draw(stem)), mine = await s.frame(you), note = draw(arch, 3, 4, a); await s.land(remove(a), ai)
    const r = await s.lose(note, { frame: mine }); assert.deepEqual(r.now, [], 'A is not there'); assert.deepEqual(await s.live(), []); await s.close()
    s = await w.canvas(); assert.deepEqual((await s.read(nameOf(mark(arch)))).value, { path: arch }); assert.deepEqual((await s.read((await s.read(r.act)).parts[2])).parts, [nameOf(mark(arch)), a], 'and where it was meant to go'); await s.close()
  })
  check('4. you place A, the AI places B, you undo: A is gone and B stays, and the AI cannot undo anything of yours', async w => {
    const s = await w.canvas(), a = await s.land(draw(stem)), b = await s.land(draw(arch), ai); await s.lose(undo(a), ai, 'the AI undoing yours'); const c = await s.land(undo(a)); assert.deepEqual((await s.items()).map(i => [i.item, i.gone]), [[a, true], [b, false]])
    await s.lose(undo(c), ai, 'the AI undoing your undo'); await s.lose(undo(b), you, 'nor the other way around'); await s.close()
  })
  check('5. you and the AI type the same word: one thing, and both occasions can be found', async w => {
    const s = await w.canvas(), mine = await s.step(word('hi')), its = await s.step(word('hi'), ai), [a, b] = await s.items()
    assert.equal(a.thing, b.thing); assert.notEqual(a.item, b.item); assert.notEqual(mine.act, its.act)
    for (const [item, r, who] of [[a, mine, 'human'], [b, its, 'ai']]) assert.deepEqual([...await origins(s, [item.last])], [[r.act, { actor: who, frame: r.frame, output: nameOf(word('hi')) }]]); await s.close()
  })
  check('6. you draw the same stroke twice from new frames: one mark, two items, two acts', async w => {
    const s = await w.canvas(), one = await s.step(draw(stem)), two = await s.step(draw(stem)), items = await s.items()
    assert.deepEqual(items.map(i => [i.item, i.thing]), [one, two].map(r => [r.handle, nameOf(mark(stem))])); assert.notEqual(one.act, two.act); await s.close()
  })
  check('7. a word combined from chars combined from drawn marks: every actor and frame that drew them can be found from it', async w => {
    const s = await w.canvas(), drawn = []; for (const [i, by] of ['human', 'ai', 'third', 'human'].entries()) drawn.push(await s.step(draw(i % 2 ? arch : stem, i * 10, i), { by }))
    const nudge = await s.step(move(drawn[1].handle, 11, 3), { by: 'fourth' }), was = await strokes(s, await s.items())
    const h = await s.step(combine('char', { letter: 'h' }, [drawn[0].handle, nudge.handle]), ai), n = await s.step(combine('char', { letter: 'n' }, [drawn[2].handle, drawn[3].handle])), whole = await s.step(combine('word', { text: 'hn' }, [h.handle, n.handle]), { by: 'fifth' })
    const [item, ...rest] = await s.live(); assert.equal(rest.length, 0); unmoved(was, await strokes(s, [item]), 'combining')
    const found = await origins(s, [item.last]); for (const r of [...drawn, nudge, h, n, whole]) assert.equal(found.get(r.act)?.frame, r.frame, 'the act and its frame'); assert.equal(found.size, 8)
    assert.deepEqual([...new Set([...found.values()].map(f => f.actor))].sort(), ['ai', 'fifth', 'fourth', 'human', 'third']); for (const f of found.values()) assert.deepEqual((await s.read(f.frame)).value, { frame: ['canvas', f.actor] })
    const sent = new Set(); for (const f of found.values()) for (const p of (await s.read(f.output)).parts) sent.add(p)
    for (const m of await strokes(s, [item])) assert.ok(sent.has(m.mark), 'each stroke in the word is what somebody sent'); await s.close()
  })
  check('7, when what a stroke hung on was removed before it was combined: whoever drew it is still found', async w => {
    const s = await w.canvas(), base = await s.land(draw(dot)), drawn = await s.step(draw(stem, 5, 5, base), { by: 'third' }); await s.land(remove(base)); const { last } = await s.item(drawn.handle), c = await s.land(combine('char', { letter: 'l' }, [last]), ai)
    assert.equal((await origins(s, [c])).get(drawn.act)?.actor, 'third'); assert.equal(last, drawn.handle, 'the removal does not change what hung on it'); await s.close()
  })
  // 8 is in size.test.js.
  check('9. you draw, move, undo, undo: the stroke is gone. Undo the last undo, then the first: it is back, and then where you had moved it', async w => {
    const s = await w.canvas(), a = await s.land(draw(stem)), drawn = await s.item(a), m = await s.land(move(a, 5, 5)), moved = await s.item(a), u = await s.land(undo(m)); assert.deepEqual(await s.item(a), drawn, 'exactly what it was, `last` included')
    const uu = await s.land(undo(a)); assert.deepEqual(await s.items(), [{ ...drawn, last: uu, gone: true }]); await s.land(undo(uu)); assert.deepEqual(await s.item(a), drawn); await s.land(undo(u)); assert.deepEqual(await s.item(a), moved); await s.close()
  })
  check('10. you draw a and b, combine them and undo: both can be moved, each on its own', async w => {
    const s = await w.canvas(), a = await s.land(draw(stem, 1, 1)), b = await s.land(draw(arch, 2, 2)), was = await s.items(), c = await s.land(combine('char', { letter: 'n' }, [a, b])); await s.land(undo(c)); assert.deepEqual(await s.live(), was)
    await s.land(move(b, 50, 50)); assert.deepEqual((await s.live()).map(i => i.dx), [1, 50]); await s.land(move(a, 60, 60)); assert.deepEqual((await s.live()).map(i => i.dx), [60, 50]); await s.close()
  })
  check('11. you remove A and undo that, and the AI removes A: you cannot undo your removal again', async w => { const s = await w.canvas(), a = await s.land(draw(stem)), r = await s.land(remove(a)); await s.land(undo(r)); await s.land(remove(a), ai); await s.lose(undo(r)); assert.deepEqual(await s.live(), []); await s.close() })
  check('12. the AI nudges your stroke and undoes that: you can still undo drawing it', async w => { const s = await w.canvas(), a = await s.land(draw(stem)); await s.land(undo(await s.land(move(a, 1, 1), ai)), ai); await s.land(undo(a)); assert.deepEqual(await s.live(), []); await s.close() })
  check('13. A hangs on B, and you move B by 500 while the AI, from an older frame, moves A by naming no from: it lands, measured from where B is now', async w => {
    const s = await w.canvas(), b = await s.land(draw(arch, 10, 10)), a = await s.land(draw(stem, 1, 1, b)), frame = await s.frame(ai); await s.land(move(b, 510, 10)); await s.land(move(a, 3, 4), { ...ai, frame }); const i = await s.item(a); assert.deepEqual([i.from, i.dx, i.dy], [b, 3, 4]); assert.deepEqual(positions(await s.items()).get(a), [513, 14]); await s.close()
  })
  check('14. the AI copies your stroke: from its copy, both of you can be found', async w => {
    const s = await w.canvas(), mine = await s.step(draw(stem)), its = await s.step(copy(mine.handle, 9, 9), ai), item = await s.item(its.handle); assert.equal(item.thing, nameOf(mark(stem))); const found = await origins(s, [item.last]); assert.deepEqual([...found].map(([act, f]) => [act, f.actor, f.frame]).sort(), [[mine.act, 'human', mine.frame], [its.act, 'ai', its.frame]].sort()); await s.close()
  })
})
