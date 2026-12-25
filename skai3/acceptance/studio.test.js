'use strict'
// Studio: situations 29, 30, 31, 38 and 39, and "Studio".
const { spawnSync } = require('node:child_process')
const { check, assert, stroke, erase, nameOf, sleep, within, shownBy, OP, BIN, short, until, fs, sameView, record, content } = require('./lib/harness.js')
// What the log says of each Studio, in order.
const life = a => a.studios.map(t => t.events), exits = a => a.studios.map(t => t.exit)

check('studio-works', 'Starting Studio is a started crossing. It is first told its session, actor and log, may do what stdin may but open, and says close', async w => {
  const s = await w.editors('human', 'ai').openStudio(), t = await s.studio(); assert.equal(t.greeting.actor, 'human'); const st = await t.stats(); assert.deepEqual(st.open, [+t.greeting.session.slice(1)], 'it is running'); assert.equal((await s.good({ op: 'open', by: 'ai' })).log, t.greeting.log)
  const f = await t.follow(), a = await t.lands('human', stroke(), { on: f.last }); await f.upTo(a.state); const b = await s.lands('ai', stroke(1)); await f.upTo(b.state); assert.equal(f.last.base, f.views[1].view); assert.deepEqual(f.page.shown(), shownBy(await t.look('human', 'canvas', { state: b.state })))
  await t.refuse({ op: 'open', by: 'human' }, 'only on stdin'); await t.refuse({ op: 'look', session: await s.session('ai'), core: 'canvas' }, 'a session of another connection'); await s.refuse({ op: 'look', session: t.greeting.session, core: 'canvas' }); await t.refuse(t.request('ai', stroke(), { on: await s.look('ai') }), 'Studio is for one actor'); await s.refuse({ op: 'close' }, 'only from Studio')
  await s.leave(t); const u = w.audit(); assert.deepEqual(life(u), [['disconnected', 'exit']]); assert.deepEqual(exits(u), [{ exit: 0 }]); assert.deepEqual(u.open, []); w.sound()
})
check('studio-actor', '-actor is who Studio is for. Studio is not told where the log is', async w => {
  const s = await w.openStudio({}, { actor: 'someone else' }), t = await s.studio(); assert.equal(t.greeting.actor, 'someone else'); await until(() => t.hello, 'the Studio to say hello'); assert.ok(!JSON.stringify([t.hello.argv, t.hello.env]).includes(w.log)); await t.lands('someone else', stroke()); await s.leave(t); assert.equal(w.audit().lives[0].actor, 'someone else')
})
check('studio-environment', 'Studio\'s environment is the supervisor\'s own, with SKAI_SUPERVISED=1 added, also when it is started again. Neither the worker nor a command is given it by the supervisor', async w => {
  const env = { ...process.env, SKAI_MARK: 'a mark = é' }; delete env.SKAI_SUPERVISED; w.use('heavy').grant(['human', 'env', ['/bin/sh', '-c', 'echo "${SKAI_SUPERVISED-none}"']])
  const s = await w.openStudio({}, { env })
  // Only names are written down of what differs: the rest is of whoever runs this. macOS itself adds the one that is left out.
  const look = async (t, nth) => { await until(() => t.hello, 'the Studio to say hello'); const got = { ...t.hello.env }; if (!('__CF_USER_TEXT_ENCODING' in env)) delete got.__CF_USER_TEXT_ENCODING; const out = { SKAI_SUPERVISED: got.SKAI_SUPERVISED ?? null, SKAI_MARK: got.SKAI_MARK ?? null, added: Object.keys(got).filter(k => !(k in env)), missing: Object.keys(env).filter(k => !(k in got)), changed: Object.keys(env).filter(k => k in got && got[k] !== env[k]) }; record(w, `the environment of Studio, start ${nth}`, { SKAI_MARK: env.SKAI_MARK }, out); assert.deepEqual(out, { SKAI_SUPERVISED: '1', SKAI_MARK: env.SKAI_MARK, added: ['SKAI_SUPERVISED'], missing: [], changed: [] }, `start ${nth}`) }
  const command = async (t, id) => { const r = await t.lands('human', { value: { send: id, to: 'env' } }, { core: 'outbox', id }), l = await t.look('human', 'outbox'), c = content(l, '#' + r.act); assert.deepEqual(c.value.answer, { exit: 0, output: 'none\n', stderr: '' }, 'a command is not given it') }
  const t = await s.studio(); await look(t, 1); await command(t, 'one'); t.order({ exit: 1 }); const u = await s.studio(1); await look(u, 2); await command(u, 'two')
  // The worker, where ps may be run and shows an environment: that of Studio is looked at first, to know that it does.
  const ps = pid => spawnSync('/bin/ps', ['-Eww', '-o', 'command=', '-p', String(pid)], { encoding: 'utf8' }).stdout ?? '', p = u.act('human', { value: { heavy: 'spin' } }, { core: 'heavy' }); await sleep(500); const kids = spawnSync('/usr/bin/pgrep', ['-P', String(s.child.pid)], { encoding: 'utf8' }).stdout.split('\n').filter(Boolean).map(Number).filter(k => k !== u.hello.pid), seen = ps(u.hello.pid).includes('SKAI_SUPERVISED=1')
  assert.equal(kids.length, 1, 'the worker'); if (seen) assert.ok(!ps(kids[0]).includes('SKAI_SUPERVISED'), 'the worker is not given it'); w.note(`the environment of the worker was ${seen ? '' : 'not '}looked at`); await p; u.order({ exit: 1 }); const v = await s.studio(2); await look(v, 3); await s.leave(v); w.sound()
})
check('studio-exit-1', '29. Studio exits with 1: it is started again with a new session, and gets a full look. The fourth time, the supervisor ends with 1', async w => {
  const s = await w.openStudio(), seen = []; let acts = 0
  for (let k = 0; k < 4; k++) { const t = await s.studio(k); seen.push(t.greeting.session); const f = await t.follow(); assert.equal(f.last.base, null); assert.equal(f.last.places.length, acts); await t.lands('human', stroke(k), { on: f.last }); acts++; t.order({ exit: 1 }) }
  const e = await within(s.exited, 10000); assert.deepEqual(e, { code: 1, signal: null }); assert.ok(s.stderr, 'it says so'); assert.equal(new Set(seen).size, 4); assert.equal(s.studios.length, 4); const a = w.audit(); assert.deepEqual(life(a), Array(4).fill(['disconnected', 'exit'])); assert.deepEqual(exits(a), Array(4).fill({ exit: 1 })); w.sound()
})
check('studio-exit-0', 'If it exits without having said close it is started again, also with 0. A signal is its exit too. Wrong if a signal is called an exit, or an exit is assumed', async w => {
  const s = await w.openStudio(), t = await s.studio(); t.order({ exit: 0 }); const u = await s.studio(1); u.order({ signal: 'SIGTERM' }); const v = await s.studio(2); await v.lands('human', stroke()); await s.leave(v); const a = w.audit(); assert.deepEqual(Object.keys(exits(a)[1]), ['signal']); assert.deepEqual([exits(a)[0], exits(a)[2]], [{ exit: 0 }, { exit: 0 }]); w.sound()
})
check('studio-close-1', 'If Studio said close, the supervisor ends with 0 if Studio exited with 0 and else with 1', async w => { const s = await w.openStudio(), t = await s.studio(); await s.leave(t, 3); assert.deepEqual(exits(w.audit()), [{ exit: 3 }]); assert.equal(s.studios.length, 1) })
check('studio-hangs-up', '30. Studio closes its pipes and stays: disconnected, terminate, then its exit, in this order', async w => {
  const s = await w.openStudio(), t = await s.studio(), at = Date.now(); await t.lands('human', stroke()); t.order({ hangup: true }); const u = await s.studio(1, 12000), took = Date.now() - at; assert.throws(() => process.kill(t.hello.pid, 0), { code: 'ESRCH' }, 'its exit is recorded, so it has to be gone'); await u.look(); await s.leave(u); const a = w.audit(); assert.deepEqual(life(a), [['disconnected', 'terminate', 'terminated', 'exit'], ['disconnected', 'exit']])
  assert.ok(took >= 1900, `killed after ${took} ms`); assert.deepEqual(Object.keys(exits(a)[0]), ['signal'], 'a signal that was sent is not called an exit; this one was observed'); const n = a.log.crossings.find(c => c.f === OP.terminate).n; assert.deepEqual(a.H(a.log.crossings.find(c => c.of === n).z).value, { signalled: true }); w.sound()
})
check('studio-close-and-stay', '38. Studio says close and stays: it is killed after two seconds, and the supervisor ends', async w => {
  const s = await w.openStudio(), t = await s.studio(); await t.lands('human', stroke()); const at = Date.now(), p = t.good({ op: 'close' }); await p; assert.ok(Date.now() - at < 1500, 'at once: it waits for nothing'); t.order({ stay: true }); const e = await within(s.exited, 10000), took = Date.now() - at; assert.deepEqual(e, { code: 1, signal: null }, 'its exit was not 0'); assert.ok(took >= 1900, `killed after ${took} ms`)
  const a = w.audit(), l = life(a)[0]; assert.equal(a.studios.length, 1); assert.ok(l.indexOf('terminate') >= 0 && l.indexOf('terminate') < l.indexOf('exit'), short(l)); assert.equal(l.filter(x => x === 'disconnected').length, 1); assert.deepEqual(Object.keys(exits(a)[0]), ['signal']); w.sound()
})
check('studio-unrun', '39. Studio cannot be run: the supervisor ends with 1 at once, and the log says unrun', async w => {
  const at = Date.now(), s = w.open({ studio: [w.dir + '/no-such-studio', 'x'] }), e = await within(s.exited, 8000); assert.deepEqual(e, { code: 1, signal: null }); assert.ok(Date.now() - at < 5000); assert.ok(s.stderr); const a = w.audit(); assert.equal(a.studios.length, 1); assert.equal(typeof a.studios[0].exit.unrun, 'string'); assert.deepEqual(life(a), [['exit']]); w.sound()
})
check('studio-stdin-closed', 'With -studio, stdin is a connection like before, and closing it ends nothing', async w => {
  const s = await w.openStudio(), t = await s.studio(); await s.lands('ai', stroke()); s.closedAt = w.size(); s.child.stdin.end(); await sleep(600); assert.equal(s.exit, null); await t.lands('human', stroke(1)); await s.leave(t); assert.equal(w.audit().actions.length, 2)
})
check('studio-command-waits', 'Commands still running are waited for when Studio has said close', async w => {
  const j = w.job('human'); j.hold(); const s = await w.openStudio(), t = await s.studio(); t.send(t.request('human', { value: { send: 1, to: 'job' } }, { on: await t.look('human', 'outbox'), id: 'long' })).catch(() => {}); await j.started(); await t.good({ op: 'close' }); t.order({ exit: 0 }); await sleep(700); assert.equal(s.exit, null, 'still waiting'); j.go()
  assert.deepEqual(await within(s.exited, 8000), { code: 0, signal: null }); const a = w.audit(); assert.ok(a.answers.get('long').state); assert.deepEqual(a.open, []); w.sound()
})
check('studio-stops-reading', '31. Studio stops reading. An AI\'s acts on stdin are answered as fast as before', async w => {
  const s = await w.editors('human', 'ai').openStudio(), t = await s.studio(); await s.session('ai'); const on = await s.look('ai'), timed = async k => { const l = []; for (let i = 0; i < 20; i++) { const at = Date.now(); await s.lands('ai', stroke(k + i), { on }); l.push(Date.now() - at) } return l.sort((a, b) => a - b)[10] }
  const f = await t.follow(); void f; const before = await timed(0); let end; for (let k = 0; k < 4; k++) end = (await Promise.all(Array.from({ length: 50 }, (_, i) => s.good(s.request('ai', stroke(100 + k * 50 + i), { on }))))).at(-1); await f.upTo(end.state); await sleep(100)
  t.order({ pause: true }); await sleep(50); const first = w.audit().views.size, session = t.greeting.session, looks = Array.from({ length: 300 }, () => t.send({ op: 'look', session, core: 'canvas' }, 40000)); await sleep(1500)
  const during = await timed(300), taken = w.audit().views.size - first; w.note(`half of the acts took ${before} ms before, ${during} ms during; ${taken} looks were taken`); assert.ok(during <= before * 4 + 100, `${during} ms, ${before} ms before`)
  // 64 answers wait, and a few are in the pipes.
  assert.ok(taken < 150, `no more is taken from it: ${taken} of 300`); t.order({ pause: false }); const got = await Promise.all(looks); assert.ok(got.every(r => r.view), 'until it reads, and none is busy: none waits for a command'); await t.lands('human', stroke()); await s.leave(t)
}, { ms: 50000 })
check('studio-not-read', 'Someone who does not read what they are told holds up nobody else: at most 64 answers wait for them, then no more is taken from them until they read', async w => {
  w.quiet = true; const s = await w.editors('human', 'ai').openStudio(), t = await s.studio(), on = await s.look('ai'); for (let k = 0; k < 6; k++) await Promise.all(Array.from({ length: 50 }, (_, i) => s.good(s.request('ai', stroke(k * 50 + i), { on }))))
  t.order({ pause: true }); await sleep(50); const session = t.greeting.session; for (let i = 0; i < 300; i++) t.send({ op: 'look', session, core: 'canvas' }, 60000).catch(() => {}); await sleep(1000)
  // 30 MB from it: 64 answers may wait, and the rest stays with it.
  t.order({ bulk: { lines: 300, bytes: 100000 } }); const left = async () => { delete t.left; t.order({ left: true }); await until(() => 'left' in t, 'what is left with Studio'); return t.left }
  // Until it does not get less for two seconds.
  await sleep(1000); for (let was = Infinity, now = await left(); now < was && now > 15e6;) { was = now; await sleep(2000); now = await left() } record(w, 'bytes left with a Studio that does not read', { lines: 300, bytes: 100000 }, t.left); w.note(`${t.left} of 30 MB left with it`); assert.ok(t.left > 15e6, `${t.left} bytes left with it`); await s.lands('ai', stroke(999), { on }); await s.kill()
}, { ms: 40000 })
check('studio-supervisor-dies', 'When the supervisor dies its pipes end, and the crossing that started Studio stays open forever', async w => {
  const s = await w.openStudio({ stay: true }), t = await s.studio(); await t.lands('human', stroke()); w.keepCommands = true; process.kill(s.child.pid, 'SIGKILL'); await until(() => t.eof, 'the pipe of Studio to end'); t.order({ exit: 0 }); await s.exited; w.keepCommands = false
  const r = await w.openStudio(), u = await r.studio(), l = await u.look(); assert.equal(l.places.length, 1); assert.equal(l.base, null); assert.deepEqual((await u.stats()).open, [+t.greeting.session.slice(1), +u.greeting.session.slice(1)]); assert.equal(u.greeting.log, t.greeting.log); await r.leave(u); const a = w.audit(); assert.deepEqual(a.open, [+t.greeting.session.slice(1)]); assert.deepEqual(w.sound().open, a.open)
})
check('studio-sends-again', '33. A Studio is gone with an act that was not answered. The next one sends it again as it was: the same answer, nothing twice', async w => {
  const s = await w.openStudio(), t = await s.studio(), on = await t.look(), q = t.request('human', stroke(), { on, id: 'kept' }), was = w.size(); t.send(q).catch(() => {}); await until(() => w.size() > was, 'the act to be written'); t.order({ exit: 1 }); const u = await s.studio(1), l = await u.look(); assert.equal(l.places.length, 1); const r = await u.good(q); assert.equal(r.state, l.state); await u.refuse({ ...q, session: u.greeting.session }); await u.lands('human', erase([l.places[0][0]], [nameOf(stroke())]), { on: l }); await s.leave(u); w.sound()
})
void BIN; void fs; void sameView
