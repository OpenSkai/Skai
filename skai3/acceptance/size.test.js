'use strict'
// Situation 16, and "Wrong if what one stroke saves grows with the canvas or with history". Syncs and bytes, not the clock.
const { check, assert, stroke, erase, undo, record, shownBy } = require('./lib/harness.js')
const mark = i => ({ value: { points: [[i, 0.5], [1.25, 2]], color: '#000000', size: 2 } })

async function sizes(w, follows) {
  w.quiet = true; const s = w.open(), first = await s.look(); let n = 0, f = null
  const fill = async to => { while (n < to) { const all = []; while (n < to && all.length < 50) all.push(s.good(s.request('human', mark(1000 + n++), { on: first }), 40000)); const r = await Promise.all(all); assert.ok(r.every(x => x.state)) } }
  // Three strokes one after the other, each from the view that the one before gave rise to, or from one that is old.
  const three = async () => {
    const out = []; if (follows && !f) { f = await s.follow('human', 'canvas', { session: first.session }); await s.lands('human', mark(1000 + n++), { on: f.last }); await f.until(v => v.base === f.views[0].view) } else if (f) await f.upTo((await s.lands('human', mark(1000 + n++), { on: f.last })).state)
    for (let k = 0; k < 3; k++) { const st = await s.stats(), size = w.size(), r = await s.lands('human', mark(1000 + n++), { on: f ? f.last : first }); if (f) await f.upTo(r.state); const e = await s.stats(); assert.deepEqual([e.syncs - st.syncs, e.entries - st.entries], [1, 1], 'one sync'); out.push(w.size() - size) } return out
  }
  await fill(10); const few = await three(); await fill(2000); const many = await three(); record(w, 'bytes that a stroke saves', { strokes: [10, 2000], follows }, { few, many }); w.note(`${few} bytes on 10, ${many} on 2,000`)
  for (const i of [0, 1, 2]) assert.ok(Math.abs(many[i] / few[i] - 1) <= 0.1, `${few[i]} bytes on 10 strokes, ${many[i]} on 2,000`)
  // Erased and undone forty times over, history is longer and the canvas is not.
  const l = await s.look(); assert.ok(l.places.length >= 2000); if (f) assert.deepEqual(f.page.shown(), shownBy(l)); const [p, h] = l.places[0]; let was = w.size(); const e = await s.lands('human', erase([p], [h]), { on: l }), u = await s.lands('human', undo(e.act), { on: l }), one = w.size() - was; let last = u
  for (let i = 0; i < 40; i++) last = await s.lands('human', undo(last.act), { on: l }); was = w.size(); const e2 = await s.lands('human', undo(last.act), { on: l }); await s.lands('human', undo(e2.act), { on: l }); const two = w.size() - was; assert.ok(two <= one * 1.3, `${one} bytes for an erase and its undo, ${two} after forty more`); assert.ok(one < 20 * many[0]); await s.close(); void stroke
}
// size-follow.test.js is this same file, for a page that follows and keeps up.
const follows = process.env.SKAI3_SIZE === 'follows'
check(follows ? 'stroke-size-followed' : 'stroke-size', '16. A stroke saves as much, within a tenth, on 10 and on 2,000 strokes, with one sync. Wrong if what one stroke saves grows with the canvas or with history' + (follows ? ', also for a page that follows and keeps up' : ''), w => sizes(w, follows), { ms: 55000 })
