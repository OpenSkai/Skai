'use strict'
const { suite, check, fail, assert, short, canonical } = require('./lib/harness.js')
const { made, positions, strokes, unmoved, shift, at, stem, arch, dot } = require('./lib/paper.js')
const names = items => items.map(i => i.item)
const look = async s => { const items = await s.items(); return { items, strokes: await strokes(s, items) } }
const of = (view, ...items) => view.strokes.filter(m => items.includes(m.item))
const nowhere = 'h/' + '0'.repeat(64)
// Placed relative to each other: a <- b <- c, and d alone. a is large, which must not matter to b.
async function family(s) { const a = await s.place('word', { text: 'one' }, at(10, 20, 3)), b = await s.place('mark', { path: arch }, at(5, -7, 2, a)), c = await s.place('char', { letter: 'i' }, at(-4, 30, 0.5, b)), d = await s.place('mark', { path: dot }, at(100, 100)); return { a, b, c, d } }

suite('the canvas', () => {
  check('state is {items}, in placing order, each named by the revision that placed it', async w => {
    const s = await w.canvas(), f = await family(s), st = await s.state(); assert.deepEqual(Object.keys(st.state), ['items']); assert.deepEqual(names(st.state.items), [f.a, f.b, f.c, f.d]); assert.equal(st.handle, f.d)
    assert.deepEqual(st.state.items.map(({ item, thing, ...p }) => p), [at(10, 20, 3), at(5, -7, 2, f.a), at(-4, 30, 0.5, f.b), at(100, 100)]); positions(st.state.items); await s.close()
  })
  check('a place left out means the center, scale 1', async w => {
    const s = await w.canvas(), i = await s.item(await s.place('word', { text: 'hi' })); assert.deepEqual({ from: i.from, dx: i.dx, dy: i.dy, scale: i.scale }, at()); await s.close()
  })
  check('a revision says what came before it, is made from the thing placed and the input, and holds only the change', async w => {
    const s = await w.canvas(); let before = null; const sizes = []
    for (let n = 0; n < 24; n++) {
      const item = await s.place('char', { letter: 'h' }, at(n, 1)), h = await s.read(item), { thing } = await s.item(item), rest = h.definition.dependencies
      assert.ok(made(h, 'canvas'), short(h)); assert.equal(h.definition.previous, before, '"previous" is the revision before it, or null for the first'); assert.ok(!rest.includes(before), 'which is no longer among the dependencies')
      assert.equal(rest.length, 2, `the thing placed and the input, received ${short(h)}`); assert.equal(rest[0], thing); assert.equal((await s.read(rest[1])).definition.producer, 'input@1')
      assert.ok(!canonical(h.value).includes(thing), `the value does not repeat its dependencies: ${short(h)}`); sizes.push(canonical(h.value).length); before = item
    }
    assert.ok(Math.max(...sizes) - Math.min(...sizes) < 20, `the value is only the change, received sizes ${sizes}`); await s.close()
  })
  check('a change costs the same however much is on the canvas', async w => {
    const s = await w.canvas(), grow = []; for (let n = 0; n < 40; n++) { const b = w.size(); await s.place('char', { letter: 'h' }, at(10, 10)); await s.ask('flush', {}); grow.push(w.size() - b) }
    assert.ok(grow[39] < grow[9] * 1.2, `the 10th change wrote ${grow[9]} bytes, the 40th ${grow[39]}`); await s.close()
  })
  check('an unknown item, core, operation or bad place is refused and changes nothing', async w => {
    const s = await w.canvas(), a = await s.place('mark', { path: stem }, at(1, 1)), b = await s.place('mark', { path: stem }, at(2, 2)); await s.do('remove', { item: b }); const was = await s.state()
    const mark = place => ['place', { core: 'mark', args: { path: stem }, place }]
    for (const [op, args] of [['paint', {}], ['place', {}], ['place', { core: 'nope', args: {} }], ['place', { core: '../canvas', args: {} }], ['place', { core: 'constructor', args: {} }], ['place', { core: '__proto__', args: {} }], ['move', { item: nowhere, place: at() }], ['move', { item: b, place: at() }], ['move', { place: at() }], ['remove', { item: b }], ['remove', { item: nowhere }], ['remove', {}],
      mark(at(0, 0, 0)), mark(at(0, 0, -1)), mark(at(0, 0, 1, nowhere)), mark(at(0, 0, 1, b)), mark(at('1', 0)), mark(at(0, [])), ['move', { item: a, place: at(0, 0, 0) }], ['move', { item: a, place: at(0, 0, 1, b) }], ['move', { item: a, place: at('x', 0) }],
      ['place', { core: 'char', args: { letter: 'h' }, items: [a, b] }], ['place', { core: 'char', args: { letter: 'h' }, items: [nowhere] }]]) fail(await s.dispatch('c', op, args), `${op} ${short(args)}`)
    assert.deepEqual(await s.state(), was); await s.close()
  })
})

