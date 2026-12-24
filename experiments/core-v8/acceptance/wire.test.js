'use strict'
const { suite, check, fail, is, until, descendants, alive, uuid, assert, short, fs, CANVAS } = require('./lib/harness.js')
const { draw, word, stem } = require('./lib/paper.js')
const nowhere = 'h/' + '0'.repeat(64)

suite('host interface', () => {
  check('a name keeps its state across restarts and always belongs to the same app', async w => {
    let s = await w.canvas(); await s.land(word('hi')); const was = await s.state(); fail(await s.ask('mount', { name: 'c', app: 'lab' }), 'another app'); await s.close(); s = w.open(); fail(await s.ask('mount', { name: 'c', app: 'lab' }), 'another app after a restart'); await s.mount(); assert.deepEqual(await s.state(), was); await s.close()
  })
  check('two mounted applications share no state and no actor\'s work', async w => { const s = await w.canvas(); await s.mount('d'); await s.land(draw(stem)); assert.deepEqual(await s.items(undefined, 'd'), []); await s.land(draw(stem, 1), { target: 'd' }); assert.equal((await s.items()).length, 1); await s.close() })
  check('unknown targets, applications, requests and handles are refused, and the operations that are gone', async w => {
    const s = await w.canvas(), frame = await s.frame(); for (const op of ['frame', 'act', 'read', 'state']) fail(await s.ask(op, { target: 'nobody', handle: nowhere, frame, output: draw(stem) }), op); for (const app of ['nothing', '../apps/lab', '', undefined]) fail(await s.ask('mount', { name: 'x', app }), `app ${app}`)
    for (const op of ['frobnicate', 'dispatch', 'hold', 'undo', 'view']) fail(await s.ask(op, { target: 'c', op: 'place', args: { core: 'word', args: { text: 'hi' } }, handles: [] }), op); for (const h of [nowhere, 'x', undefined, 7]) await s.unreadable(h, `handle ${h}`); await s.land(draw(stem)); await s.close()
  })
  check('bad input lines are refused when they carry an id, and the supervisor carries on', async w => {
    const s = await w.canvas(); for (const line of ['not json', '[]', 'null', '7', '{}', '{"op":"flush"}']) s.raw(line)
    for (const extra of [{}, { op: 5 }, { op: 'act' }, { op: 'act', args: 'text' }, { op: 'frame', args: { target: 'c', of: 'canvas' } }, { op: 'mount', args: [] }]) { const id = uuid(), p = s.next(id); s.sent.set(id, undefined); s.raw(JSON.stringify({ id, ...extra })); fail(await p, short(extra)) }
    await s.land(draw(stem)); for (const list of s.unclaimed.values()) for (const r of list) fail(r, 'a line without a usable id'); s.problems = s.problems.filter(p => !/id was never sent/.test(p)); await s.close()
  })
  check('-0 in an act is written as 0', async w => { const s = await w.canvas(), id = uuid(), frame = await s.frame(); s.sent.set(id, 'act'); const p = s.next(id); s.raw(`{"id":"${id}","op":"act","args":{"target":"c","frame":"${frame}","output":{"value":{"op":"place","dx":-0,"dy":-0.0},"parts":[{"value":{"path":[[0,0],[-0.0,1.50]]},"parts":[]}]}}}`); const { value } = await p; assert.equal(value.status, 'landed', short(value)); await s.crawl([await s.frame()]); assert.deepEqual((await s.read((await s.item(value.handle)).thing)).value, { path: [[0, 0], [0, 1.5]] }); await s.close() })
  check('closing stdin finishes work in flight, then exits 0; refusing to open exits non-zero without replies', async w => {
    let s = await w.canvas(); const frame = await s.frame(), all = Array.from({ length: 10 }, (_, i) => s.act(draw(stem, i), { frame })); await s.close(); const items = (await Promise.all(all)).map(r => r.value.handle); s = await w.canvas(); assert.deepEqual((await s.items()).map(i => i.item), items); await s.close(); await w.child().open().close()
    const x = w.child(); fs.mkdirSync(x.journal); s = x.open(); const p = s.send('flush', {}), e = await s.end(); assert.ok(e.code !== 0 && e.code !== null, short(e)); assert.equal(await p, null)
  })
  check('there is one process per mounted application, however much is in it, and it exits when the supervisor dies', async w => {
    const s = await w.canvas(); await s.mount('l', 'lab'); for (let i = 0; i < 5; i++) await s.land(word('hello', i)); await s.land({ value: { value: 1 }, parts: [] }, { target: 'l' }); const pids = descendants(s.child.pid); assert.equal(pids.length, 2, `two applications are mounted, received processes ${pids}`)
    s.keepGroup = true; process.kill(s.child.pid, 'SIGKILL'); try { await until(() => pids.every(p => !alive(p)), `processes ${pids} to exit`, 5000) } finally { for (const p of pids) try { process.kill(p, 'SIGKILL') } catch {} }
  })
  check('flush gives flushed and saved', async w => { const s = await w.canvas(), r = await s.ask('flush', {}); is(r, { status: 'flushed' }, 'flush'); assert.equal(r.saved, true); await s.close() })
})
