'use strict'
const { suite, check, assert, short, nameOf, hash } = require('./lib/harness.js')
const { center, mark, place, draw, type, word, char, copy, combine, move, remove, undo, positions, strokes, unmoved, stem, arch, dot } = require('./lib/paper.js')
const ai = { by: 'ai' }, nowhere = hash({ actor: 'human' }), n = lasts => combine('char', { letter: 'n' }, lasts)
const look = async s => { const items = await s.items(); return { items, strokes: await strokes(s, items), at: positions(items) } }
const without = (view, ...items) => view.strokes.filter(m => !items.includes(m.item))
// a <- b <- c, and d alone.
async function family(s) { const a = await s.land(word('one', 10, 20)), b = await s.land(draw(arch, 5, -7, a)), c = await s.land(char('i', -4, 30, b)), d = await s.land(draw(dot, 100, 100)); return { a, b, c, d } }
// The state is as it was except for these items, which are exactly as given.
const only = async (s, was, changes, why) => assert.deepEqual(await s.items(), [...was.map(i => ({ ...i, ...changes[i.item] })), ...(changes.new ? [changes.new] : [])], why)

suite('what an actor can send', () => {
  check('place: from is the canvas\'s beginning if left out or named, dx and dy are 0 if left out', async w => {
    const s = await w.canvas(), a = await s.land({ value: { op: 'place' }, parts: [mark(stem)] }), b = await s.land(draw(arch, 2.5, -3, a)), c = await s.land(draw(dot, 1, 2, center)), thing = p => nameOf(mark(p))
    assert.deepEqual(await s.items(), [{ item: a, last: a, thing: thing(stem), from: center, dx: 0, dy: 0, gone: false }, { item: b, last: b, thing: thing(arch), from: a, dx: 2.5, dy: -3, gone: false }, { item: c, last: c, thing: thing(dot), from: center, dx: 1, dy: 2, gone: false }]); await s.close()
  })
  check('place what a core makes of args, from the center or from an item', async w => {
    const s = await w.canvas(), a = await s.land(word('hi')), b = await s.land(char('h', 1, 2, a)); assert.equal((await s.read((await s.item(a)).thing)).value.text, 'hi'); const i = await s.item(b); assert.deepEqual([i.from, i.dx, i.dy], [a, 1, 2]); assert.equal((await s.read(i.thing)).value.letter, 'h'); await s.close()
  })
  check('copy: its thing again, from the center or an item, changing nothing', async w => {
    const s = await w.canvas(), { a, b, d } = await family(s), was = await s.items(), c = await s.land(copy(b, 3, 4), ai), i = { item: c, last: c, thing: was[1].thing, from: center, dx: 3, dy: 4, gone: false }; await only(s, was, { new: i }); const e = await s.land(copy(c, 0, 0, d)); assert.deepEqual(await s.item(e), { ...i, item: e, last: e, from: d, dx: 0, dy: 0 }); void a; await s.close()
  })
  check('move: a new last and place, and what hangs on it goes along; without from it stays placed from what it is placed from', async w => {
    const s = await w.canvas(), { a, b, c, d } = await family(s), was = await look(s), v = await s.land(move(b, 50, 60), ai); await only(s, was.items, { [b]: { last: v, dx: 50, dy: 60 } }); const p = was.at, q = (await look(s)).at; assert.deepEqual([q.get(c)[0] - p.get(c)[0], q.get(c)[1] - p.get(c)[1]], [45, 67])
    const x = await s.land(move(v, 1, 1, d)); assert.equal((await s.item(b)).from, d); await s.land(move(x, 2, 2, center)); assert.deepEqual((await look(s)).at.get(b), [2, 2], 'the center is named by the canvas\'s beginning'); void a; await s.close()
  })
  check('remove: it is gone and keeps its place; nothing else changes, and what hung on it stays and can still be moved', async w => {
    const s = await w.canvas(), { a, b, c } = await family(s), was = await look(s), r = await s.land(remove(b), ai); await only(s, was.items, { [b]: { last: r, gone: true } }); unmoved(without(was, b), (await look(s)).strokes, 'the rest'); const m = await s.land(move(c, 1, 1)); assert.deepEqual([(await s.item(c)).from, (await look(s)).at.get(c)], [b, [16, 14]]); await s.lose(move(m, 2, 2, b), {}, 'naming what is gone'); void a; await s.close()
  })
  check('combine: they are gone, and one thing made of them is where the first was; nothing moves', async w => {
    const s = await w.canvas(), base = await s.land(draw(dot, -50, 9)), a = await s.land(draw(stem, 10, 20, base)), b = await s.land(draw(arch, 3, 4, a)), c = await s.land(draw(dot, 70, 1)), d = await s.land(draw(stem, 5, 6, b)), was = await look(s)
    const h = await s.land(combine('char', { letter: 'h' }, [a, b])); let now = await look(s); unmoved(was.strokes, now.strokes, 'marks into a char'); const { thing, ...i } = await s.item(h), { from, dx, dy } = i; await only(s, was.items, { [a]: { last: h, gone: true }, [b]: { last: h, gone: true }, new: { item: h, last: h, thing, from, dx, dy, gone: false } }); assert.deepEqual(now.at.get(h), was.at.get(a))
    assert.deepEqual(await s.read(thing), { handle: thing, value: { letter: 'h', at: [{ dx: 0, dy: 0 }, { dx: 3, dy: 4 }] }, parts: [mark(stem), mark(arch)].map(nameOf) }); const k = await s.land(combine('char', { letter: 'i' }, [c, d]), ai); await s.land(combine('word', { text: 'ih' }, [k, h])); now = await look(s); unmoved(was.strokes, now.strokes, 'chars into a word'); assert.equal((await s.live()).length, 2); await s.close()
  })
  check('combine when the first was placed from another one combined, or from something that hangs on one', async w => {
    for (const through of [false, true]) { const s = await w.child().canvas(), b = await s.land(draw(arch, 40, 50)), x = await s.land(draw(dot, 9, 9, b)), a = await s.land(draw(stem, -3, 6, through ? x : b)); await s.land(draw(dot, 1, 2, a)); const was = await look(s); await s.land(n([a, b])); unmoved(was.strokes, (await look(s)).strokes, `through ${through}`); assert.equal((await s.live()).length, 3); await s.close() }
  })
  check('a version has the version before it, the act, and the new thing if there is one', async w => {
    const s = await w.canvas(), parts = async v => { const { parts } = await s.read(v), acts = []; for (const p of parts.slice(1)) if ((await s.read(p)).value === 'run') acts.push(p); assert.equal(acts.length, 1); return parts }, thing = nameOf(mark(stem))
    const a = await s.land(draw(stem)), b = await s.land(draw(arch, 1, 1, a)), m = await s.land(move(a, 4, 4)), k = await s.land(copy(m)), c = await s.land(n([m, b])), r = await s.land(remove(c)), u = await s.land(undo(r)); for (const v of [a, b, m, k, c, r, u]) await parts(v); for (const v of [a, k]) assert.ok((await parts(v)).includes(thing)); assert.ok((await parts(c)).includes((await s.item(c)).thing)); await s.close()
  })
  check('bad acts are lost and change nothing', async w => {
    const s = await w.canvas(), a = await s.land(draw(stem, 1, 1)), b = await s.land(draw(arch, 2, 2)), junk = nameOf(mark(stem)), r = await s.land(remove(b)), m = await s.land(move(a, 3, 3)), bare = value => ({ value, parts: [] })
    for (const x of [place(mark(stem), '1', 0), place(mark(stem), 0, []), place(mark(stem), null, 0), bare({ op: 'place' }), bare({ op: 'move', dx: 1 }), bare({ op: 'remove' }), bare({ op: 'undo' }), bare({ op: 'copy' }), copy(m, 'x', 0), copy(nowhere), copy(junk), copy(center), move(nowhere), move(junk), move(center), move(m, 'x', 0), remove(nowhere), remove(center), remove(b), remove(r), move(r, 1, 1), undo(nowhere), undo(center), undo(junk), draw(dot, 0, 0, nowhere), draw(dot, 0, 0, b), draw(dot, 0, 0, m), move(m, 0, 0, a), n([m, b]), n([nowhere])]) await s.lose(x, {}, short(x))
    assert.deepEqual((await s.lose(combine('word', { text: 'x' }, [m]))).now, [], 'a refusal by a core below the canvas has no `now`'); for (const x of [type('nope', {}), type('../canvas', {}), type('constructor', {}), type('__proto__', {}), type('word', {}), type('word', { text: 'a b' }), type('char', { letter: 'ab' }), combine('nope', {}, [m])]) await s.miss(x, {}, short(x)); assert.equal((await s.live()).length, 1); await s.close()
  })
  check('nothing may be placed from itself, however indirectly, also through what is gone', async w => {
    const s = await w.canvas(), { a, b, c, d } = await family(s); for (const from of [a, b, c]) await s.lose(move(a, 0, 0, from), {}, 'loop'); await s.land(remove(b)); await s.lose(move(a, 0, 0, c), {}, 'c hangs on what is gone, which hangs on a'); const v = await s.land(move(c, 0, 0, d)); await s.land(move(a, 0, 0, c)); await s.lose(move(d, 0, 0, a)); void v; positions(await s.items()); await s.close()
  })
})

