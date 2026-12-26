'use strict'
// The table "What survives", each row at every step it can happen.
const { check, assert, stroke, nameOf, everyStep, within, sleep, short, OP } = require('./lib/harness.js')
const { killed } = require('./lib/killed.js')

check('survives-act', 'What survives: before the entry of an act is synced, the act never was, and sending it again is the first time; after the sync, before the answer, the act is there, and the same request gets its answer', async w => {
  const hit = { never: 0, there: 0 }; for (const lose of [true, false]) await everyStep(k => killed(w, k, lose, { after: (v, y, open, x) => {
    if (!x.l) return; const { reopened: b } = x, n = b.actions.length; assert.equal(n, 1, 'one act, whenever it stopped'); assert.equal([...b.cores.get('canvas').places.keys()].length, 1)
    if (!x.there) { hit.never++; assert.ok(b.byN.get(y.act).n > x.left.crossings.length) } else if (!x.answered) { hit.there++; assert.ok(y.act <= x.left.crossings.length) }
  } })); assert.ok(hit.never && hit.there, short(hit)); w.note(short(hit))
})
check('survives-view', 'What survives: after a view is synced, before it is sent or installed, the log says prepared, and nothing more. A new session gets a full look. After a page installed it, before the report is written, the same', async w => {
  const hit = { unsent: 0, unreported: 0 }; await everyStep(k => killed(w, k, false, { follow: true, after: (v, y, open, x) => {
    for (const r of x.a.views.values()) if (!r.reported) { if (x.got.includes(r.n)) hit.unreported++; else hit.unsent++ }
  } })); assert.ok(hit.unsent && hit.unreported, short(hit)); w.note(short(hit))
})
check('survives-report', 'What survives: the report is lost, and an act that names the view brings it back', async w => {
  let s = w.open(); const f = await s.follow('human', 'canvas', { report: false }), a = await s.lands('ai', stroke()); void a; s.installed(f.last); await f.until(v => v.base); s.installed(f.last); await s.stats(); const on = f.last; await s.kill(); assert.ok(!w.audit().views.get(on.view).reported, 'it was waiting to be written, and is lost')
  s = w.open(); await s.session('human'); const l = await s.look(); assert.equal(l.base, null); const r = await s.lands('human', stroke(1), { on }); await s.close(); const b = w.audit(); assert.equal(b.views.get(on.view).reported, r.act); assert.equal(b.H(b.byN.get(r.act).scene).parts[0], on.state); w.sound()
})
check('survives-command', 'What survives: after a command was started, before its output is synced, it stays open forever, and nothing runs it again', async w => {
  let hit = 0; await everyStep(k => killed(w, k, true, { core: 'outbox', job: true, made: () => ({ value: { send: 1, to: 'job' } }), after: async (v, y, open, x) => {
    if (!x.stuck) return; hit++; for (let i = 0; i < 2; i++) { const s = v.open(); assert.deepEqual((await s.stats()).open, open); await s.close() } assert.deepEqual(v.sound().open, open)
  } })); assert.ok(hit); w.note(`${hit} left open`)
})
check('survives-terminate', 'What survives: after terminate is synced, whether it was signalled is unknown: it stays open, as does the Studio', async w => {
  let hit = 0, past = 0, k = 1
  const one = async k => {
    const v = w.child(`-crash-at ${k}`), s = await v.openStudio({}, { crashAt: k }), t = await s.studio().catch(() => null); if (t && !s.exit) t.order({ hangup: true })
    await within(Promise.race([s.exited, s.studio(1, 9000).catch(() => {})]), 9500); const second = s.studios.length > 1; await s.kill(); const a = v.audit(), n = a.log.crossings.find(c => c.f === OP.terminate)?.n
    if (n && a.open.includes(n)) { hit++; const r = v.open(); assert.deepEqual((await r.stats()).open, a.open); await r.lands('human', stroke()); await r.close(); assert.deepEqual(v.sound().open, a.open); assert.deepEqual(a.studios[0].events, ['disconnected', 'terminate']); w.keep = w.dir + '/kept'; require('node:fs').copyFileSync(v.log, w.keep) } else if (n) past++
    v.settle(); await v.destroy(); w.children.splice(w.children.indexOf(v), 1); return second
  }
  while (k < 200 && !(hit >= 2 && past)) { const l = await Promise.all([one(k), one(k + 1)]); if (l.every(Boolean)) break; k += 2 } assert.ok(hit, 'some kill fell between terminate and what came of it'); w.note(`${hit} left open, up to step ${k}`)
}, { ms: 55000 })
void nameOf; void sleep
