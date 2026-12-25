'use strict'
// Commands and authority: situations 12, 14, 15 and 20, and outbox.
const { check, assert, stroke, places, content, hash, canonical, read, fs, sleep, within, short } = require('./lib/harness.js')
const send = (v, to = 'job') => ({ value: { send: v, to } }), box = { core: 'outbox' }, lab = { core: 'lab' }
const script = (...s) => ({ value: { script: s } }), ask = (a, req) => ({ ask: a, req })

check('command-once', '12. A command runs once. It gets the request\'s canonical JSON on stdin, and what came out is recorded', async w => {
  const j = w.job('human'), s = w.open(), v = { b: [1.0, 'é\u2028'], a: null }, on = await s.look('human', 'outbox'), st = await s.stats(), r = await s.lands('human', send(v), { on, id: 'one' }), e = await s.stats()
  assert.deepEqual(r.done, { sent: '*' }); assert.deepEqual([e.syncs - st.syncs, e.entries - st.entries], [2, 2]); assert.equal(j.runs(), 1); assert.equal(j.stdin(), canonical({ value: { value: v }.value, parts: [] }))
  const l = await s.look('ai', 'outbox'), answer = { exit: 0, output: { ok: [1, 2.5, 'é'] }, stderr: '' }; assert.deepEqual(content(l, '#' + r.act), { value: { sent: v, answer }, parts: [] }); assert.deepEqual(await s.act('human', send(v), { on, id: 'one' }), r); await s.close(); assert.equal(j.runs(), 1)
  // Wrong if a command runs before its request is synced: the request was in the log when it started.
  const then = read(j.logThen()), a = w.audit().byN.get(r.act); assert.equal(then.crossings.at(-1).n, a.commands[0].n); assert.ok(!('z' in then.crossings.at(-1))); w.sound()
})
check('command-retry-during', '12, 15. A retry during, after, and after a restart does not run it again. A slow command holds up nobody else\'s act', async w => {
  const j = w.job('human'); j.hold(); let s = w.open(); const on = await s.look('human', 'outbox'), o = { on, id: 'slow' }, p = [s.act('human', send(1), o)]; await j.started(); await sleep(50); assert.equal(await within(p[0], 0), null)
  // Answers come in order of arrival: the retry's first.
  const again = [s.act('human', send(1), o), s.act('human', send(1), o)], r1 = await p[0], r2 = await again[0], m = (await s.stats()).open; assert.equal(m.length, 1); assert.deepEqual(r1, { id: 'slow', act: r1.act, unresolved: m[0] }); assert.deepEqual(r2, r1)
  for (let i = 0; i < 5; i++) { await s.lands(i % 2 ? 'ai' : 'human', stroke(i)); assert.deepEqual((await s.look('ai', 'outbox')).places, []) }
  assert.equal(j.runs(), 1); assert.deepEqual((await s.stats()).open, m); j.go(); const last = await again[1]; assert.ok(last.state, JSON.stringify(last)); assert.deepEqual((await s.stats()).open, []); await s.refuse(s.request('human', send(2), o), 'the id with something else')
  assert.deepEqual(await s.act('human', send(1), o), last); await s.close(); s = w.open(); await s.session('human'); assert.deepEqual(await s.act('human', send(1), o), last); await s.close(); assert.equal(j.runs(), 1)
  const { log } = w.audit(), out = log.crossings.find(c => 'of' in c); assert.equal(out.of, m[0]); assert.ok(out.n > m[0] + 10, 'other acts are in between'); assert.equal(log.crossings[out.n].after, m[0], 'what follows names the started crossing')
})
check('slow-same-actor', '15. Two slow commands at once, of the same actor and core, end in either order', async w => {
  const a = w.job('human', 'a'), b = w.job('human', 'b'); a.hold(); b.hold(); const s = w.open(), on = await s.look('human', 'outbox'), p = s.act('human', send(1, 'a'), { on }), q = s.act('human', send(2, 'b'), { on }); await a.started(); await b.started(); assert.equal((await s.stats()).open.length, 2)
  b.go(); const y = await q; a.go(); const x = await p; assert.ok(x.act < y.act); assert.deepEqual((await s.look('human', 'outbox')).places.map(p => p[0]), ['#' + y.act, '#' + x.act]); await s.close(); w.sound()
})
check('command-close-waits', 'Without a Studio, closing stdin waits for running commands, then exits 0', async w => {
  const j = w.job('human'); j.hold(); const s = w.open(), p = s.act('human', send(1), box); await j.started(); const e = s.end(); await sleep(150); assert.equal(s.exit, null, 'still waiting'); j.go(); assert.deepEqual(await e, { code: 0, signal: null }); assert.ok((await p).state)
})
check('command-interrupted', 'A crossing about to be run, without an output, stays that way: it is in open, nothing runs it again, and nothing is put for it. Acting again is a new act', async w => {
  const j = w.job('human'); j.hold(); let s = w.open(); const on = await s.look('human', 'outbox'), o = { on, id: 'cut' }, p = s.act('human', send(1), o).catch(() => {}); await j.started(); await sleep(30); await s.kill(); await p; j.go()
  s = w.open(); await s.session('human'); const { open } = await s.stats(); assert.equal(open.length, 1); const r = await s.act('human', send(1), o); assert.deepEqual(r, { id: 'cut', act: r.act, unresolved: open[0] }); await sleep(100); assert.equal(j.runs(), 1); assert.equal((await s.look('human', 'outbox')).state, on.state)
  const n = await s.lands('human', send(1), { on, id: 'new' }); assert.equal(j.runs(), 2); await s.close(); s = w.open(); await s.session('human'); assert.deepEqual((await s.stats()).open, open); assert.deepEqual(await s.act('human', send(1), o), r); assert.deepEqual((await s.look('human', 'outbox')).places.map(p => p[0]), ['#' + n.act]); await s.close(); assert.equal(j.runs(), 2)
  assert.deepEqual(w.sound().open, open); const c = read(w.bytes()).crossings[open[0] - 1], ix = w.tool('index').lines(); assert.deepEqual(ix.find(x => x.f === c.f && x.x === c.x).observed.map(x => x.z === null), [true, false])
})
check('denied', '14. A command without a grant is not run, and the core is told', async w => {
  const j = w.job('human'), s = w.use('lab').open(), before = (await s.look('ai', 'outbox')).state; await s.refused('ai', send(1), box); assert.equal((await s.look('ai', 'outbox')).state, before); await s.refused('human', send(1, 'nothing'), box); await s.refused('human', send(1, 'look'), box)
  const q = await s.done('ai', script(ask('job', 1), { done: 1 }), lab); assert.equal(typeof q.done.seen[0].denied, 'string'); assert.equal(j.runs(), 0); await s.lands('human', send(1), box); assert.equal(j.runs(), 1); await s.close(); w.sound()
})
check('told-of-the-command', 'The core is told of the command and what came out of it, or of the denial, and not of having been granted', async w => {
  w.use('tell').grant(['human', 'yes', ['/bin/echo', '5']]); const s = w.open(), one = async a => (await s.done('human', { value: { ask: a } }, { core: 'tell' })).done, y = await one('yes'), n = await one('no'); assert.deepEqual(y[0], { command: ['/bin/echo', '5'], name: 'yes' }); assert.deepEqual(y.slice(1), [{ want: 'yes' }, { exit: 0, output: 5, stderr: '' }])
  assert.deepEqual(n[0], { supervisor: 'authority' }); assert.deepEqual(n[1], { actor: 'human', asked: 'no', ask: 1 }); assert.equal(typeof n[2].denied, 'string'); await s.close(); const a = w.audit(); assert.deepEqual(a.actions[0].crossings.map(c => Object.keys(a.H(c.f ?? c.z).value)[0]), ['actor', 'core', 'supervisor', 'command', 'exit', 'core']); w.sound()
})
check('command-outcomes', 'What came out: exit, output as JSON if stdout is JSON that a handle can hold, else text, and stderr; unrun if it could not be run or was killed', async w => {
  const sh = (n, t) => w.grant(['human', n, ['/bin/sh', '-c', t]])
  const want = { fails: { exit: 3, output: 'half', stderr: 'oh é\n' }, text: { exit: 0, output: 'not {json}\n', stderr: '' }, silent: { exit: 0, output: '', stderr: '' }, number: { exit: 0, output: 1.5, stderr: '' }, nul: { exit: 0, output: null, stderr: '' }, two: { exit: 0, output: '1 2\n', stderr: '' }, order: { exit: 0, output: { a: 1, b: [2] }, stderr: '' }, deaf: { exit: 0, output: 'x', stderr: '' }, big: { exit: 0, output: '1e400', stderr: '' }, odd: { exit: 0, output: '9007199254740993', stderr: '' }, half: { exit: 0, output: '"\\ud800"', stderr: '' } }
  sh('fails', 'printf half; echo "oh é" >&2; exit 3'); sh('text', 'echo "not {json}"'); sh('silent', 'cat >/dev/null'); sh('number', 'echo " 1.50 "'); sh('nul', 'echo null'); sh('two', 'echo 1 2'); sh('order', `printf '{"b":[2.0], "a":1}\n'`); sh('deaf', 'printf x'); sh('big', "printf '1e400'"); sh('odd', "printf '9007199254740993'"); sh('half', `printf '"\\\\ud800"'`)
  w.grant(['human', 'missing', [w.dir + '/no-such-program']]); sh('killed', 'kill -9 $$'); w.grant(['human', 'plain', ['/bin/echo', '$HOME', '*', '; ls']]); sh('bytes', `printf '\\377\\376'`)
  const s = w.open(), run = async (n, v = 1) => { const r = await s.lands('human', send(v, n), box); return content(await s.look('human', 'outbox'), '#' + r.act).value.answer }; for (const k in want) assert.deepEqual(await run(k), want[k], k)
  assert.deepEqual(await run('plain'), { exit: 0, output: '$HOME * ; ls\n', stderr: '' }, 'run directly, not by a shell'); await run('deaf', 'y'.repeat(300000)); for (const k of ['missing', 'killed']) { const a = await run(k); assert.deepEqual([Object.keys(a), typeof a.unrun], [['unrun'], 'string'], k) }
  const a = await run('bytes'); assert.ok('unrun' in a || typeof a.output === 'string'); w.note(`output that is not UTF-8 is recorded as ${JSON.stringify(a)}`); w.readings('output: JSON if stdout is JSON that a handle can hold, else text', { stdout: { base64: '//4=' } }, a, { 'text with U+FFFD': { exit: 0, output: '\ufffd\ufffd', stderr: '' }, 'it could not be run': { unrun: 'why' } }); await s.close(); w.sound()
})
check('bad-grants', 'A command cannot be called read, seen or change, and the same name twice for one actor is an error at the start', async w => {
  const starts = async (name, ...grants) => { const v = w.child(name).use('lab').grant(...grants), s = v.open(), r = await s.send({ op: 'open', by: 'human' }); if (r === null) { assert.notEqual((await s.end()).code, 0); assert.ok(s.stderr, 'it says why'); v.altered = true } return [v, s, r] }
  for (const name of ['read', 'seen', 'change']) {
    const [v, s, r] = await starts(name, ['human', name, ['/usr/bin/touch', w.dir + '/ran']]); if (r?.session) { const q = await s.done('human', script(ask('read', { read: ['p'] }), ask('seen', { seen: ['p'] }), ask('change', { change: 1 }), ask(name, 5), { done: 1 }), lab); assert.deepEqual(q.done.seen.slice(0, 3), [{ p: [null, 0] }, { p: [null, 0] }, null]); v.altered = true; await s.close() } else w.note(`a grant named ${name} is refused at the start`); assert.ok(!fs.existsSync(w.dir + '/ran'))
  }
  const [, , twice] = await starts('twice', ['human', 'x', ['/bin/echo']], ['human', 'x', ['/bin/cat']]); assert.equal(twice, null); const [, s, two] = await starts('two', ['human', 'x', ['/bin/echo']], ['ai', 'x', ['/bin/echo']], ['ai', 'y', ['/bin/echo']]); assert.ok(two.session, 'the same name for two actors'); await s.lands('ai', send(1, 'x'), box); await s.close()
})
check('put-after-command', '20. A core reads a place, runs a command, and puts there. Meanwhile somebody else put there: its put has failed, and says so', async w => {
  const j = w.job('human'); j.hold(); const s = w.use('lab').editors(['human', 'lab'], ['ai', 'lab']).open(), on = await s.look('human', 'lab'), p = s.act('human', script(ask('read', { read: ['p', 'q'] }), ask('job', 1), { put: { p: 0 }, parts: ['mine'], done: 1 }), { on }); await j.started()
  const t = await s.lands('ai', script({ put: { p: 0 }, parts: ['theirs'], done: 1 }), lab); j.go(); const r = await p; assert.equal(typeof r.failed, 'string', JSON.stringify(r)); assert.equal((await s.look('human', 'lab')).state, t.state); await s.close(); const a = w.audit().byN.get(r.act); assert.equal(a.crossings.at(-1).f, hash({ supervisor: 'put' })); w.sound()
})
check('put-after-command-lands', 'A core that wants to land anyway reads again; what was not read, or was put back exactly, does not matter; the same handle left by another act does', async w => {
  w.use('lab').editors(['human', 'lab'], ['ai', 'lab']); const read = ask('read', { read: ['p'] }), theirs = (s, v = 'theirs') => s.lands('ai', script({ put: { p: 0 }, parts: [v], done: 1 }), lab), mine = v => ({ put: { p: 0 }, parts: [v], done: 1 }), landed = v => (r, l) => { assert.ok(r.state, JSON.stringify(r)); assert.equal(content(l, 'p').value, v) }
  const one = async (name, first, then, meanwhile, ok) => { const j = w.job('human', name); j.hold(); const s = w.open(), on = await s.look('human', 'lab'), p = s.act('human', script(...first, ask(name, 1), ...then), { on }); await j.started(); await meanwhile(s); j.go(); const r = await p; ok(r, await s.look('human', 'lab')); await s.close() }
  await one('again', [read], [read, mine('1')], theirs, landed('1')); await one('unread', [ask('read', { read: ['other'] }), ask('seen', { seen: ['p'] })], [mine('2')], theirs, landed('2'))
  await one('back', [read], [mine('3')], async s => { const a = (await s.done('ai', script(read, { done: 1 }), lab)).done.seen[0].p[1]; await theirs(s); await s.lands('ai', script({ put: { p: [0, a] }, parts: ['2'], done: 1 }), lab) }, landed('3'))
  await one('same', [read], [mine('4')], async s => { await theirs(s); await theirs(s, '3') }, r => assert.equal(typeof r.failed, 'string', `the same handle left by another act: ${short(r)}`)); w.sound()
})
check('two-commands', 'An action with two commands has three entries, and its reads and state are those of each moment', async w => {
  const a = w.job('human', 'a', '1'), b = w.job('human', 'b', '{"z":2}'), s = w.use('lab').open(), on = await s.look('human', 'lab'), st = await s.stats(), R = ask('read', { read: ['p'] })
  const r = await s.act('human', script(R, ask('a', 'x'), R, ask('no', 1), ask('b', { y: 1 }), { put: { p: 0, '*': 0 }, parts: ['v'], done: 1 }), { on }); assert.ok(r.state, JSON.stringify(r)); const e = await s.stats(); assert.deepEqual([e.entries - st.entries, e.syncs - st.syncs, a.runs(), b.runs()], [3, 3, 1, 1])
  assert.deepEqual(r.done.seen.map((v, i) => i === 3 ? 'denied' in v : v), [{ p: [null, 0] }, { exit: 0, output: 1, stderr: '' }, { p: [null, 0] }, true, { exit: 0, output: { z: 2 }, stderr: '' }]); await s.close(); w.sound()
})
check('command-101st', 'The 101st ask of an action goes to authority whatever it asks: a command it names is not run', async w => {
  const j = w.job('human'), s = w.use('lab').open(), r = await s.act('human', { value: { quiet: true, script: [...Array(100).fill(ask('read', { read: ['p'] })), ask('job', 1), { done: 1 }] } }, lab); assert.equal(typeof r.failed, 'string'); assert.equal(j.runs(), 0); await s.close(); w.sound()
})
check('outbox', 'outbox puts what was sent and answered in *, and is refused if denied', async w => {
  w.grant(['human', 'bye', ['/bin/sh', '-c', 'exit 9']]); const s = w.open(), r = await s.lands('human', send({ deep: [null, true] }, 'bye'), box), l = await s.look('human', 'outbox'); assert.deepEqual(content(l, '#' + r.act).value, { sent: { deep: [null, true] }, answer: { exit: 9, output: '', stderr: '' } }); assert.equal(places(l).size, 1); await s.refused('human', send(1, 'none'), box); await s.close(); w.sound()
})