suite('losing a race', () => {
  // Both take a frame of the family. The other's acts land first; v is the last of them.
  const race = (name, theirs, mine, now) => check(name, async w => {
    const s = await w.canvas(), f = await family(s), frame = await s.frame(); let v; for (const act of [theirs].flat()) v = await s.land(act(f, v), ai)
    if (!now) await s.land(mine(f, v), { frame }); else { const r = await s.lose(mine(f, v), { frame }); assert.deepEqual([...new Set(r.now)].sort(), now(f, v).sort(), '`now` holds the current last of each item it reached for that is still there, or of what it was combined into') } await s.close()
  })
  const none = () => []
  race('changes: moving what was moved is lost', f => move(f.d, 1, 1), f => move(f.d, 2, 2), (f, v) => [v])
  race('changes: removing what was moved is lost', f => move(f.d, 1, 1), f => remove(f.d), (f, v) => [v])
  race('changes: moving what was removed is lost, with nothing there now', f => remove(f.d), f => move(f.d, 2, 2), none)
  race('changes: combining is lost if one was moved, and is told of all', f => move(f.d, 1, 1), f => n([f.b, f.d]), (f, v) => [f.b, v])
  race('changes: combining is lost if one was removed, and is told of the other', f => remove(f.d), f => n([f.b, f.d]), f => [f.b])
  race('changes: moving what was combined is lost, and is told of what it was combined into', f => n([f.b, f.d]), f => move(f.d, 2, 2), (f, v) => [v])
  race('the same when that has moved since', [f => n([f.b, f.d]), (f, v) => move(v, 1, 1)], f => move(f.d, 2, 2), (f, v) => [v])
  race('the same when that was combined again', [f => n([f.b, f.d]), (f, v) => combine('word', { text: 'n' }, [v])], f => move(f.d, 2, 2), (f, v) => [v])
  race('but not when that was removed', [f => n([f.b, f.d]), (f, v) => remove(v)], f => move(f.d, 2, 2), none)
  race('changes: moving what was changed onto something is told of both', f => move(f.c, 1, 1), f => move(f.c, 2, 2, f.d), (f, v) => [v, f.d])
  race('leans on: placing from what was removed is lost', f => remove(f.d), f => draw(stem, 1, 1, f.d), none)
  race('leans on: placing from what was combined away is lost, and is told of what it was combined into', f => n([f.b, f.d]), f => draw(stem, 1, 1, f.d), (f, v) => [v])
  race('leans on: moving to what was removed is lost, and is told of what it moved', f => remove(f.d), f => move(f.c, 1, 1, f.d), f => [f.c])
  race('leans on: a copy placed from what was removed is lost', f => remove(f.d), f => copy(f.d, 1, 1, f.d), none)
  race('leans on: having moved is fine', f => move(f.d, 1, 1), f => draw(stem, 1, 1, f.d))
  race('a loop made by both is lost, and is told of both', f => move(f.d, 1, 1, f.a), f => move(f.a, 1, 1, f.d), (f, v) => [f.a, v])
  race('changed and put back is not changed', [f => move(f.d, 1, 1), (f, v) => undo(v)], f => move(f.d, 2, 2))
  race('removed and put back is not gone', [f => remove(f.d), (f, v) => undo(v)], f => draw(stem, 1, 1, f.d))
  race('combined and put back is not changed', [f => n([f.b, f.d]), (f, v) => undo(v)], f => n([f.d, f.b]))
  race('nothing else matters: moving something while what it hangs on moves', f => move(f.a, 1, 1), f => move(f.c, 2, 2, f.b))
  race('nothing else matters: moving something while what it hangs on is removed, naming no from', f => remove(f.b), f => move(f.c, 2, 2))
  race('nothing else matters: moving what something else was just placed from', f => draw(stem, 1, 1, f.d), f => move(f.d, 2, 2))
  race('nothing else matters: combining others', f => n([f.b, f.d]), f => move(f.a, 1, 1))
  race('nothing else matters: the same thing being placed again', () => word('one', 10, 20), () => word('one', 10, 20))
  race('a copy of what was moved lands', f => move(f.d, 1, 1), f => copy(f.d, 2, 2))
  race('a copy of what is gone by now lands', f => remove(f.d), f => copy(f.d, 2, 2))
  race('a last newer than the frame is fine if the item was there', f => move(f.d, 1, 1), (f, v) => move(v, 2, 2))
  race('leaning on what was not on the canvas in its own frame is lost, though it is there now', () => draw(stem, 7, 7), (f, v) => draw(dot, 1, 1, v), (f, v) => [v])
  race('the same for moving it', () => draw(stem, 7, 7), (f, v) => move(v, 1, 1), (f, v) => [v])
  check('the same for copying it', async w => { const s = await w.canvas(), frame = await s.frame(), a = await s.land(draw(stem), ai); await s.lose(copy(a, 1, 1), { frame }); await s.close() })
  check('the last of a combination also belongs to what is gone in it, but names what is there', async w => {
    const s = await w.canvas(), a = await s.land(draw(stem)), b = await s.land(draw(arch)), c = await s.land(n([a, b])), frame = await s.frame(); await s.land(copy(c, 9, 9)); const m = await s.land(move(c, 1, 1), ai); assert.deepEqual((await s.lose(remove(c), { frame })).now, [m]); await s.land(undo(m), ai); await s.land(remove(c), { frame }); assert.equal((await s.live()).length, 1); await s.close()
  })
  check('a last from before its frame is lost', async w => { const s = await w.canvas(), a = await s.land(draw(stem)); await s.land(move(a, 1, 1)); await s.lose(move(a, 2, 2)); await s.close() })
})

