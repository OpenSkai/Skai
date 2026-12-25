'use strict'
// Limits and the worker: situation 28, long lines, busy, and "Wrong if a core stops anybody else for longer than its budget, or takes the supervisor down with it".
const { spawnSync } = require('node:child_process')
const { check, assert, stroke, sleep, within, fs, short, record } = require('./lib/harness.js')
const MiB4 = 4 * 1024 * 1024, heavy = { core: 'heavy' }, make = k => ({ value: { heavy: k } })
const childrenOf = pid => spawnSync('/usr/bin/pgrep', ['-P', String(pid)], { encoding: 'utf8' }).stdout.split('\n').filter(Boolean).map(Number)
const last = (a, r) => a.H(a.byN.get(r.act).crossings.at(-1).z).value

for (const [k, how] of Object.entries({ double: null, steps: null, spin: 'time', hold: 'memory', size: 'size', many: 'time' })) check('heavy-' + k, `28. ${{ double: 'A core that doubles a list 22 times', steps: 'One that uses all its steps many times over', spin: 'One that takes more than two seconds', hold: 'One that takes more than 256 MiB and keeps it', size: 'One that returns 5 MB', many: 'One that takes more than two seconds, added up over all its steps' }[k]}: it is stopped or fails, the log says which core and why, and the next stroke lands`, async w => {
  const s = w.use('heavy').open(), on = await s.look('human', 'heavy'), r = await s.fails('human', make(k), { on, ms: 12000 }); await s.lands('ai', stroke()); await s.lands('human', make('some'), { on }); assert.equal((await s.look('human', 'heavy')).places.length, 1); await s.close()
  const a = w.audit(), z = last(a, r), c = a.byN.get(r.act).crossings; assert.equal(a.H(c.at(-1).f).value.core, 'heavy'); assert.ok(z.failed); w.note(`${k}: ${short(z, 100)}`); if (how) assert.equal(z.stopped, how); if (k === 'many') assert.ok(c.length > 3, 'after some steps')
  const v = w.verify(); assert.deepEqual([v.differ, v.broken], [[], []]); assert.equal(v.stopped, a.stopped.length, 'stopped counts the outputs that say so')
})
check('worker-dies', 'When the worker ends, what it said of this step is thrown away: stopped is exit, and the next step gets a new worker', async w => {
  const s = w.use('heavy').open(), on = await s.look('human', 'heavy'), p = s.act('human', make('spin'), { on }); await sleep(500); const kids = childrenOf(s.child.pid); assert.equal(kids.length, 1, 'all cores run in one other process'); process.kill(kids[0], 'SIGKILL')
  const r = await p; assert.equal(typeof r.failed, 'string'); await s.lands('human', stroke()); await s.close(); assert.equal(last(w.audit(), r).stopped, 'exit'); assert.deepEqual([w.sound().stopped], [1])
})
check('worker-is-apart', 'A worker is one other process, the same program, with no other files and no way to reach the log', async w => {
  const s = w.use('heavy').open(), on = await s.look('human', 'heavy'), p = s.act('human', make('spin'), { on }); await sleep(400); const [pid] = childrenOf(s.child.pid), seen = spawnSync('/usr/sbin/lsof', ['-nP', '-p', String(pid), '-Fn'], { encoding: 'utf8' }).stdout; assert.ok(seen.includes('\nn'), 'lsof sees it'); assert.ok(!seen.includes(w.log), 'the log is not open in it'); await p; await s.close()
})
check('core-holds-nobody', 'Wrong if a core stops anybody else for longer than its budget: others are answered while one uses up its two seconds, or right after', async w => {
  const s = w.use('heavy').open(), on = await s.look('human', 'heavy'), ai = await s.look('ai'), t = Date.now(), p = s.act('human', make('spin'), { on }), q = await s.lands('ai', stroke(), { on: ai }), took = Date.now() - t; void q; assert.ok(took < 5000, `the ai waited ${took} ms`); assert.equal(typeof (await p).failed, 'string'); await s.close()
})
check('long-lines', 'A line is at most 4 MiB. A longer one is read to its end and answered with an error, id being null', async w => {
  const s = w.open(), on = await s.look(), pad = (o, n) => { const t = JSON.stringify(o); return t.slice(0, -1) + ' '.repeat(n - t.length) + '}' }, look = id => ({ id, op: 'look', session: on.session, core: 'canvas' })
  const ok = await s.ask({ ...look('fits'), text: pad(look('fits'), MiB4 - 1) }); assert.ok(ok.view, 'a line that fits')
  for (const n of [MiB4 + 2, 9e6, 40e6]) { const was = w.size(), k = s.orphans.length; s.raw(pad(look('long'), n)); await s.stats(); assert.equal(s.orphans.length, k + 1, `${n} bytes`); assert.deepEqual([s.orphans.at(-1).id, typeof s.orphans.at(-1).error], [null, 'string']); assert.equal(w.size(), was) }
  await s.lands('human', stroke()); s.raw('x'.repeat(5e6)); await s.stats(); assert.equal(s.orphans.length, 4); await s.lands('human', stroke()); await s.close()
}, { ms: 50000 })
check('big-gesture', 'Views have no limit: a state of more than 4 MiB is shown whole', async w => {
  const s = w.use('keep').open(), one = i => ({ value: { keep: 'made', i, text: 'é'.repeat(900000) } }); for (let i = 0; i < 3; i++) await s.lands('human', one(i), { core: 'keep' }); const l = await s.look('human', 'keep'); assert.equal(Object.values(l.handles).filter(h => h.value.text.length === 900000).length, 3); assert.ok(JSON.stringify(l).length > 2e6); await s.close()
})
check('one-at-a-time', 'Requests are taken one at a time from each connection, and those not taken wait in its pipe', async w => {
  const s = w.use('heavy').open(), on = await s.look('human', 'heavy'), c = await s.look(), p = s.act('human', make('spin'), { on, id: 'spin' }); await sleep(200)
  // More than 64 behind one that takes two seconds: none waits for a command, so none is busy, and they are done in the order they were sent.
  const all = await Promise.all(Array.from({ length: 150 }, (_, i) => i % 5 ? s.send(s.request('human', stroke(i), { on: c, id: 'b' + i }), 20000) : s.send({ op: 'look', session: c.session, core: 'canvas' }, 20000))); assert.equal(typeof (await p).failed, 'string'); assert.deepEqual(all.filter(r => 'error' in r), [])
  const ns = all.map(r => r.act ?? r.view); assert.deepEqual(ns, [...ns].sort((a, b) => a - b), 'in the order they were sent'); assert.equal((await s.look()).places.length, 120); await s.close(); w.sound()
})
check('left-in-the-pipe', 'Those not taken wait in its pipe: while one request is being done, what was sent after it stays with who sent it', async w => {
  w.quiet = true; const s = w.use('heavy').open(), on = await s.look('human', 'heavy'), l = await s.look(), p = s.act('human', make('spin'), { on }); await sleep(200)
  const all = Array.from({ length: 100 }, (_, i) => { const o = { id: 'p' + i, op: 'look', session: l.session, core: 'canvas' }, t = JSON.stringify(o); return s.send({ ...o, text: t.slice(0, -1) + ' '.repeat(100000) + '}' }, 30000) }); await sleep(700); const left = s.child.stdin.writableLength, running = !s.told.some(t => 'failed' in (t.answer ?? {}))
  record(w, 'bytes that stay with who sent them, behind one that takes two seconds', { lines: 100, bytes: 100000 }, { left, running }); w.note(`${left} of 10 MB left`); assert.ok(running, 'it was still being done'); assert.ok(left > 5e6, `${left} bytes left`); await p; assert.ok((await Promise.all(all)).every(r => r.view)); await s.close()
})
check('busy', 'At most 64 acts of one actor wait for commands. While they do, one more request of this actor is answered with the error busy, and may be sent again', async w => {
  // Commands that wait for a pipe to be opened and closed, and use nothing meanwhile.
  const fifo = n => { const p = w.dir + '/' + n; assert.equal(spawnSync('/usr/bin/mkfifo', [p]).status, 0); return p }, one = fifo('one'), many = fifo('many'), let_ = async (p, over) => { while (!over()) { try { fs.closeSync(fs.openSync(p, fs.constants.O_WRONLY | fs.constants.O_NONBLOCK)) } catch (e) { if (e.code !== 'ENXIO') throw e } await sleep(20) } }
  const s = w.grant(['human', 'one', ['/bin/cat', one]], ['human', 'many', ['/bin/cat', many]]).open(), c = await s.look(), box = await s.look('human', 'outbox'), ai = await s.look('ai'), go = (id, to) => { const q = s.request('human', { value: { send: id, to } }, { on: box, id }); return [q, s.send(q, 40000)] }, ended = () => new Set(s.told.filter(t => /^w/.test(t.answer?.id) && t.answer.state).map(t => t.answer.id))
  const before = await s.lands('human', stroke(), { on: c, id: 'before' }), first = go('w0', 'one'), rest = Array.from({ length: 62 }, (_, i) => go('w' + (i + 1), 'many')); void before
  await s.lands('human', stroke(1), { on: c, id: 'at-63' }); const last = go('w63', 'many'); await s.stats(); assert.equal(ended().size, 0, '64 wait'); assert.equal((await s.stats()).open.length, 64)
  // One more act of this actor, with a command or not. It leaves nothing in the log.
  const extra = s.request('human', stroke(2), { on: c, id: 'extra' }), cmd = s.request('human', { value: { send: 'x', to: 'one' } }, { on: box, id: 'w64' }), busy = async q => { const was = w.size(), r = await s.ask(q); assert.ok('error' in r && r.error.includes('busy'), short(r)); assert.equal(w.size(), was, 'nothing is recorded') }
  await busy(extra); await busy(cmd); await busy(extra); await s.lands('ai', stroke(3), { on: ai }); await s.look('ai')
  // Other requests of this actor. An error is that it is busy.
  for (const [what, q] of [['a look', { op: 'look', session: c.session, core: 'canvas' }], ['an open', { op: 'open', by: 'human' }], ['a retry', s.request('human', stroke(), { on: c, id: 'before' })]]) { const r = await s.ask(q); if ('error' in r) assert.ok(r.error.includes('busy'), short(r)); w.readings('one more request of this actor is answered with the error busy', q, r, { busy: { error: 'busy' }, 'only an act that is new is a request that is held back': { answered: what } }); w.note(`${what}: ${'error' in r ? 'busy' : 'answered'}`) }
  // A retry of one that waits. The next answer with this id is that of the retry.
  const second = s.send(first[0], 40000), r = await first[1]; assert.ok('unresolved' in r || r.error.includes('busy'), short(r)); w.note(`a retry of one that waits: ${'error' in r ? 'busy' : 'unresolved'}`)
  // One of them ends, and there is room for one.
  await let_(one, () => ended().has('w0')); assert.ok((await second).state); assert.ok((await s.good(extra)).state, 'sent again'); await let_(many, () => ended().size === 64); assert.ok((await Promise.all([...rest, last].map(x => x[1]))).every(r => r.state), 'every one that waited ends')
  const again = s.good(cmd); await let_(one, () => ended().has('w64')); assert.ok((await again).state); assert.deepEqual((await s.stats()).open, []); await s.close(); w.sound()
}, { ms: 50000 })
void within; void fs