suite('what a change is made from', () => {
  // The change's dependencies, with its input replaced by "input". The value may not repeat any of them.
  const deps = async (s, change) => { const h = await s.read(change), out = []; for (const d of h.definition.dependencies) { out.push((await s.read(d)).definition.producer === 'input@1' ? 'input' : d); assert.ok(!canonical(h.value).includes(d), `the value repeats a dependency: ${short(h)}`) } return out }
  check('place: the thing, the input, then "from" if it is an item', async w => {
    const s = await w.canvas(), a = await s.place('word', { text: 'a' }, at()), b = await s.place('word', { text: 'b' }, at(1, 2, 1, a)); assert.deepEqual(await deps(s, a), [(await s.item(a)).thing, 'input']); assert.deepEqual(await deps(s, b), [(await s.item(b)).thing, 'input', a]); await s.close()
  })
  check('place with items: the thing, the input, then each combined item in order, then "from" if it is an item', async w => {
    const s = await w.canvas(), base = await s.place('mark', { path: dot }, at(5, 5)), a = await s.place('mark', { path: stem }, at(1, 1)), b = await s.place('mark', { path: arch }, at(1, 9)), c = await s.place('char', { letter: 'h' }, undefined, { items: [b, a] }); assert.deepEqual(await deps(s, c), [(await s.item(c)).thing, 'input', b, a])
    // Here "from" is not asked for: it is taken over from the first item. The spec does not say whether that counts.
    const d = await s.place('mark', { path: stem }, at(3, 3, 1, base)), e = await s.place('char', { letter: 'l' }, undefined, { items: [d] }), got = await deps(s, e), first = [(await s.item(e)).thing, 'input', d]; assert.ok([first, [...first, base]].some(x => short(x) === short(got)), `expected ${short(first)}, and perhaps ${base}, received ${short(got)}`); assert.equal((await s.item(e)).from, base); w.note(`a "from" taken over from the first combined item is ${got.length === 4 ? '' : 'not '}a dependency`); await s.close()
  })
  check('move: the item, the input, then "from" if it is an item', async w => {
    const s = await w.canvas(), a = await s.place('word', { text: 'a' }, at()), b = await s.place('word', { text: 'b' }, at()); assert.deepEqual(await deps(s, await s.do('move', { item: b, place: at(4, 4) })), [b, 'input']); assert.deepEqual(await deps(s, await s.do('move', { item: b, place: at(4, 4, 1, a) })), [b, 'input', a]); await s.close()
  })
  check('remove: the item, the input', async w => {
    const s = await w.canvas(), a = await s.place('word', { text: 'a' }, at()), b = await s.place('word', { text: 'b' }, at(1, 1, 1, a)); await s.place('word', { text: 'c' }, at(1, 1, 1, b)); assert.deepEqual(await deps(s, await s.do('remove', { item: b })), [b, 'input']); await s.close()
  })
})

