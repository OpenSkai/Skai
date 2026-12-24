'use strict'
const { suite, check, assert, short } = require('./lib/harness.js')
const { draw, word, copy, move, remove, undo, combine, stem, arch } = require('./lib/paper.js')

// Fills a canvas quickly: many acts in flight, all from one frame.
async function fill(s, n, from) {
  const frame = await s.frame(), all = []
  for (let i = 0; i < n; i += 50) for (const r of await Promise.all(Array.from({ length: Math.min(50, n - i) }, (_, k) => s.act(draw(stem, i + k, 1, from), { frame })))) { assert.equal(r.value.status, 'landed', short(r)); all.push(r.value.handle) }
  return all
}
// The bytes one act adds to the journal, its frame included.
async function bytes(s, w, output) {
  await s.ask('flush', {}); const a = w.size(); await s.ask('flush', {}); const idle = w.size() - a, was = w.size()
  const r = await s.act(output, { frame: await s.frame() }); assert.equal(r.value.status, 'landed', short(r)); await s.ask('flush', {}); return { bytes: w.size() - was - idle, handle: r.value.handle }
}
const within = (small, large, what) => assert.ok(Math.abs(large - small) <= small * 0.1, `${what}: ${small} bytes, then ${large}`)

suite('what an act saves', () => {
  check('8. a stroke on a canvas of 2,000 items adds no more to the journal than on one of 10, nor does any other act, give or take a tenth', { ms: 100000 }, async w => {
    const measure = async n => {
      const x = w.child(), s = await x.canvas(), items = await fill(s, n), out = {}; const one = async (k, o) => { const r = await bytes(s, x, o); out[k] = r.bytes; return r.handle }; assert.equal((await s.items()).length, n)
      await one('stroke', draw(arch, 11, 22)); await one('second stroke', draw(arch, 33, 44, items[3])); await one('typing', word('hello', 11, 22)); const m = await one('move', move(items[5], 44, 55)); await one('undo a move', undo(m)); await one('copy', copy(items[6], 44, 55)); const r = await one('remove', remove(items[7])); await one('undo a remove', undo(r)); await one('combine', combine('char', { letter: 'n' }, [items[1], items[2]])); const took = performance.now(); for (let i = 0; i < 10; i++) await s.act(draw(arch, i, 7), { frame: await s.frame() }); out.ms = (performance.now() - took) / 10; await s.close(); return out
    }, small = await measure(10), large = await measure(2000); w.note(`10 items: ${JSON.stringify(small)}; 2,000 items: ${JSON.stringify(large)}`); for (const k in small) if (k !== 'ms') within(small[k], large[k], k)
  })
  check('8. removing something that 300 others hang on, and undoing that, saves no more than if there were 3', async w => {
    const measure = async n => { const x = w.child(), s = await x.canvas(), base = await s.land(draw(stem, 5, 5)); await fill(s, n, base); const r = await bytes(s, x, remove(base)), back = await bytes(s, x, undo(r.handle)); assert.equal((await s.live()).length, n + 1); await s.close(); return [r.bytes, back.bytes] }
    const [a, b] = await measure(3), [c, d] = await measure(300); w.note(`remove ${a}, then ${c}; undo it ${b}, then ${d}`); within(a, c, 'remove'); within(b, d, 'undoing it')
  })
})