suite('undo', () => {
  for (const [name, change] of Object.entries({ 'a place': () => draw(stem, 7, 7), 'a copy': f => copy(f.b, 7, 7), 'a move': f => move(f.d, 9, 9, f.a), 'a move of something others hang on': f => move(f.b, 9, 9), 'a remove': f => remove(f.d), 'the removal of something others hang on': f => remove(f.b), 'a combine': f => n([f.d, f.b]) })) check(`undoing ${name} sets what it changed to exactly what it was, and undoing the undo brings it back, over and over`, async w => {
    const s = await w.canvas(), f = await family(s), before = await s.items(), v = await s.land(change(f)), after = await s.items(), made = after.length > before.length; let last = v, first
    for (let i = 0; i < 4; i++) { last = await s.land(undo(last)); first ??= last; assert.deepEqual(await s.items(), i % 2 ? after : made ? [...before, { ...after.at(-1), last: first, gone: true }] : before) } assert.equal((await s.chain(last)).length, 10, 'nothing is taken out of the history'); await s.close()
  })
  check('it is lost if anything that version changed is not as it left it, whoever did it', async w => {
    const s = await w.canvas(), a = await s.land(draw(stem)), b = await s.land(draw(arch)), c = await s.land(n([a, b])); await s.lose(undo(a), {}, 'combined since'); const m = await s.land(move(c, 1, 1), ai); await s.lose(undo(c), {}, 'moved by the AI since'); await s.land(undo(m), ai); await s.land(undo(c)); await s.land(undo(a)); const d = await s.land(draw(dot)); await s.land(move(d, 0, 0)); await s.lose(undo(d), {}, 'moved by yourself, to where it was'); void b; await s.close()
  })
  check('it is not lost because of anything else, and what hangs on it stays', async w => { const s = await w.canvas(), a = await s.land(draw(stem, 5, 5)); await s.land(draw(arch, 1, 1, a), ai); const was = await look(s); await s.land(undo(a)); unmoved(without(was, a), (await look(s)).strokes, 'the AI\'s note'); await s.close() })
  check('undoing the same version twice in a row is lost', async w => { const s = await w.canvas(), a = await s.land(draw(stem)); await s.land(undo(a)); await s.lose(undo(a)); const b = await s.land(draw(arch)), m = await s.land(move(b, 1, 1)); await s.land(undo(m)); await s.lose(undo(m)); await s.close() })
  check('only a version in its frame\'s history, and several can be undone from one frame', async w => { const s = await w.canvas(), old = await s.frame(), a = await s.land(draw(stem)), m = await s.land(move(a, 1, 1)); await s.lose(undo(m), { frame: old }); const frame = await s.frame(); await s.lose(undo(m), { frame: await s.frame({ of: ['human'] }) }, 'a frame without the canvas'); const u = await s.land(undo(m), { frame }); await s.lose(undo(u), { frame }); await s.land(undo(a), { frame }); await s.close() })
  check('putting something back onto what is gone is fine, and lost if it would be placed from itself', async w => {
    const s = await w.canvas(), b = await s.land(draw(arch, 40, 40)), a = await s.land(draw(stem, 1, 1, b)), was = await s.item(a), m = await s.land(move(a, 9, 9, center)), r = await s.land(remove(b), ai), u = await s.land(undo(m)); assert.deepEqual(await s.item(a), was); await s.land(undo(u)); await s.land(undo(r), ai); await s.land(move(b, 2, 2, a), ai); await s.lose(undo(m)); await s.close()
  })
})