suite('move', () => {
  check('anything placed from it goes along; everything else stays', async w => {
    const s = await w.canvas(), f = await family(s), was = await look(s); await s.do('move', { item: f.b, place: at(50, 60, 2, f.a) }); const now = await look(s)
    unmoved(shift(of(was, f.b, f.c), 45, 67), of(now, f.b, f.c), 'moved with it'); unmoved(of(was, f.a, f.d), of(now, f.a, f.d), 'the rest'); assert.deepEqual(names(now.items), names(was.items), 'an item keeps its name and order')
    assert.deepEqual(now.items.find(i => i.item === f.c), was.items.find(i => i.item === f.c), 'its place is relative, so it did not change'); await s.close()
  })
  check('scale applies to the inside of the thing only, not to what is placed from it', async w => {
    const s = await w.canvas(), f = await family(s), was = await look(s); await s.do('move', { item: f.a, place: at(10, 20, 9) }); const now = await look(s); unmoved(of(was, f.b, f.c, f.d), of(now, f.b, f.c, f.d), 'the others')
    const p = of(was, f.a)[0].points[0], q = of(now, f.a)[0].points[0]; assert.ok(Math.abs((q[0] - 10) - 3 * (p[0] - 10)) < 1e-6 && Math.abs((q[1] - 20) - 3 * (p[1] - 20)) < 1e-6, 'the inside grew three times'); await s.close()
  })
  check('a from that would form a loop is refused, directly or through others', async w => {
    const s = await w.canvas(), f = await family(s), was = await s.state(); for (const from of [f.a, f.b, f.c]) fail(await s.dispatch('c', 'move', { item: f.a, place: at(0, 0, 1, from) }), 'loop')
    assert.deepEqual(await s.state(), was); await s.do('move', { item: f.b, place: at(0, 0, 1, f.d) }); await s.do('move', { item: f.a, place: at(0, 0, 1, f.c) }); positions(await s.items()); await s.close()
  })
})

suite('nothing moves', () => {
  check('on remove: what was placed from it is attached to what it was placed from', async w => {
    const s = await w.canvas(), f = await family(s); let was = await look(s); await s.do('remove', { item: f.b }); let now = await look(s); unmoved(of(was, f.a, f.c, f.d), now.strokes, 'after removing the middle')
    assert.equal(now.items.find(i => i.item === f.c).from, f.a); was = now; await s.do('remove', { item: f.a }); now = await look(s); unmoved(of(was, f.c, f.d), now.strokes, 'after removing the first'); assert.equal(now.items.find(i => i.item === f.c).from, null); await s.close()
  })
  check('when marks become a char and chars a word, also when scaled or placed from one another', async w => {
    const s = await w.canvas(), root = await s.place('mark', { path: dot }, at(-50, 9)), a = await s.place('mark', { path: stem }, at(10, 20, 2, root)), b = await s.place('mark', { path: arch }, at(3, 4, 0.5, a)), c = await s.place('mark', { path: dot }, at(70, 1, 3)), d = await s.place('mark', { path: stem }, at(5, 6, 1, b))
    const was = await look(s), h = await s.place('char', { letter: 'h' }, undefined, { items: [a, b] }); let now = await look(s); unmoved(was.strokes, now.strokes, 'marks into a char'); assert.deepEqual(names(now.items), [root, c, d, h], 'the parts leave, the new item is last')
    const first = was.items.find(i => i.item === a), item = now.items.at(-1), p = positions(now.items).get(h), q = positions(was.items).get(a); assert.deepEqual([p.x, p.y], [q.x, q.y], `the new item takes the first one's place, received ${short([first, item])}`)
    const i = await s.place('char', { letter: 'i' }, undefined, { items: [c, d] }); now = await look(s); unmoved(was.strokes, now.strokes, 'a second char')
    await s.place('word', { text: 'ih' }, undefined, { items: [i, h] }); now = await look(s); unmoved(was.strokes, now.strokes, 'chars into a word'); assert.equal(now.items.length, 2); await s.close()
  })
  check('when the first one was placed from another one being combined, or from something that hangs on one', async w => {
    for (const through of [false, true]) {
      const s = await w.child().canvas(), b = await s.place('mark', { path: arch }, at(40, 50, 2)), x = await s.place('mark', { path: dot }, at(9, 9, 1, b)), a = await s.place('mark', { path: stem }, at(-3, 6, 1, through ? x : b)), y = await s.place('mark', { path: dot }, at(1, 2, 1, a)), was = await look(s)
      await s.place('char', { letter: 'n' }, undefined, { items: [a, b] }); const now = await look(s); unmoved(was.strokes, now.strokes, `placed ${through ? 'through a third' : 'directly'}`); assert.equal(now.items.length, 3); assert.ok(names(now.items).includes(y)); await s.close()
    }
  })
  check('when a later revision undoes a combination, the parts are back exactly', async w => {
    const s = await w.canvas(), a = await s.place('mark', { path: stem }, at(1, 2)), b = await s.place('mark', { path: arch }, at(1, 9, 2, a)), was = await s.state(); await s.place('char', { letter: 'h' }, undefined, { items: [b, a] }); await s.undo(); assert.deepEqual(await s.state(), was); await s.close()
  })
})

