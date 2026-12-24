'use strict'
// Situation 16.
const { check, assert, stroke, nameOf } = require('./lib/harness.js')
check('stroke-size', '16. A stroke saves as much, within a tenth, on 10 and on 2,000 strokes, with one sync', async w => {
  const s = w.open(); let f = (await s.look()).state, n = 0
  const draw = i => ({ op: 'act', by: 'human', core: 'canvas', frame: f, made: { value: { points: [[i, 0.5], [1.25, 2]], color: '#000000', size: 2 } } })
  const fill = async to => { while (n < to) { const all = []; while (n < to && all.length < 50) all.push(s.good(draw(1000 + n++), 40000)); const r = await Promise.all(all); assert.ok(r.every(x => x.state)) } }
  // One stroke from a fresh look at everything, and one from what the last made.
  const one = async () => { f = (await s.look()).state; const out = []; for (let k = 0; k < 2; k++) { const st = await s.stats(), size = w.size(), r = await s.good(draw(1000 + n++)), e = await s.stats(); assert.deepEqual([e.syncs - st.syncs, e.entries - st.entries], [1, 1]); out.push(w.size() - size); f = r.frame } return out }
  await fill(10); const few = await one(); await fill(2000); const many = await one(); w.note(`${few} bytes on 10, ${many} on 2,000`)
  for (const i of [0, 1]) assert.ok(Math.abs(many[i] / few[i] - 1) <= 0.1, `${few[i]} bytes on 10 strokes, ${many[i]} on 2,000`)
  // An erase and an undo as well: history costs nothing.
  const l = await s.look(); assert.equal(l.places.length, 2002); const [p, h] = l.places[0], was = w.size(); const e = await s.lands('human', { value: { erase: [p] }, parts: [h] }, { frame: l.state }); await s.lands('human', { value: { undo: e.act } }, { frame: e.frame }); assert.ok(w.size() - was < 20 * many[0], `erase and undo took ${w.size() - was} bytes`)
  await s.close(); void stroke; void nameOf
}, { ms: 55000 })
