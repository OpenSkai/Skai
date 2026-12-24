'use strict'
const { suite, check, each, finished, same, assert, short, fs, path, uuid, within } = require('./lib/harness.js')
const { stem, arch, at } = require('./lib/paper.js')

async function counted(w, work, options = {}) {
  const x = w.child(), file = path.join(x.dir, 'stats.json'), s = x.open({ stats: file, ...options }); await s.mount(); await work(s); await s.close(); const st = JSON.parse(fs.readFileSync(file, 'utf8'))
  for (const k of ['syncs', 'flushed_bytes', 'steps']) assert.ok(Number.isSafeInteger(st[k]) && st[k] >= 0, `-stats needs an integer ${k}, received ${short(st)}`); assert.ok(st.flushed_bytes <= x.size()); return st
}
suite('one sync per change', () => {
  const cost = (name, step, before = async () => {}) => check(name, async w => {
    const work = n => async s => { const kept = await before(s); for (let i = 0; i < n; i++) await step(s, i, kept) }, a = await counted(w, work(1)), b = await counted(w, work(7)); assert.equal(b.syncs - a.syncs, 6, `6 more changes: expected 6 more syncs, received ${short(a)} then ${short(b)}`)
  })
  cost('drawing a mark needs one', (s, i) => s.place('mark', { path: stem }, at(i, i)))
  cost('typing a word, which makes many handles and moves two holders, needs one', (s, i) => s.place('word', { text: 'hello' + 'abcdefg'[i] }, at(i, i)))
  cost('moving needs one', (s, i, item) => s.do('move', { item, place: at(i, i) }), s => s.place('word', { text: 'hi' }, at()))
  cost('combining needs one', (s, i, items) => s.place('char', { letter: 'n' }, undefined, { items: items[i] }), async s => { const all = []; for (let i = 0; i < 7; i++) all.push([await s.place('mark', { path: stem }, at(i)), await s.place('mark', { path: arch }, at(i))]); return all })
  cost('removing needs one', (s, i, items) => s.do('remove', { item: items[i] }), async s => { const all = []; for (let i = 0; i < 7; i++) all.push(await s.place('mark', { path: stem }, at(i))); return all })
  check('reading, looking at state, viewing and exact retries need none', async w => {
    const id = uuid(), work = n => async s => { const a = await s.dispatch('c', 'place', { core: 'mark', args: { path: stem }, place: at() }, { id }); for (let i = 0; i < n; i++) { await s.ask('read', { target: 'c', handle: a.value.handle }); await s.state(); await s.view(); await s.view({ by: 'nobody' }); same(await s.dispatch('c', 'place', { core: 'mark', args: { path: stem }, place: at() }, { id }), a, 'retry') } }
    assert.equal((await counted(w, work(9))).syncs, (await counted(w, work(1))).syncs)
  })
  check('-stats steps matches -crash-at: the last step kills, one past it finishes normally', async w => {
    const work = async s => { if (await s.send('mount', { name: 'c', app: require('./lib/harness.js').CANVAS })) await s.send('dispatch', { target: 'c', op: 'place', args: { core: 'mark', args: { path: stem }, place: at() } }) }
    const file = path.join(w.dir, 'stats'), s = w.open({ stats: file }); await work(s); await s.close(); const { steps } = JSON.parse(fs.readFileSync(file)), run = async n => { const s = w.child().open({ crashAt: n }); await work(s); return finished(s) }
    assert.equal(await run(1), false); assert.equal(await run(steps), false, `step ${steps} of ${steps} must kill`); assert.equal(await run(steps + 1), true, `step ${steps + 1} is past the end`)
  })
})

