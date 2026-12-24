'use strict'
const { suite, check, fail, is, until, descendants, alive, uuid, assert, short, fs, CANVAS } = require('./lib/harness.js')
const { stem, at } = require('./lib/paper.js')
const nowhere = 'h/' + '0'.repeat(64)

suite('host interface', () => {
  check('a name keeps its state across restarts and always belongs to the same app', async w => {
    let s = await w.canvas(); await s.place('word', { text: 'hi' }, at()); const was = await s.state(); fail(await s.ask('mount', { name: 'c', app: 'lab' }), 'another app'); await s.close(); s = w.open(); fail(await s.ask('mount', { name: 'c', app: 'lab' }), 'another app after a restart'); await s.mount(); assert.deepEqual(await s.state(), was); await s.close()
  })
  check('unknown targets, applications, requests and handles are refused', async w => {
    const s = await w.canvas(); fail(await s.dispatch('nobody', 'place', {}), 'target'); fail(await s.dispatch(CANVAS + '?', 'place', {}), 'target'); for (const app of ['nothing', '../apps/lab', '', undefined]) fail(await s.ask('mount', { name: 'x', app }), `app ${app}`)
    for (const op of ['undo', 'state', 'read', 'hold']) fail(await s.ask(op, { target: 'nobody', handle: nowhere, handles: [] }), op); fail(await s.ask('frobnicate', {}), 'request'); for (const h of [nowhere, 'x', undefined, 7]) await s.unreadable(h, `handle ${h}`); await s.place('mark', { path: stem }, at()); await s.close()
  })
  check('bad input lines are refused when they carry an id, and the supervisor carries on', async w => {
    const s = await w.canvas(); for (const line of ['not json', '[]', 'null', '7', '{}', '{"op":"flush"}']) s.raw(line)
    for (const extra of [{}, { op: 5 }, { op: 'dispatch' }, { op: 'dispatch', args: 'text' }, { op: 'mount', args: [] }]) { const id = uuid(), p = s.next(id); s.sent.set(id, undefined); s.raw(JSON.stringify({ id, ...extra })); fail(await p, short(extra)) }
    await s.place('mark', { path: stem }, at()); for (const list of s.unclaimed.values()) for (const r of list) fail(r, 'a line without a usable id'); s.problems = s.problems.filter(p => !/id was never sent/.test(p)); await s.close()
  })
  check('a mark of 20,000 points is kept exactly', async w => {
    const path = Array.from({ length: 20000 }, (_, i) => [i * 0.25, i / 7]); let s = await w.canvas(); const a = await s.place('mark', { path }, at()); await s.close(); s = await w.canvas(); assert.deepEqual((await s.read((await s.item(a)).thing)).value, { path }); await s.close()
  })
  check('closing stdin finishes work in flight, then exits 0; refusing to open exits non-zero without replies', async w => {
    let s = await w.canvas(); const all = Array.from({ length: 10 }, (_, i) => s.place('char', { letter: 'h' }, at(i))); await s.close(); const items = await Promise.all(all); s = await w.canvas(); assert.deepEqual((await s.items()).map(i => i.item), items); await s.close(); await w.child().open().close()
    const x = w.child(); fs.mkdirSync(x.journal); s = x.open(); const p = s.send('flush', {}), e = await s.end(); assert.ok(e.code !== 0 && e.code !== null, short(e)); assert.equal(await p, null)
  })
  check('there is one process per mounted application, however much is in it, and it exits when the supervisor dies', async w => {
    const s = await w.canvas(); await s.mount('l', 'lab'); for (let i = 0; i < 5; i++) await s.place('word', { text: 'hello' }, at(i)); await s.do('run', { value: { n: 1 } }, { target: 'l' }); const pids = descendants(s.child.pid); assert.equal(pids.length, 2, `two applications are mounted, received processes ${pids}`)
    s.keepGroup = true; process.kill(s.child.pid, 'SIGKILL'); try { await until(() => pids.every(p => !alive(p)), `processes ${pids} to exit`, 5000) } finally { for (const p of pids) try { process.kill(p, 'SIGKILL') } catch {} }
  })
  check('flush gives flushed and saved', async w => { const s = await w.canvas(), r = await s.ask('flush', {}); is(r, { status: 'flushed' }, 'flush'); assert.equal(r.saved, true); await s.close() })
})