suite('random work', () => {
  // A small repeatable generator, so a failure can be run again.
  const dice = seed => () => (seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648
  check('over random operations each one moves only what it should, and the state is the same after a restart', { ms: 90000 }, async w => {
    await Promise.all([1, 2, 3].map(async seed => {
      const x = w.child(), next = dice(seed * 7919), pick = l => l[Math.floor(next() * l.length)], num = () => Math.round((next() * 200 - 100) * 4) / 4 + 0; let s = await x.canvas(), was = await look(s), handle = null; const history = [[null, was.items]]
      for (let n = 0; n < 70; n++) {
        const kinds = new Map(); for (const i of was.items) kinds.set(i.item, (await s.read(i.thing)).definition.producer.split('@')[0])
        const place = () => at(num(), num(), pick([0.5, 1, 1, 2]), was.items.length && next() < 0.6 ? pick(was.items).item : null), i = was.items.length && pick(was.items), roll = next(), by = pick(['human', 'ai']), why = `seed ${seed}, step ${n}`
        const group = pick(['mark', 'char']), parts = was.items.filter(i => kinds.get(i.item) === group).sort(() => next() - 0.5).slice(0, 1 + Math.floor(next() * 3)); let now
        if (roll < 0.45 || !i) {
          const [core, args] = pick([['mark', { path: pick([stem, arch, dot]) }], ['char', { letter: pick([...'hiAx']) }], ['word', { text: pick(['hi', 'ax', 'Hah']) }]]), p = place(); handle = await s.place(core, args, p, { by }); now = await look(s); unmoved(was.strokes, now.strokes.filter(m => m.item !== handle), `${why}: place`); const { item, thing, ...got } = now.items.at(-1); assert.deepEqual([item, got], [handle, p], why)
        } else if (roll < 0.6) {
          const p = place(), r = await s.dispatch('c', 'move', { item: i.item, place: p }, { by }), along = new Set([i.item]); for (let more = true; more;) { more = false; for (const j of was.items) if (along.has(j.from) && !along.has(j.item)) { along.add(j.item); more = true } }
          now = await look(s); if (along.has(p.from)) { fail(r, `${why}: a loop`); assert.deepEqual(now, was); continue } handle = r.value.handle; const a = positions(was.items).get(i.item), b = positions(now.items).get(i.item); along.delete(i.item)
          unmoved(of(was, ...along).length ? shift(of(was, ...along), b.x - a.x, b.y - a.y) : [], of(now, ...along), `${why}: goes along`); unmoved(was.strokes.filter(m => m.item !== i.item && !along.has(m.item)), now.strokes.filter(m => m.item !== i.item && !along.has(m.item)), `${why}: the rest`); const { item, thing, ...got } = now.items.find(j => j.item === i.item); assert.deepEqual(got, p, why)
        } else if (roll < 0.72) { handle = await s.do('remove', { item: i.item }, { by }); now = await look(s); unmoved(was.strokes.filter(m => m.item !== i.item), now.strokes, `${why}: remove`) }
        else if (roll < 0.88 && parts.length) { const text = 'hix'.slice(0, parts.length); handle = await s.place(group === 'mark' ? 'char' : 'word', group === 'mark' ? { letter: 'h' } : { text: (await Promise.all(parts.map(async p => (await s.read(p.thing)).value.letter))).join('') || text }, undefined, { by, items: names(parts) }); now = await look(s); unmoved(was.strokes, now.strokes, `${why}: combine ${parts.length}`); assert.equal(now.items.length, was.items.length - parts.length + 1); assert.equal(now.items.at(-1).item, handle) }
        else { history.pop(); handle = await s.undo({ by }); now = await look(s); assert.deepEqual([handle, now.items], history.at(-1), `${why}: undo`); was = now; continue }
        assert.equal((await s.state()).handle, handle, why); history.push([handle, now.items]); was = now
      }
      const live = await s.state(), people = [await s.observer(), await s.observer('ai')]; await s.crawl([live.handle, ...people.map(p => p.handle)]); await s.close()
      s = await x.canvas(); assert.deepEqual(await s.state(), live, `seed ${seed}: after a restart`); assert.deepEqual([await s.observer(), await s.observer('ai')], people)
      while (history.length > 1) { history.pop(); assert.deepEqual([await s.undo(), await s.items()], history.at(-1), `seed ${seed}: undoing after a restart`) } await s.close()
    }))
  })
})
