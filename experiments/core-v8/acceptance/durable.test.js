'use strict'
const { suite, check, each, finished, same, assert, short, fs, path, uuid, within, CANVAS } = require('./lib/harness.js')
const { draw, word, combine, move, remove, undo, stem, arch } = require('./lib/paper.js')

async function counted(w, work, options = {}) {
  const x = w.child(), file = path.join(x.dir, 'stats.json'), s = x.open({ stats: file, ...options }); await s.mount(); await work(s); await s.close(); const st = JSON.parse(fs.readFileSync(file, 'utf8'))
  for (const k of ['syncs', 'flushed_bytes', 'steps']) assert.ok(Number.isSafeInteger(st[k]) && st[k] >= 0, `-stats needs an integer ${k}, received ${short(st)}`); assert.ok(st.flushed_bytes <= x.size()); return st
}
suite('all of one act is one commit with one sync, its frame included', () => {
  const cost = (name, step, before = async () => {}) => check(name, async w => {
    const work = n => async s => { const kept = await before(s); for (let i = 0; i < n; i++) await step(s, i, kept) }, a = await counted(w, work(1)), b = await counted(w, work(7)); assert.equal(b.syncs - a.syncs, 6, `6 more acts: expected 6 more syncs, received ${short(a)} then ${short(b)}`)
  })
  const pairs = async s => { const all = []; for (let i = 0; i < 7; i++) all.push([await s.land(draw(stem, i)), await s.land(draw(arch, i))]); return all }
  cost('drawing', (s, i) => s.land(draw(stem, i, i)))
  cost('typing a word, which runs many cores', (s, i) => s.land(word('hello' + 'abcdefg'[i], i, i)))
  cost('combining', (s, i, all) => s.land(combine('char', { letter: 'n' }, all[i])), pairs)
  cost('removing and undoing it is two', async (s, i, all) => { if (i % 2) await s.land(undo(all.last)); else all.last = await s.land(remove(all[i][0])) }, pairs)
  cost('an act that is lost', (s, i, a) => s.lose(draw(arch, i, i, a.gone)), async s => { const a = await s.land(draw(stem)); await s.land(remove(a)); return { gone: a } })
  check('frame, read, state and exact retries need none', async w => {
    const id = uuid(), work = n => async s => { const frame = await s.frame(), a = await s.act(draw(stem), { frame, id }); for (let i = 0; i < n; i++) { await s.ask('read', { target: 'c', handle: a.value.handle }); await s.state(); await s.frame({ by: `reader ${i}` }); same(await s.act(draw(stem), { frame, id }), a, 'retry') } }
    assert.equal((await counted(w, work(9))).syncs, (await counted(w, work(1))).syncs)
  })
  check('-stats steps matches -crash-at: the last step kills, one past it finishes normally', async w => {
    const work = async s => { if (await s.send('mount', { name: 'c', app: CANVAS })) { const f = await s.send('frame', { target: 'c' }); if (f) await s.send('act', { target: 'c', frame: f.value.handle, output: draw(stem) }) } }
    const file = path.join(w.dir, 'stats'), s = w.open({ stats: file }); await work(s); await s.close(); const { steps } = JSON.parse(fs.readFileSync(file)), run = async n => { const s = w.child().open({ crashAt: n }); await work(s); return finished(s) }
    assert.equal(await run(1), false); assert.equal(await run(steps), false, `step ${steps} of ${steps} must kill`); assert.equal(await run(steps + 1), true, `step ${steps + 1} is past the end`)
  })
})

suite('saved', () => {
  check('the reply to an act says saved, whether it landed or was lost', async w => { const s = await w.canvas(), a = await s.step(draw(stem)), b = await s.step(move(a.handle, 4, 4)), c = await s.step(move(a.handle, 5, 5)); assert.deepEqual([a, b, c].map(r => [r.status, r.reply.saved]), [['landed', true], ['landed', true], ['lost', true]]); await s.close() })
  check('a failed journal write stops the supervisor and it never reports saved after', async w => {
    let s = w.open({ wrap: (bin, args) => ['/bin/sh', ['-c', 'ulimit -f 128; exec "$0" "$@"', bin, ...args]] }), saved = 0, late = null; await s.mount(); const line = Array.from({ length: 300 }, (_, i) => [i / 7, i * 1.25]), frame = await s.frame()
    for (let i = 0; i < 100 && !late; i++) { const r = await s.send('act', { target: 'c', frame, output: draw([...line, [i, i]], i) }); if (r?.saved && r.value.status === 'landed') saved++; else late = r || 'gone' }
    assert.ok(late, 'expected writes to fail under the file size limit'); const e = await within(s.exited, 5000); assert.ok(e, 'expected the supervisor to stop'); assert.notEqual(e.code, 0); assert.ok(saved > 0); s = await w.canvas(); const n = (await s.items()).length; assert.ok(n === saved || n === saved + 1, `${saved} reported saved, reopened with ${n}`); await s.land(draw(stem)); await s.close()
  })
})

const spread = (from, to, n) => [...new Set(Array.from({ length: n }, (_, i) => from + Math.floor(i * (to - from) / n)))]
suite('damage', () => {
  // Three complete runs. Everything flushed by the first is followed by later flushes.
  const history = async w => { let first; for (let i = 0; i < 3; i++) { const file = path.join(w.dir, `stats${i}`), s = await w.canvas({ stats: file }); await s.land(word('hi', i, i)); await s.land(draw(arch, i, i)); await s.close(); first ??= JSON.parse(fs.readFileSync(file)).flushed_bytes } assert.ok(first > 0 && first < w.size()); return first }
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
      const x = w.fork(); fs.writeFileSync(x.journal, Buffer.concat([good, junk])); let s = await x.canvas(); assert.deepEqual(await s.state(), was, what); await s.land(word('on')); const now = await s.state(); await s.close(); s = await x.canvas(); assert.deepEqual(await s.state(), now, `${what}: new records after the dropped bytes`); await s.close(); await x.destroy()
    })
  })
})