suite('saved', () => {
  check('every canvas change is flushed: its reply says saved, and it survives losing everything unflushed', async w => {
    const s = await w.canvas(), a = await s.dispatch('c', 'place', { core: 'mark', args: { path: stem }, place: at() }), b = await s.dispatch('c', 'move', { item: a.value.handle, place: at(4, 4) }), c = await s.dispatch('c', 'place', { core: 'char', args: { letter: 'l' }, items: [a.value.handle] }), d = await s.dispatch('c', 'remove', { item: c.value.handle })
    for (const r of [a, b, c, d]) { assert.equal(r.value.status, 'ok', short(r)); assert.equal(r.saved, true, short(r)) } const f = await s.ask('flush', {}); assert.deepEqual([f.value, f.saved], [{ status: 'flushed' }, true]); await s.close()
  })
  check('a failed journal write stops the supervisor and it never reports saved after', async w => {
    let s = w.open({ wrap: (bin, args) => ['/bin/sh', ['-c', 'ulimit -f 128; exec "$0" "$@"', bin, ...args]] }), saved = 0, late = null; await s.mount(); const paths = Array.from({ length: 300 }, (_, i) => [i / 7, i * 1.25]); paths[0] = [0, 0]
    for (let i = 0; i < 100 && !late; i++) { const r = await s.send('dispatch', { target: 'c', op: 'place', args: { core: 'mark', args: { path: paths }, place: at(i) } }); if (r?.saved && r.value.status === 'ok') saved++; else late = r || 'gone' }
    assert.ok(late, 'expected writes to fail under the file size limit'); const e = await within(s.exited, 5000); assert.ok(e, 'expected the supervisor to stop'); assert.notEqual(e.code, 0); assert.ok(saved > 0)
    s = await w.canvas(); const n = (await s.items()).length; assert.ok(n === saved || n === saved + 1, `${saved} reported saved, reopened with ${n}`); await s.place('mark', { path: stem }, at()); await s.close()
  })
})

const spread = (from, to, n) => [...new Set(Array.from({ length: n }, (_, i) => from + Math.floor(i * (to - from) / n)))]
suite('damage', () => {
  // Three complete runs. Everything flushed by the first is followed by later flushes.
  const history = async w => { let first; for (let i = 0; i < 3; i++) { const file = path.join(w.dir, `stats${i}`), s = await w.canvas({ stats: file }); await s.place('word', { text: 'hi' }, at(i, i)); await s.place('mark', { path: arch }, at(i, i)); await s.close(); first ??= JSON.parse(fs.readFileSync(file)).flushed_bytes } assert.ok(first > 0 && first < w.size()); return first }
  check('before the last completed flush it is corruption: refuse to open, say why, leave the journal untouched', { ms: 60000 }, async w => {
    const first = await history(w), good = fs.readFileSync(w.journal), cases = spread(0, first, 48).map((at, i) => { const b = Buffer.from(good); b[at] ^= i % 2 ? 0x80 : 0x01; return [`byte ${at} flipped`, b] })
    for (const at of spread(1, first - 20, 4)) cases.push([`16 bytes removed at ${at}`, Buffer.concat([good.subarray(0, at), good.subarray(at + 16)])], [`4 bytes inserted at ${at}`, Buffer.concat([good.subarray(0, at), Buffer.from([1, 2, 3, 4]), good.subarray(at)])])
    await each(cases, async ([what, bytes]) => {
      const x = w.fork(); fs.writeFileSync(x.journal, bytes); const s = x.open(), p = s.send('flush', {}), e = await s.end(); await p; assert.ok(e.code !== 0 && e.code !== null, `${what}: expected a non-zero exit, received ${JSON.stringify(e)}`); assert.equal(s.replies.length, 0, what); assert.ok(s.stderr.trim(), `${what}: expected the reason on stderr`); assert.ok(bytes.equals(fs.readFileSync(x.journal)), `${what}: the journal must be left untouched`); await x.destroy()
    })
  })
  check('after the last flush it is dropped: everything flushed remains and new changes are kept', async w => {
    await history(w); let s = await w.canvas(); const was = await s.state(); await s.close(); const good = fs.readFileSync(w.journal)
    await each(Object.entries({ zeros: Buffer.alloc(4096), 'high bytes': Buffer.alloc(300, 0xff), text: Buffer.from('{"half":"a rec'), newline: Buffer.from('\n'), 'one byte': Buffer.from([7]) }), async ([what, junk]) => {
      const x = w.fork(); fs.writeFileSync(x.journal, Buffer.concat([good, junk])); let s = await x.canvas(); assert.deepEqual(await s.state(), was, what); await s.place('word', { text: 'on' }, at()); const now = await s.state(); await s.close(); s = await x.canvas(); assert.deepEqual(await s.state(), now, `${what}: new records after the dropped bytes`); await s.close(); await x.destroy()
    })
  })
})
