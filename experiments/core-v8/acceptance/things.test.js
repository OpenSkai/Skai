'use strict'
const { suite, check, assert, short, canonical, nameOf, hash } = require('./lib/harness.js')
const { mark, place, draw, type, word, char, combine, isMark, marksIn, stem, arch, dot } = require('./lib/paper.js')
const make = async (s, output) => s.read((await s.item(await s.land(output))).thing)
const at = (...list) => list.map(([dx, dy]) => ({ dx, dy }))

suite('marks', () => {
  check('a mark is {path} with no parts, made by whoever draws it, and one point is a dot', async w => { const s = await w.canvas(); for (const path of [arch, dot]) assert.deepEqual(await make(s, draw(path)), { handle: hash({ path }), value: { path }, parts: [] }); await s.close() })
  check('a mark of 20,000 points is kept exactly', async w => { const path = Array.from({ length: 20000 }, (_, i) => [i * 0.25, i / 7]); let s = await w.canvas(); const a = await s.land(draw(path)); await s.close(); s = await w.canvas(); assert.deepEqual((await s.read((await s.item(a)).thing)).value, { path }); await s.close() })
})

suite('chars and words', () => {
  check('a typed char is {letter, at} made of marks, each starting at [0,0], with one place {dx, dy} for each', async w => {
    const s = await w.canvas(); for (const letter of ['h', 'i', 'A', '?', '7']) {
      const h = await make(s, char(letter)); assert.deepEqual(Object.keys(h.value).sort(), ['at', 'letter']); assert.equal(h.value.letter, letter); assert.ok(h.parts.length > 0); await marksIn(s, h.handle)
      for (const p of h.parts) { const m = await s.read(p); assert.ok(isMark(m), short(m)); assert.deepEqual(Object.keys(m.value), ['path']); assert.deepEqual([m.value.path[0], m.parts], [[0, 0], []]) }
    } assert.ok((await make(s, char('i'))).parts.length >= 2, 'the pen lifts between the stem of an i and its dot'); await s.close()
  })
  check('a typed word is {text, at} made of chars, which sit side by side without overlapping', async w => {
    const s = await w.canvas(); for (const text of ['hello', 'a', 'Go!', 'jfWgiQl', 'ijij.!']) {
      const h = await make(s, word(text)), letters = []; let edge = -Infinity; assert.deepEqual(Object.keys(h.value).sort(), ['at', 'text']); assert.equal(h.value.text, text)
      for (const [i, p] of h.parts.entries()) { letters.push((await s.read(p)).value.letter); const xs = (await marksIn(s, p)).flatMap(m => m.points.map(q => q[0] + h.value.at[i].dx)); assert.ok(Math.min(...xs) >= edge - 1e-9, `"${text}": letter ${i + 1} overlaps the one before`); edge = Math.max(...xs) } assert.equal(letters.join(''), text)
    } await s.close()
  })
  check('there is no scale anywhere', async w => { const s = await w.canvas(); await s.land(word('hello', 1, 1)); await s.land(combine('char', { letter: 'n' }, [await s.land(draw(stem)), await s.land(draw(arch))])); for (const v of (await s.crawl([await s.frame()])).values()) assert.ok(!/"scale"/.test(canonical(v)), short(v)); assert.ok(!/"scale"/.test(canonical(await s.state()))); await s.close() })
  check('letters the alphabet does not have, more than one letter, and whitespace are lost', async w => { const s = await w.canvas(); for (const letter of ['日', '', 'ab', ' ', undefined, null, 7, ['h']]) await s.miss(char(letter), {}, `letter ${short(letter)}`); for (const text of ['', ' ', 'a b', 'ab\n', '\u3000', 'h日', undefined, 12]) await s.miss(word(text), {}, `text ${short(text)}`); await s.close() })
  check('a char combined from drawn marks can be any letter, and a word is combined from chars typed or drawn', async w => {
    const s = await w.canvas(), a = await s.land(draw(stem, 5, 5)), b = await s.land(draw(arch, 5, 13)), c = await s.land(combine('char', { letter: '日' }, [a, b])), drawn = (await s.item(c)).thing; assert.deepEqual(await s.read(drawn), { handle: drawn, value: { letter: '日', at: at([0, 0], [0, 8]) }, parts: [stem, arch].map(p => nameOf(mark(p))) })
    const i = await s.land(char('i', 17, 6)), typed = (await s.item(i)).thing, v = await s.land(combine('word', { text: '日i' }, [c, i])); const h = await s.read((await s.item(v)).thing); assert.deepEqual([h.value, h.parts], [{ text: '日i', at: at([0, 0], [12, 1]) }, [drawn, typed]]); await s.close()
  })
  check('cores refuse parts they cannot read', async w => { const s = await w.canvas(), m = await s.land(draw(stem)), c = await s.land(char('h')), t = await s.land(word('hi')); for (const x of [combine('word', { text: 'l' }, [m]), combine('char', { letter: 'l' }, [c]), combine('char', { letter: 'l' }, [m, t]), combine('word', { text: 'hl' }, [c, m])]) await s.lose(x, {}, short(x.value)); await s.close() })
  check('a typed h exists once: alone, in any word, for any actor, and after a restart', async w => {
    let s = await w.canvas(); const h = (await make(s, char('h'))).handle, t = await make(s, word('hah')); assert.deepEqual([t.parts[0], t.parts[2]], [h, h]); assert.equal((await s.item(await s.land(char('h'), { by: 'ai' }))).thing, h); await s.close(); s = await w.canvas(); assert.equal((await make(s, char('h'))).handle, h); await s.close()
  })
})
