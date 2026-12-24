'use strict'
const { suite, check, fail, assert, short, uuid, canonical } = require('./lib/harness.js')
const { made, goodPlace, marksIn, at, stem, arch, dot } = require('./lib/paper.js')
const thing = async (s, core, args, more) => (await s.item(await s.place(core, args, more?.items ? undefined : at(), more))).thing
const make = async (s, core, args) => s.read(await thing(s, core, args))
const box = marks => { const p = marks.flatMap(m => m.points); return { left: Math.min(...p.map(q => q[0])), right: Math.max(...p.map(q => q[0])) } }

suite('marks', () => {
  check('a mark drawn by hand has the value {path} and is made from the input', async w => {
    const s = await w.canvas(), id = uuid(), h = await s.read(await thing(s, 'mark', { path: arch }, { id }))
    assert.ok(made(h, 'mark'), short(h)); assert.deepEqual(h.value, { path: arch })
    assert.equal(h.definition.dependencies.length, 1, short(h))
    const input = await s.read(h.definition.dependencies[0]); assert.equal(input.definition.producer, 'input@1'); assert.equal(input.value.id, id)
    await s.close()
  })
  check('the first point is always [0,0]: a path given elsewhere is shifted', async w => {
    const s = await w.canvas()
    assert.deepEqual((await make(s, 'mark', { path: [[10, 20], [14, 26], [8, 20.5]] })).value, { path: [[0, 0], [4, 6], [-2, 0.5]] }); await s.close()
  })
  check('a path given elsewhere, without a place, is put where it was drawn', async w => {
    const s = await w.canvas(), i = await s.item(await s.place('mark', { path: [[10, 20], [14, 26]] }))
    assert.deepEqual([i.from, i.dx, i.dy, i.scale], [null, 10, 20, 1], `the canvas puts the mark where it was drawn, received ${short(i)}`); await s.close()
  })
  check('one point is a dot', async w => {
    const s = await w.canvas(); assert.deepEqual((await make(s, 'mark', { path: dot })).value, { path: dot }); assert.deepEqual((await make(s, 'mark', { path: [[3, 4]] })).value, { path: dot }); await s.close()
  })
  check('a mark has at least one point, all finite numbers', async w => {
    const s = await w.canvas()
    for (const path of [[], undefined, null, 'M0 0', [[0, 0], [1]], [[0, 0], ['1', 2]], [[0, 0], [null, 2]], [[0, 0], null]]) fail(await s.dispatch('c', 'place', { core: 'mark', args: { path }, place: at() }), `path ${short(path)}`)
    const id = uuid(); s.sent.set(id, 'dispatch'); const p = s.next(id)
    s.raw(`{"id":"${id}","op":"dispatch","args":{"target":"c","op":"place","args":{"core":"mark","args":{"path":[[0,0],[1e999,0]]}}}}`)
    fail(await p, 'a point at infinity'); assert.deepEqual(await s.items(), []); await s.close()
  })
  check('neither brush, color nor size appears in what is made', async w => {
    const s = await w.canvas(), item = await s.place('mark', { path: stem, color: '#ca4244', size: 9, brush: 'ink' }, at())
    const all = [await s.read((await s.item(item)).thing), await s.read(item), await s.state()]
    assert.ok(!/color|#ca4244|size|brush|conversation/.test(JSON.stringify(all)), short(all)); await s.close()
  })
})

suite('chars', () => {
  check('a typed char has the value {letter, at}, one place for each of its marks, which are made from nothing', async w => {
    const s = await w.canvas()
    for (const letter of ['h', 'i', 'A', '?', '7']) {
      const h = await make(s, 'char', { letter }); assert.ok(made(h, 'char'), short(h)); assert.deepEqual(Object.keys(h.value).sort(), ['at', 'letter']); assert.equal(h.value.letter, letter)
      assert.ok(h.definition.dependencies.length > 0); assert.equal(h.value.at.length, h.definition.dependencies.length); h.value.at.forEach(p => goodPlace(p, true))
      for (const d of h.definition.dependencies) { const m = await s.read(d); assert.ok(made(m, 'mark'), short(m)); assert.deepEqual(m.definition.dependencies, [], 'a mark of an alphabet is made from nothing'); assert.deepEqual(m.value.path[0], [0, 0]) }
    }
    assert.ok((await make(s, 'char', { letter: 'i' })).definition.dependencies.length >= 2, 'the pen lifts between the stem of an i and its dot'); await s.close()
  })
  check('letters the alphabet does not have, and anything but one letter, are refused', async w => {
    const s = await w.canvas(); for (const letter of ['日', '🎨', '', 'ab', ' ', '\n', undefined, null, 7, ['h']]) fail(await s.dispatch('c', 'place', { core: 'char', args: { letter }, place: at() }), `letter ${short(letter)}`)
    assert.deepEqual(await s.items(), []); await s.close()
  })
  check('a char with parts is made from those marks, even a letter the alphabet does not have', async w => {
    const s = await w.canvas()
    for (const letter of ['h', '日']) {
      const a = await s.place('mark', { path: stem }, at(5, 5)), b = await s.place('mark', { path: arch }, at(5, 13)), marks = [(await s.item(a)).thing, (await s.item(b)).thing]
      const h = await s.read(await thing(s, 'char', { letter }, { items: [a, b] })); assert.ok(made(h, 'char')); assert.deepEqual(h.definition.dependencies, marks, 'its marks, in the order given'); assert.equal(h.value.letter, letter)
      assert.deepEqual(h.value.at, [{ dx: 0, dy: 0, scale: 1 }, { dx: 0, dy: 8, scale: 1 }], 'where each sat, measured from the first')
    }
    await s.close()
  })
})

suite('words', () => {
  check('a typed word has the value {text, at}, one place for each of its chars', async w => {
    const s = await w.canvas()
    for (const text of ['hello', 'a', 'Go!']) {
      const h = await make(s, 'word', { text }); assert.ok(made(h, 'word'), short(h)); assert.deepEqual(Object.keys(h.value).sort(), ['at', 'text']); assert.equal(h.value.text, text)
      assert.equal(h.value.at.length, text.length); h.value.at.forEach(p => goodPlace(p, true)); const letters = []; for (const d of h.definition.dependencies) letters.push((await s.read(d)).value.letter); assert.equal(letters.join(''), text)
    }
    await s.close()
  })
  check('its chars sit side by side without overlapping', async w => {
    const s = await w.canvas()
    for (const text of ['hello', 'jfWgiQl', 'WWMm', 'ijij.!', 'g_y-J']) {
      const h = await make(s, 'word', { text }); let edge = -Infinity
      for (const [i, d] of h.definition.dependencies.entries()) { const p = h.value.at[i], b = box(await marksIn(s, d)); assert.ok(p.dx + p.scale * b.left >= edge - 1e-9, `"${text}": letter ${i + 1} starts at ${p.dx + p.scale * b.left}, the one before ends at ${edge}`); edge = p.dx + p.scale * b.right }
    }
    await s.close()
  })
  check('whitespace, no letters, or a letter the alphabet does not have is refused', async w => {
    const s = await w.canvas(); for (const text of ['', ' ', 'a b', 'a\tb', 'ab\n', 'a\u00a0b', '\u3000', 'h日', undefined, 12]) fail(await s.dispatch('c', 'place', { core: 'word', args: { text }, place: at() }), `text ${short(text)}`)
    assert.deepEqual(await s.items(), []); await s.close()
  })
  check('a word with parts is made from those chars, typed or drawn', async w => {
    const s = await w.canvas(), a = await s.place('mark', { path: stem }, at(0, 0)), h = await s.place('char', { letter: 'l' }, undefined, { items: [a] }), i = await s.place('char', { letter: 'i' }, at(12, 1)), chars = [(await s.item(h)).thing, (await s.item(i)).thing]
    const word = await s.read(await thing(s, 'word', { text: 'li' }, { items: [h, i] })); assert.deepEqual(word.definition.dependencies, chars); assert.equal(word.value.text, 'li'); assert.deepEqual(word.value.at, [{ dx: 0, dy: 0, scale: 1 }, { dx: 12, dy: 1, scale: 1 }]); await s.close()
  })
})

suite('the same thing made twice', () => {
  check('a typed h exists once: alone, in any word, for any observer, and after a restart', async w => {
    let s = await w.canvas(); const h = await thing(s, 'char', { letter: 'h' }), hi = await make(s, 'word', { text: 'hi' }), oh = await make(s, 'word', { text: 'ohh' })
    assert.equal(hi.definition.dependencies[0], h); assert.deepEqual(oh.definition.dependencies.slice(1), [h, h], 'repeats are listed'); assert.equal(await thing(s, 'char', { letter: 'h' }, { by: 'ai' }), h); await s.close()
    s = await w.canvas(); assert.equal(await thing(s, 'char', { letter: 'h' }), h); assert.equal(await thing(s, 'word', { text: 'hi' }), hi.handle); await s.close()
    const other = await w.child().canvas(); assert.equal(await thing(other, 'word', { text: 'hi' }), hi.handle, 'also in another journal'); await other.close()
  })
  check('one thing placed twice is two items', async w => {
    const s = await w.canvas(), a = await s.place('word', { text: 'hi' }, at(1, 2)), b = await s.place('word', { text: 'hi' }, at(30, 4, 2)); assert.notEqual(a, b)
    const items = await s.items(); assert.deepEqual(items, [{ item: a, thing: items[0].thing, from: null, dx: 1, dy: 2, scale: 1 }, { item: b, thing: items[0].thing, from: null, dx: 30, dy: 4, scale: 2 }]); await s.close()
  })
  check('two identical gestures are two inputs, and so two marks', async w => {
    const s = await w.canvas(), a = await make(s, 'mark', { path: stem }), b = await make(s, 'mark', { path: stem }); assert.deepEqual(a.value, b.value); assert.notEqual(a.handle, b.handle); await s.close()
  })
  check('a handle already recorded is not written again, also after a restart', async w => {
    const grow = async s => { const before = w.size(); await s.place('word', { text: 'abcdefghkm' }, at()); await s.ask('flush', {}); return w.size() - before }
    let s = await w.canvas(); await s.place('mark', { path: dot }, at()); await s.ask('flush', {}); const first = await grow(s), second = await grow(s); await s.close(); s = await w.canvas(); const third = await grow(s); await s.close()
    assert.ok(first - second > 1000, `the letters should be written once: the journal grew by ${first}, then ${second} bytes`); assert.ok(first - third > 1000, `after a restart: grew by ${first}, then ${third} bytes`)
  })
})

suite('following a hand-drawn word back to its gestures', () => {
  check('from the word through its chars and marks to exactly the pen gestures that made it, also after a restart', async w => {
    let s = await w.canvas(); const drawn = [], letters = { h: [stem, arch], i: [stem, dot], t: [arch, stem] }, chars = []; let x = 0
    await s.place('mark', { path: arch }, at(500, 500)) // not part of the word
    for (const [letter, paths] of Object.entries(letters)) {
      const items = []; for (const [i, path] of paths.entries()) { const id = uuid(), by = i ? 'ai' : 'human', given = path.map(([a, b]) => [a + x, b + 40]); items.push(await s.place('mark', { path: given }, at(x, 40 + i), { id, by })); drawn.push({ id, given }) }
      await s.place('word', { text: 'typed' }, at(0, 200)); chars.push(await s.place('char', { letter }, undefined, { items })); x += 20
    }
    const word = await thing(s, 'word', { text: 'hit' }, { items: chars })
    const follow = async () => {
      const top = await s.read(word), found = []; assert.ok(made(top, 'word')); assert.equal(top.value.text, 'hit')
      for (const c of top.definition.dependencies) { const char = await s.read(c); assert.ok(made(char, 'char')); for (const m of char.definition.dependencies) { const mark = await s.read(m); assert.ok(made(mark, 'mark')); assert.equal(mark.definition.dependencies.length, 1); const g = await s.read(mark.definition.dependencies[0]); assert.equal(g.definition.producer, 'input@1'); found.push(g) } }
      assert.deepEqual(found.map(g => g.value.id), drawn.map(d => d.id), 'the gestures, in order')
      for (const [i, g] of found.entries()) { assert.deepEqual(Object.keys(g.value).sort(), ['args', 'id', 'op']); assert.ok(canonical(g.value.args).includes(canonical(drawn[i].given)), `the gesture keeps the path as it was drawn, received ${short(g)}`) }
    }
    await follow(); await s.close(); s = await w.canvas(); await follow(); await s.close()
  })
  check('a typed word leads to no gesture', async w => {
    const s = await w.canvas(), t = await thing(s, 'word', { text: 'hit' }); for (const h of (await s.crawl([t])).values()) assert.notEqual(h.definition.producer, 'input@1', short(h)); await s.close()
  })
})
