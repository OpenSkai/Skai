'use strict'
// Situation 13: a kill at every step, with and without losing what was not synced.
const { check, assert, stroke, nameOf, hash, read, audit, everyStep, verify, fs, sleep } = require('./lib/harness.js')
const base = async (w, f) => { const s = w.open(); await f(s); await s.close(); return w.bytes() }

// One world killed at step k. o: core, made(look), and what must be true of the log after.
async function killed(w, k, lose, { seed, core = 'canvas', made, by = 'human', job, after }) {
  const v = w.child(); if (seed) fs.writeFileSync(v.log, seed); const j = job && v.job(by), was = seed ? read(seed).entries.length : 0
  const s = v.open({ crashAt: k, lose }), l = await s.send({ op: 'look', by, core }), act = l && { op: 'act', by, core, frame: l.state, made: made(l), id: 'the-act' }, r = act && await s.send(act)
  const e = await s.end(); if (e.code !== 0) assert.ok(e.signal === 'SIGKILL' || e.code !== null, JSON.stringify(e))
  const bytes = v.size() ? v.bytes() : Buffer.alloc(0), left = read(bytes), a = audit({ ...left, torn: null }), ran = j ? j.runs() : 0
  // Before its own first sync it may take the last entry it found for unsynced: see AMBIGUOUS.md.
  assert.ok(left.entries.length >= (lose && !l ? was - 1 : was), 'nothing that was there is gone')
  if (lose) assert.equal(left.torn.length, 0, 'what was not synced was cut'); if (l) assert.ok(left.entries.length > was, 'an answered look is there'); if (r) assert.deepEqual({ id: act.id, ...a.answers.get(act.id) }, r, 'an answered act is there')
  assert.ok(ran <= 1); if (ran) assert.equal(a.actions.at(-1).id, 'the-act', 'a command that ran had its request in the log, synced')
  // Open again: the same state, and a retry gives the same answer, or is the first.
  const t = v.open(), x = await t.look(by, core), open = (await t.stats()).open; assert.deepEqual(open, a.open)
  if (left.torn.length) { assert.ok(fs.readFileSync(v.log + '.cut').includes(left.torn), 'the cut line was moved'); assert.ok(t.stderr, 'and reported') } else assert.ok(v.bytes().subarray(0, bytes.length).equals(bytes), 'what was there is untouched')
  const before = a.cores.get(core)?.now ?? hash({ state: core }); assert.equal(x.state, before, 'the state is what the log left')
  const again = act ?? { op: 'act', by, core, frame: x.state, made: made(x), id: 'the-act' }, y = await t.good(again), z = await t.good(again); assert.deepEqual(z, y)
  if (r) assert.deepEqual(y, r); else if (a.answers.has('the-act')) assert.deepEqual(y, { id: 'the-act', ...a.answers.get('the-act') })
  if (open.length) { assert.deepEqual(y, { id: 'the-act', act: y.act, unresolved: open[0] }); assert.equal((await t.look(by, core)).state, before) } else assert.ok(y.state, JSON.stringify(y))
  if (j) { await sleep(5); assert.equal(j.runs(), open.length ? ran : 1, 'once') }
  await t.close(); await after?.(v, y, open); v.settle(); if (open.length || !w.keep) { w.keep = w.dir + '/kept'; fs.copyFileSync(v.log, w.keep) }
  if (v.checked = k % 7 === 0) assert.equal(verify(v.log).code, 0)
  await v.destroy(); w.children.splice(w.children.indexOf(v), 1); return e.code === 0 && !!r
}
const count = n => (v) => { const a = v.audit(); assert.equal([...a.cores.get('canvas').places.values()].filter(p => p[0] !== null).length, n) }
for (const lose of [false, true]) {
  const how = lose ? 'losing what was not synced' : 'keeping all that was written', tag = lose ? '-lose' : ''
  check('kill-stroke' + tag, `13. A kill at every step of a stroke on a new log, ${how}`, async w => { const n = await everyStep(k => killed(w, k, lose, { made: () => stroke(), after: count(1) })); assert.ok(n >= 12, `only ${n} steps`); w.note(`${n} steps`) })
  check('kill-erase' + tag, `13. A kill at every step of an erase, ${how}`, async w => {
    const v = w.child(), seed = await base(v, async s => { for (let i = 0; i < 3; i++) await s.lands('ai', stroke(i)) })
    const n = await everyStep(k => killed(w, k, lose, { seed, made: l => ({ value: { erase: l.places.slice(0, 2).map(p => p[0]) }, parts: l.places.slice(0, 2).map(p => p[1]) }), after: v => { const a = v.audit(); count(a.actions.filter(x => x.by === 'ai').length - 2)(v) } })); w.note(`${n} steps`)
  })
  check('kill-command' + tag, `13, 6. A kill at every step of an act with a command, ${how}: run at most once, and only after its request was synced`, async w => {
    let opened = 0; const n = await everyStep(k => killed(w, k, lose, { core: 'outbox', job: true, made: () => ({ value: { send: 1, to: 'job' } }), after: (v, y, open) => { opened += open.length } })); assert.ok(opened > 0, 'some kill fell between the start and the output'); w.note(`${n} steps, ${opened} left open`)
  })
}
check('kill-while-cutting', 'A kill at every step of opening a log with a torn last line, then opening again', async w => {
  const seed = await base(w, async s => { await s.lands('human', stroke()); await s.lands('human', stroke(1)) }), end = seed.lastIndexOf(10, seed.length - 2) + 1, torn = seed.subarray(0, end + 40)
  for (const lose of [false, true]) await everyStep(async k => {
    const v = w.child(); fs.writeFileSync(v.log, torn); const s = v.open({ crashAt: k, lose }), l = await s.send({ op: 'look', by: 'human', core: 'canvas' }), e = await s.end(), gone = lose && v.bytes().at(-1) === 10 && !fs.existsSync(v.log + '.cut')
    const t = v.open(), x = await t.look(); assert.deepEqual(x.places.map(p => p[1]), [nameOf(stroke())]); await t.close(); const safe = lose && !l ? seed.lastIndexOf(10, end - 2) + 1 : end; assert.ok(v.bytes().subarray(0, safe).equals(seed.subarray(0, safe)))
    if (l) assert.equal(l.state, x.state); if (!gone) assert.ok(fs.readFileSync(v.log + '.cut').includes(seed.subarray(end, end + 40)), 'the cut line is kept'); v.settle(); await v.destroy(); return e.code === 0 && !!l
  })
})
check('kill-nine', 'What was answered before a SIGKILL from outside is there, and the log can be opened again at once', async w => {
  const s = w.open(), f = (await s.look()).state, p = []; for (let i = 0; i < 40; i++) p.push(s.send({ op: 'act', by: 'human', core: 'canvas', frame: f, made: stroke(i), id: 'k' + i })); await p[9]; await s.kill(); const r = (await Promise.all(p)).filter(Boolean); assert.ok(r.length >= 10)
  const t = w.open(), l = await t.look(); assert.ok(l.places.length >= r.length); for (const x of r) assert.deepEqual(await t.act('human', stroke(+x.id.slice(1)), { frame: f, id: x.id }), x); await t.close()
})
