'use strict'
// Situation 13: a kill at every step of a stroke, of an erase and of opening a cut log, and a kill from outside.
const { check, assert, stroke, erase, nameOf, everyStep, fs } = require('./lib/harness.js')
const { base, killed, filled } = require('./lib/killed.js')

for (const lose of [false, true]) {
  const how = lose ? 'losing what was not synced' : 'keeping all that was written', tag = lose ? '-lose' : '', every = 'every answered act is there, nothing is partly there, a retry gives the same answer. Wrong if an action is partly published, or something that was answered is not in the log'
  check('kill-stroke' + tag, `13. A kill at every step of a stroke on a new log, ${how}: ${every}`, async w => { const n = await everyStep(k => killed(w, k, lose, { after: filled(1) })); assert.ok(n >= 16, `only ${n} steps`); w.note(`${n} steps`) })
  check('kill-erase' + tag, `13. A kill at every step of an erase of what others drew, ${how}: ${every}`, async w => {
    const v = w.editors('human').child('seed'), seed = await base(v, async s => { for (let i = 0; i < 3; i++) await s.lands('ai', stroke(i)) })
    const n = await everyStep(k => killed(w, k, lose, { seed, made: l => erase(l.places.slice(0, 2).map(p => p[0]), l.places.slice(0, 2).map(p => p[1])), after: v => { const a = v.audit(); filled(a.actions.filter(x => x.by === 'ai').length - 2)(v) } })); w.note(`${n} steps`)
  })
}
check('kill-while-cutting', 'A kill at every step of opening a log with a torn last line, then opening again', async w => {
  const seed = await base(w, async s => { await s.lands('human', stroke()); await s.lands('human', stroke(1)) }), end = seed.lastIndexOf(10, seed.length - 2) + 1, torn = seed.subarray(0, end + 40)
  for (const lose of [false, true]) await everyStep(async k => {
    const v = w.child(`-crash-at ${k}${lose ? ' -lose-unsynced' : ''}`); fs.writeFileSync(v.log, torn); const s = v.open({ crashAt: k, lose }), o = await s.send({ op: 'open', by: 'human' }), l = o && await s.send({ op: 'look', session: o.session, core: 'canvas' }), e = await s.end(), gone = lose && v.bytes().at(-1) === 10 && !fs.existsSync(v.log + '.cut')
    const t = v.open(), x = await t.look(); assert.deepEqual(x.places.map(p => p[1]), [nameOf(stroke())]); await t.close(); const safe = lose && !o ? seed.lastIndexOf(10, end - 2) + 1 : end; assert.ok(v.bytes().subarray(0, safe).equals(seed.subarray(0, safe)))
    if (l) assert.equal(l.state, x.state); if (!gone) assert.ok(fs.readFileSync(v.log + '.cut').includes(seed.subarray(end, end + 40)), 'the cut line is kept'); v.settle(); await v.destroy(); w.children.splice(w.children.indexOf(v), 1); return e.code === 0 && !!l
  })
})
check('kill-nine', 'What was answered before a SIGKILL from outside is there, and the log can be opened again at once', async w => {
  const s = w.open(), on = await s.look(), all = Array.from({ length: 40 }, (_, i) => s.request('human', stroke(i), { on, id: 'k' + i })), p = all.map(q => s.send(q)); await p[9]; await s.kill(); const r = (await Promise.all(p)).filter(Boolean); assert.ok(r.length >= 10)
  const t = w.open(), l = await t.look(); assert.ok(l.places.length >= r.length); for (const x of r) assert.deepEqual(await t.good(all[+x.id.slice(1)]), x); await t.close(); w.sound()
})
