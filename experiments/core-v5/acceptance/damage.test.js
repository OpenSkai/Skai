'use strict'
const { suite, check, each, val, mark, is, same, ok, uuid, add, sleep, short, assert, fs, path } = require('./lib/harness.js')
const spread = (from, to, n) => { const all = to - from; return [...new Set(Array.from({ length: Math.min(n, all) }, (_, i) => from + Math.floor(i * all / Math.min(n, all))))] }

// Three completed runs. `first` is flushed_bytes after run 1, so everything below it
// is followed by later completed flushes and any damage there is corruption.
async function history(w) {
  const flushed = []
  for (let run = 0; run < 3; run++) {
    const file = path.join(w.dir, `stats${run}`); const s = w.open({ stats: file })
    await s.canvas(); await s.mount('c', 'counter')
    await s.dispatch('canvas', 'stroke', mark(run)); await s.dispatch('c', 'add', { by: 1 }); await s.close()
    flushed.push(JSON.parse(fs.readFileSync(file)).flushed_bytes)
  }
  assert.ok(flushed[0] > 0 && flushed[0] < flushed[2] && flushed[2] <= w.size(), `flushed_bytes should grow within the journal, received ${flushed}, journal ${w.size()}`)
  return { first: flushed[0], last: flushed[2] }
}
async function mustRefuse(x, what) {
  const before = fs.readFileSync(x.journal); const s = x.open(); const p = s.send('search', {})
  const e = await s.end(); await p
  assert.ok(e.code !== 0 && e.code !== null, `${what}: expected a non-zero exit, received ${JSON.stringify(e)} and replies ${short(s.replies)}`)
  assert.equal(s.replies.length, 0, `${what}: expected no replies, received ${short(s.replies)}`)
  assert.ok(s.stderr.trim(), `${what}: expected the reason on stderr`)
  assert.ok(before.equals(fs.readFileSync(x.journal)), `${what}: the journal must be left untouched`)
}

suite('damage before the last completed flush', () => {
  check('a flipped byte is corruption: refuse to open, say why, leave the journal untouched', { ms: 120000 }, async w => {
    const { first } = await history(w); const good = fs.readFileSync(w.journal)
    await each(spread(0, first, 100), async (at, i) => {
      const x = w.fork(); const bytes = Buffer.from(good); bytes[at] ^= i % 2 ? 0x80 : 0x01; fs.writeFileSync(x.journal, bytes)
      await mustRefuse(x, `byte ${at} of ${good.length} flipped`); await x.destroy()
    })
  })
  check('bytes removed, inserted or zeroed in the middle are corruption', { ms: 60000 }, async w => {
    const { first } = await history(w); const good = fs.readFileSync(w.journal)
    const cases = spread(1, first - 20, 5).flatMap(at => [
      [`16 bytes removed at ${at}`, Buffer.concat([good.subarray(0, at), good.subarray(at + 16)])],
      [`4 bytes inserted at ${at}`, Buffer.concat([good.subarray(0, at), Buffer.from([1, 2, 3, 4]), good.subarray(at)])],
      [`16 bytes zeroed at ${at}`, Buffer.concat([good.subarray(0, at), Buffer.alloc(16), good.subarray(at + 16)])]])
    await each(cases, async ([what, bytes]) => { const x = w.fork(); fs.writeFileSync(x.journal, bytes); await mustRefuse(x, what); await x.destroy() })
  })
  check('the undamaged journal opens', async w => {
    await history(w); const s = w.open(); assert.equal((await s.canvas()).copy, 'ok'); assert.deepEqual(await s.revs('canvas/strokes'), [3]); await s.close()
  })
})

suite('damage after the last flush', () => {
  // One flushed add, then three that were never flushed, then SIGKILL.
  const tail = async w => {
    const ids = Array.from({ length: 4 }, uuid); const s = w.open(); await s.mount('c', 'counter')
    const first = [await s.dispatch('c', ...add(1), { id: ids[0] })]; await s.ask('flush', {}); await sleep(200); const from = w.size()
    for (let i = 1; i < 4; i++) { const r = await s.dispatch('c', ...add(1), { id: ids[i] }); assert.equal(r.saved, false, short(r)); first.push(r) }
    await sleep(200); const to = w.size(); await s.kill()
    if (to === from) w.note('unflushed records never reached the file before the kill, so only appended garbage could be tested')
    return { ids: ids.map((id, i) => ({ id, first: first[i] })), from, to }
  }
  const survives = async (x, ids, what) => {
    let s = x.open(); const m = await s.mount('c', 'counter')
    assert.ok(m.revision >= 1 && m.revision <= 4, `${what}: expected revision 1..4, received ${m.revision}`)
    for (const [i, { id, first }] of ids.entries()) { const r = await s.dispatch('c', ...add(1), { id }); if (i < m.revision) same(r, first, `${what}: retry of add ${i + 1}, reopened at ${m.revision}`); else is(r, val(first), `${what}: add ${i + 1} runs again`) }
    is(await s.dispatch('c', 'save', {}), { status: 'flushed', total: 4 }, what); await s.close()
    s = x.open(); assert.deepEqual(await s.mount('c', 'counter'), { status: 'mounted', revision: 4, copy: 'ok' }, `${what}: new records must be readable after the dropped ones`); await s.close()
    return m.revision
  }
  check('records cut short are dropped from there onward and the rest opens', { ms: 60000 }, async w => {
    const { ids, from, to } = await tail(w); const good = fs.readFileSync(w.journal); const revs = []
    await each(spread(from, to, 24), async at => { const x = w.fork(); fs.writeFileSync(x.journal, good.subarray(0, at)); revs.push([at, await survives(x, ids, `cut to ${at} of ${to} (flushed by ${from})`)]); await x.destroy() })
    revs.sort((a, b) => a[0] - b[0]); revs.reduce((a, b) => { assert.ok(b[1] >= a[1], `a longer prefix recovered less: ${short(revs)}`); return b }, [0, 0])
  })
  check('damaged records are dropped from the first bad one onward and the rest opens', { ms: 60000 }, async w => {
    const { ids, from, to } = await tail(w); const good = fs.readFileSync(w.journal)
    await each(spread(from, to, 24), async (at, i) => { const x = w.fork(); const b = Buffer.from(good); b[at] ^= i % 2 ? 0x80 : 0x01; fs.writeFileSync(x.journal, b); await survives(x, ids, `byte ${at} of ${to} flipped (flushed by ${from})`); await x.destroy() })
  })
  check('garbage after the last flush is dropped and everything flushed remains', async w => {
    const { ids } = await tail(w); let s = w.open(); await s.mount('c', 'counter'); for (const x of ids) await s.dispatch('c', ...add(1), { id: x.id }); await s.close()
    const good = fs.readFileSync(w.journal)
    const junk = { zeros: Buffer.alloc(4096), 'high bytes': Buffer.alloc(300, 0xff), text: Buffer.from('{"half":"a rec'), newline: Buffer.from('\n'), 'one byte': Buffer.from([7]) }
    await each(Object.entries(junk), async ([what, bytes]) => { const x = w.fork(); fs.writeFileSync(x.journal, Buffer.concat([good, bytes])); assert.equal(await survives(x, ids, what), 4, `${what}: everything before it was flushed`) })
  })
})
