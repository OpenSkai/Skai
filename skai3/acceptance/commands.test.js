'use strict'
// Commands and authority: situations 12, 14, 15 and 20, and outbox.
const { check, assert, stroke, nameOf, places, content, hash, canonical, read, fs, until, sleep, verify, tool, index, within } = require('./lib/harness.js')
const send = (v, to = 'job') => ({ value: { send: v, to } }), box = { core: 'outbox' }
const script = (...s) => ({ value: { script: s } }), ask = (a, req) => ({ ask: a, req })
const answered = s => within(s, 0)

check('command-once', '12. A command runs once. It gets the request\'s canonical JSON, and what came out is recorded', async w => {
  const j = w.job('human'), s = w.open(), v = { b: [1.0, 'é\u2028'], a: null }, st0 = await s.stats(), f = (await s.look('human', 'outbox')).state, st = await s.stats()
  const r = await s.lands('human', send(v), { ...box, frame: f, id: 'one' }), e = await s.stats(); assert.deepEqual(r.done, { sent: '*' }); assert.equal(e.syncs - st.syncs, 2); assert.equal(e.entries - st.entries, 2); assert.equal(j.runs(), 1); void st0
  assert.equal(j.stdin(), canonical({ value: v, parts: [] }))
  const l = await s.look('ai', 'outbox'), answer = { exit: 0, output: { ok: [1, 2.5, 'é'] }, stderr: '' }; assert.deepEqual(content(l, '#' + r.act), { value: { sent: v, answer }, parts: [] })
  assert.deepEqual(await s.act('human', send(v), { ...box, frame: f, id: 'one' }), r); await s.close(); assert.equal(j.runs(), 1)
  // The request was in the log when it started.
  const then = read(j.logThen()), a = w.audit().byN.get(r.act); assert.equal(then.crossings.at(-1).n, a.commands[0].n); assert.ok(!('z' in then.crossings.at(-1))); assert.equal(verify(w.log).code, 0)
})
check('command-retry-during', '12, 15. A retry during, after and after a restart does not run it again. A slow command holds up nobody', async w => {
  const j = w.job('human'); j.hold(); let s = w.open(); const f = (await s.look('human', 'outbox')).state, o = { ...box, frame: f, id: 'slow' }
  const p = [s.act('human', send(1), o)]; await j.started(); await sleep(50); assert.equal(await answered(p[0]), null)
  // Answers come in order of arrival: the retry's first.
  const again = [s.act('human', send(1), o), s.act('human', send(1), o)], r1 = await p[0], r2 = await again[0], m = (await s.stats()).open; assert.equal(m.length, 1); assert.deepEqual(r1, { id: 'slow', act: r1.act, unresolved: m[0] }); assert.deepEqual(r2, r1)
  for (let i = 0; i < 5; i++) { await s.lands(i % 2 ? 'ai' : 'human', stroke(i)); assert.deepEqual((await s.look('ai', 'outbox')).places, []) }
  assert.equal(j.runs(), 1); assert.deepEqual((await s.stats()).open, m); j.go(); const last = await again[1]; assert.ok(last.state, JSON.stringify(last)); assert.deepEqual((await s.stats()).open, [])
  await s.refuse({ op: 'act', by: 'human', core: 'outbox', frame: f, id: 'slow', made: send(2) }, 'the id with something else')
  assert.deepEqual(await s.act('human', send(1), o), last); await s.close(); s = w.open(); assert.deepEqual(await s.act('human', send(1), o), last); await s.close(); assert.equal(j.runs(), 1)
  const { log } = w.audit(), out = log.crossings.find(c => 'of' in c); assert.equal(out.of, m[0]); assert.ok(out.n > m[0] + 10, 'other acts are in between'); assert.equal(log.crossings[out.n].after, m[0], 'what follows names the started crossing')
})
check('slow-same-actor', '15. Two slow commands at once, of the same actor and core, in either order', async w => {
  const a = w.job('human', 'a'), b = w.job('human', 'b'); a.hold(); b.hold(); const s = w.open(), f = (await s.look('human', 'outbox')).state
  const p = s.act('human', send(1, 'a'), { ...box, frame: f }), q = s.act('human', send(2, 'b'), { ...box, frame: f }); await a.started(); await b.started(); assert.equal((await s.stats()).open.length, 2)
  b.go(); const y = await q; a.go(); const x = await p; assert.ok(x.act < y.act); assert.deepEqual((await s.look('human', 'outbox')).places.map(p => p[0]), ['#' + y.act, '#' + x.act]); await s.close(); assert.equal(verify(w.log).code, 0)
})
check('command-close-waits', 'Closing stdin waits for running commands, then exits 0', async w => {
  const j = w.job('human'); j.hold(); const s = w.open(), p = s.act('human', send(1), box); await j.started(); const e = s.end(); await sleep(150); assert.equal(s.exit, null, 'still waiting'); j.go(); assert.deepEqual(await e, { code: 0, signal: null }); assert.ok((await p).state)
})
check('command-interrupted', 'A crossing without an output stays that way: it is in open, nothing runs it again, nothing is put. Acting again is a new act', async w => {
  const j = w.job('human'); j.hold(); let s = w.open(); const f = (await s.look('human', 'outbox')).state, o = { ...box, frame: f, id: 'cut' }; const p = s.act('human', send(1), o).catch(() => {}); await j.started(); await sleep(30); await s.kill(); await p; j.go()
  s = w.open(); const { open } = await s.stats(); assert.equal(open.length, 1); const r = await s.act('human', send(1), o); assert.deepEqual(r, { id: 'cut', act: r.act, unresolved: open[0] }); await sleep(100); assert.equal(j.runs(), 1); assert.equal((await s.look('human', 'outbox')).state, f)
  const n = await s.lands('human', send(1), { ...o, id: 'new' }); assert.equal(j.runs(), 2); await s.close(); s = w.open(); assert.deepEqual((await s.stats()).open, open); assert.deepEqual(await s.act('human', send(1), o), r); assert.deepEqual((await s.look('human', 'outbox')).places.map(p => p[0]), ['#' + n.act]); await s.close(); assert.equal(j.runs(), 2)
  const v = verify(w.log); assert.deepEqual([v.code, v.open], [0, open]); const c = read(w.bytes()).crossings[open[0] - 1], ix = tool('index', w.log).lines(); assert.deepEqual(ix.find(x => x.f === c.f && x.x === c.x).observed.map(x => x.z === null), [true, false]); void index
})
check('denied', '14. A command without a grant is not run, and the core is told', async w => {
  const j = w.job('human'); w.use('lab'); const s = w.open(), before = (await s.look('ai', 'outbox')).state
  const r = await s.refused('ai', send(1), box); assert.equal((await s.look('ai', 'outbox')).state, before); await s.refused('human', send(1, 'nothing'), box); await s.refused('human', send(1, 'look'), box)
  const q = await s.done('ai', script(ask('job', 1), { done: 1 }), { core: 'lab' }); assert.equal(typeof q.done.seen[0].denied, 'string'); assert.equal(j.runs(), 0); await s.lands('human', send(1), box); assert.equal(j.runs(), 1); await s.close(); void r
})
check('command-outcomes', 'What came out: exit, output as JSON if it is, else text, and stderr; unrun if it could not be run or was killed', async w => {
  const sh = (n, t) => w.grant(['human', n, ['/bin/sh', '-c', t]]), out = {}
  const want = { fails: { exit: 3, output: 'half', stderr: 'oh é\n' }, text: { exit: 0, output: 'not {json}\n', stderr: '' }, silent: { exit: 0, output: '', stderr: '' }, number: { exit: 0, output: 1.5, stderr: '' }, nul: { exit: 0, output: null, stderr: '' }, two: { exit: 0, output: '1 2\n', stderr: '' }, order: { exit: 0, output: { a: 1, b: [2] }, stderr: '' }, deaf: { exit: 0, output: 'x', stderr: '' } }
  sh('fails', 'printf half; echo "oh é" >&2; exit 3'); sh('text', 'echo "not {json}"'); sh('silent', 'cat >/dev/null'); sh('number', 'echo " 1.50 "'); sh('nul', 'echo null'); sh('two', 'echo 1 2'); sh('order', `printf '{"b":[2.0], "a":1}\n'`); sh('deaf', 'printf x')
  w.grant(['human', 'missing', [w.dir + '/no-such-program']]); sh('killed', 'kill -9 $$'); w.grant(['human', 'plain', ['/bin/echo', '$HOME', '*', '; ls']])
  const j = w.script('odd.sh', 'x'), strange = { big: "printf '1e400'", odd: "printf '9007199254740993'", half: `printf '"\\\\ud800"'`, bytes: `printf '\\377\\376'` }; void j; for (const k in strange) sh(k, strange[k])
  const s = w.open(), run = async (n, v = 1) => { const r = await s.lands('human', send(v, n), box); return content(await s.look('human', 'outbox'), '#' + r.act).value.answer }
  for (const k in want) assert.deepEqual(out[k] = await run(k), want[k], k)
  assert.deepEqual(await run('plain'), { exit: 0, output: '$HOME * ; ls\n', stderr: '' }, 'run directly, not by a shell')
  await run('deaf', 'y'.repeat(300000))
  for (const k of ['missing', 'killed']) { const a = await run(k); assert.deepEqual([Object.keys(a), typeof a.unrun], [['unrun'], 'string'], k) }
  // Output without a canonical form: the spec does not say. Never a number that was not said.
  for (const k in strange) { const a = await run(k); assert.ok('unrun' in a || typeof a.output === 'string', `${k}: ${JSON.stringify(a)}`); w.note(`output ${strange[k]} is recorded as ${JSON.stringify(a)}`) }
  await s.close(); assert.equal(verify(w.log).code, 0)
})
check('command-named-read', 'A command cannot be called read or change', async w => {
  for (const name of ['read', 'change']) {
    const v = w.child(); v.use('lab').grant(['human', name, ['/usr/bin/touch', v.dir + '/ran']]); const s = v.open(), r = await s.send({ op: 'look', by: 'human', core: 'lab' })
    if (r?.state) { const q = await s.done('human', script(ask('read', { read: ['p'] }), ask('change', { change: 1 }), { done: 1 }), { core: 'lab', frame: r.state }); assert.deepEqual(q.done.seen, [{ p: [null, 0] }, null]); await s.close(); w.keep = v.log } else { assert.notEqual((await s.end()).code, 0); v.altered = true; w.note(`a grant named ${name} is refused at the start`) }
    assert.ok(!fs.existsSync(v.dir + '/ran'))
  }
  if (!w.keep) { const s = w.open(); await s.look(); await s.close() }
})
check('put-after-command', '20. A core reads a place, runs a command, and puts there. Meanwhile somebody else put there: its put has failed, and says so', async w => {
  const j = w.job('human'); j.hold(); const s = w.use('lab').open(), o = { core: 'lab' }, f = (await s.look('human', 'lab')).state, rd = ask('read', { read: ['p', 'q'] })
  const p = s.act('human', script(rd, ask('job', 1), { put: { p: 0 }, parts: ['mine'], done: 1 }), { ...o, frame: f }); await j.started()
  const t = await s.lands('ai', script({ put: { p: 0 }, parts: ['theirs'], done: 1 }), o); j.go(); const r = await p; assert.equal(typeof r.failed, 'string', JSON.stringify(r))
  assert.equal((await s.look('human', 'lab')).state, t.state); await s.close(); const a = w.audit().byN.get(r.act); assert.equal(a.crossings.at(-1).f, hash({ supervisor: 'put' })); assert.equal(verify(w.log).code, 0)
})
check('put-after-command-lands', 'A core that wants to land anyway reads again; what was not read, or was put back exactly, does not matter', async w => {
  const s = w.use('lab').grant(['ai', 'x', ['/bin/echo']]).open.bind(w), one = async (name, first, then, ok) => {
    const j = w.job('human', name); j.hold(); const s = w.open(), o = { core: 'lab' }, f = (await s.look('human', 'lab')).state, p = s.act('human', script(...first, ask(name, 1), ...then), { ...o, frame: f }); await j.started()
    await ok.meanwhile(s, o); j.go(); const r = await p; ok.check(r, await s.look('human', 'lab')); await s.close(); return r
  }; void s
  const read = ask('read', { read: ['p'] }), theirs = (s, o, v = 'theirs') => s.lands('ai', script({ put: { p: 0 }, parts: [v], done: 1 }), o), mine = v => ({ put: { p: 0 }, parts: [v], done: 1 }), landed = v => (r, l) => { assert.ok(r.state, JSON.stringify(r)); assert.equal(content(l, 'p').value, v) }
  await one('again', [read], [read, mine('1')], { meanwhile: theirs, check: landed('1') }); await one('unread', [ask('read', { read: ['other'] })], [mine('2')], { meanwhile: theirs, check: landed('2') })
  const back = act => async (s, o) => { const l = await s.done('ai', script(read, { done: 1 }), o), a = l.done.seen[0].p[1]; await theirs(s, o); await s.lands('ai', script({ put: { p: [0, act ? 0 : a] }, parts: ['2'], done: 1 }), o) }
  await one('back', [read], [mine('3')], { meanwhile: back(false), check: landed('3') })
  // The same handle, left by another act. "No longer holds": see AMBIGUOUS.md.
  await one('same', [read], [mine('4')], { meanwhile: async (s, o) => { await theirs(s, o); await theirs(s, o, '3') }, check: r => w.note(`a place read before a command that holds the same handle left by another act: put ${r.state ? 'lands' : 'fails'}`) }); assert.equal(verify(w.log).code, 0)
})
check('two-commands', 'An action with two commands has three entries, and its reads and state are those of each moment', async w => {
  const a = w.job('human', 'a', '1'), b = w.job('human', 'b', '{"z":2}'), s = w.use('lab').open(), f = (await s.look('human', 'lab')).state, st = await s.stats(), R = ask('read', { read: ['p'] })
  const r = await s.act('human', script(R, ask('a', 'x'), R, ask('no', 1), ask('b', { y: 1 }), { put: { p: 0, '*': 0 }, parts: ['v'], done: 1 }), { core: 'lab', frame: f }); assert.ok(r.state, JSON.stringify(r)); const e = await s.stats()
  assert.deepEqual([e.entries - st.entries, e.syncs - st.syncs, a.runs(), b.runs()], [3, 3, 1, 1]); assert.deepEqual(r.done.seen.map((v, i) => i === 3 ? 'denied' in v : v), [{ p: [null, 0] }, { exit: 0, output: 1, stderr: '' }, { p: [null, 0] }, true, { exit: 0, output: { z: 2 }, stderr: '' }]); await s.close(); assert.equal(verify(w.log).code, 0)
})
check('command-101st', 'A 101st ask that names a command does not run it', async w => {
  const j = w.job('human'), s = w.use('lab').open(), r = await s.act('human', { value: { quiet: true, script: [...Array(100).fill(ask('read', { read: ['p'] })), ask('job', 1), { done: 1 }] } }, { core: 'lab' }); assert.equal(typeof r.failed, 'string'); assert.equal(j.runs(), 0); await s.close()
})
check('outbox-no-sense', 'outbox puts what was sent and answered in *, and is refused if denied', async w => {
  w.grant(['human', 'bye', ['/bin/sh', '-c', 'exit 9']]); const s = w.open(), r = await s.lands('human', send({ deep: [null, true] }, 'bye'), box), l = await s.look('human', 'outbox'); assert.deepEqual(content(l, '#' + r.act).value, { sent: { deep: [null, true] }, answer: { exit: 9, output: '', stderr: '' } }); await s.close()
})
void until; void nameOf; void places
