'use strict'
// SPEC.md allows more than one reading of these. Each accepts every reasonable
// reading and reports the one it saw as a diagnostic. See AMBIGUOUS.md.
const { suite, check, everyStep, finished, val, mark, refused, is, recorded, uuid, count, sleep, short, assert, fs, path, each } = require('./lib/harness.js')
const custom = require('./lib/programs.js')

suite('ambiguous', () => {
  check('ambiguous: is a mount or search reply saved?', async w => {
    const s = w.open(); const a = await s.ask('search', {}), b = await s.ask('mount', { name: 'c', program: 'counter' }); const u = await s.ask('unmount', { name: 'c' })
    w.note(`saved: search=${a.saved} mount=${b.saved} unmount=${u.saved}`); await s.close()
  })
  check('ambiguous: does a retry report saved as it was, or as it is now?', async w => {
    const s = w.open(); await s.mount('c', 'counter'); await s.mount('human'); const id = uuid(); await s.dispatch('c', 'add', { by: 1 }, id); await s.ask('flush', {})
    const r = await s.dispatch('c', 'add', { by: 1 }, id), h = await s.dispatch('human', 'eval', { text: 'count()', view: 'c' })
    is(r, { status: 'accepted', revision: 1, total: 1 }, 'retry'); w.note(`after a flush: retried add saved=${r.saved}, count() saved=${h.saved}`); await s.close()
  })
  check('ambiguous: does a retry reply reuse the original reply handle?', async w => {
    const s = w.open(); await s.mount('c', 'counter'); const id = uuid(); const a = await s.dispatch('c', 'add', { by: 1 }, id), b = await s.dispatch('c', 'add', { by: 1 }, id)
    w.note(`retry reply handle ${a.args.handle === b.args.handle ? 'is reused' : 'is new'}`); await s.close()
  })
  check('ambiguous: retrying a finished request before mounting its instance again', async w => {
    let s = w.open(); await s.mount('c', 'counter'); const id = uuid(); const a = await s.dispatch('c', 'add', { by: 1 }, id); await s.close()
    s = w.open(); const early = await s.dispatch('c', 'add', { by: 1 }, id); assert.ok(val(early).status === 'denied' || JSON.stringify(val(early)) === JSON.stringify(val(a)), short(early))
    await s.mount('c', 'counter'); is(await s.dispatch('c', 'add', { by: 1 }, id), val(a), 'once mounted, the retry must get its original result')
    w.note(`before mounting: ${short(val(early))}`); await s.close()
  })
  check('ambiguous: is a denial remembered against its id?', async w => {
    const s = w.open(); const id = uuid(); const a = await s.dispatch('c', 'add', { by: 1 }, id); assert.equal(val(a).status, 'denied'); await s.mount('c', 'counter'); await s.mount('human')
    const b = await s.dispatch('c', 'add', { by: 1 }, id); assert.ok(['denied', 'accepted'].includes(val(b).status), short(b)); assert.equal(await count(s, 'c'), val(b).status === 'accepted' ? 1 : 0)
    w.note(`after mounting, the denied id gives ${val(b).status}`); await s.close()
  })
  check('ambiguous: retrying a mount id after a restart', async w => {
    const id = uuid(); let s = w.open(); await s.ask('mount', { name: 'c', program: 'counter' }, id); await s.dispatch('c', 'add', { by: 1 }); await s.close()
    s = w.open(); const m = await s.ask('mount', { name: 'c', program: 'counter' }, id); const r = await s.dispatch('c', 'add', { by: 1 })
    assert.ok(val(r).status === 'denied' || val(r).revision === 2, short(r)); w.note(`mount retry says revision ${val(m).revision}; the instance is then ${val(r).status === 'denied' ? 'NOT mounted' : 'mounted'}`); await s.close()
  })
  check('ambiguous: does retrying a flush id flush again?', async w => {
    const s = w.open(); await s.mount('c', 'counter'); const id = uuid(); await s.ask('flush', {}, id); await s.dispatch('c', 'add', { by: 1 }); const f = await s.ask('flush', {}, id); is(f, { status: 'flushed' }, 'retried flush')
    await s.mount('human'); const h = await s.dispatch('human', 'eval', { text: 'count()', view: 'c' }); w.note(`retried flush saved=${f.saved}; count() afterwards saved=${h.saved}`); await s.close()
  })
  check('ambiguous: is content with reordered keys the same content?', async w => {
    const s = w.open(); await s.mount('p', 'pencils'); await s.mount('human'); const id = uuid(); const m = mark(); await s.dispatch('p', 'stroke/create', m, id)
    const r = await s.dispatch('p', 'stroke/create', { points: m.points, size: m.size, color: m.color }, id); assert.ok(val(r).status === 'denied' || val(r).revision === 1, short(r)); assert.equal(await count(s, 'p'), 1); w.note(`reordered keys: ${val(r).status}`); await s.close()
  })
  check('ambiguous: mounting a name that is already mounted, and unmounting one that is not', async w => {
    const s = w.open(); await s.mount('c', 'counter'); await s.dispatch('c', 'add', { by: 1 }); const r = await s.ask('mount', { name: 'c', program: 'counter' }); assert.ok(refused(r) || val(r).revision === 1, short(r))
    is(await s.dispatch('c', 'add', { by: 1 }), { status: 'accepted', revision: 2, total: 2 }, 'the instance is undisturbed')
    const u = await s.ask('unmount', { name: 'nobody' }); assert.ok(refused(u) || val(u).status === 'unmounted', short(u)); w.note(`second mount: ${val(r).status}; unmount of nothing: ${val(u).status}`); await s.close()
  })
  check('ambiguous: which state does a core have after it throws having persisted?', { programs: ['rogue'] }, async w => {
    let s = w.open(); await s.mount('g', 'rogue'); await s.mount('human'); await s.dispatch('g', 'persist-throw', {})
    const r = await s.dispatch('g', 'ok', {}); const got = val(r).seen?.[0]; const n = await count(s, 'g')
    assert.ok((got?.status === 'accepted' && got.revision === 2 && n === 2) || (got?.status === 'failed' && n === 1), short(r))
    w.note(got.status === 'accepted' ? 'the core was brought up to date' : 'the core kept its old state, so its next persist fails as stale until a restart'); await s.close()
  })
  check('ambiguous: a second reply that arrives after the first was already an answer', { programs: ['rogue'] }, async w => {
    const s = w.open(); await s.mount('g', 'rogue'); const id = uuid(); const r = await s.dispatch('g', 'late-second', {}, id); await sleep(300)
    assert.ok(['failed', 'first'].includes(val(r).status), short(r)); assert.equal(s.replies.filter(x => x.id === id).length, 1, 'exactly one reply reaches the host')
    is(await s.dispatch('g', 'echo', 1), { status: 'ok', echo: 1 }, 'next request'); is(await s.dispatch('g', 'late-second', {}, id), val(r), 'its retry'); w.note(`the host got ${val(r).status}`); await s.close()
  })
  check('ambiguous: can a program that needs think call it, and by which name?', { programs: ['reach-think'] }, async w => {
    const s = w.open(); await s.mount('r', 'reach-think'); await s.mount('think'); const r = await s.dispatch('r', 'call', { target: 'think', op: 'ask', args: { text: 'from a program' } }); assert.ok(['saw', 'denied', 'failed'].includes(val(r).status), short(r))
    w.note(`needs ["think"], target "think": ${short(val(r), 160)}`); await s.close()
  })
  check('ambiguous: a storage operation other than persist', { programs: ['rogue'] }, async w => {
    const s = w.open(); await s.mount('g', 'rogue'); const r = await s.dispatch('g', 'odd-storage', {}); assert.ok(val(r)?.status, short(r)); w.note(short(val(r), 160)); is(await s.dispatch('g', 'echo', 1), { status: 'ok', echo: 1 }, 'next request'); await s.close()
  })
  check('ambiguous: a program directory added while Skai is running', { programs: ['ledger'] }, async w => {
    let s = w.open(); await s.ask('search', {}); w.install('late', { ...custom.ledger, manifest: { ...custom.ledger.manifest } }); const r = await s.ask('mount', { name: 'x', program: 'late' }); assert.ok(refused(r) || val(r).status === 'mounted', short(r)); w.note(`mounting it without a restart: ${val(r).status}`); await s.close()
    s = w.open(); await s.mount('x', 'late'); await s.close()
  })
  check('ambiguous: damage to, or loss of, the very last flushed records', async w => {
    for (let i = 0; i < 3; i++) { const s = w.open(); await s.mount('p', 'pencils'); await s.dispatch('p', 'stroke/create', mark(i)); await s.close() }
    const good = fs.readFileSync(w.journal); const seen = {}
    await each([1, 5, 20, 60].flatMap(back => ['flip', 'cut'].map(how => [how, back])), async ([how, back]) => {
      const x = w.fork(); const b = Buffer.from(good); b[b.length - back] ^= 1; fs.writeFileSync(x.journal, how === 'flip' ? b : good.subarray(0, good.length - back))
      const s = x.open(); const r = await s.send('mount', { name: 'p', program: 'pencils' })
      if (!r) { assert.ok((await s.end()).code, 'a refusal exits non-zero'); seen[`${how} ${back} from the end`] = 'refused'; return }
      seen[`${how} ${back} from the end`] = short(val(r)); assert.ok(val(r).revision <= 3, short(r)); await s.close()
    })
    w.note(JSON.stringify(seen))
  })
  check('ambiguous: a project file that is ahead because the journal lost flushed data', async w => {
    const file = path.join(w.dir, 'st'); let s = w.open({ stats: file }); await s.mount('p', 'pencils'); await s.dispatch('p', 'stroke/create', mark(0)); await s.close(); const cut = JSON.parse(fs.readFileSync(file)).flushed_bytes
    s = w.open(); await s.mount('p', 'pencils'); await s.dispatch('p', 'stroke/create', mark(1)); await s.close(); const text = fs.readFileSync(w.copyPath('p'), 'utf8'); fs.truncateSync(w.journal, cut)
    s = w.open(); const r = await s.send('mount', { name: 'p', program: 'pencils' })
    if (!r) { w.note('refused to open'); assert.ok((await s.end()).code); return }
    await s.close(); w.note(`opened with ${short(val(r))}; the newer file was ${fs.readFileSync(w.copyPath('p'), 'utf8') === text ? 'kept' : 'overwritten'}`)
  })
  check('ambiguous: a project file reformatted without changing its meaning', async w => {
    let s = w.open(); await s.mount('p', 'pencils'); await s.dispatch('p', 'stroke/create', mark(0)); await s.close(); const text = JSON.stringify(w.copy('p'), null, 3) + '\n\n'; fs.writeFileSync(w.copyPath('p'), text)
    s = w.open(); const m = await s.mount('p', 'pencils'); await s.close(); if (m.copy === 'conflict') assert.equal(fs.readFileSync(w.copyPath('p'), 'utf8'), text); w.note(`copy is ${m.copy}`)
  })
  check('ambiguous: is a missing file rewritten for an instance nobody mounts?', async w => {
    let s = w.open(); await s.mount('p', 'pencils'); await s.dispatch('p', 'stroke/create', mark(0)); await s.close(); fs.rmSync(w.copyPath('p')); s = w.open(); await s.ask('search', {}); await s.close(); w.note(fs.existsSync(w.copyPath('p')) ? 'rewritten' : 'not rewritten')
  })
  check('ambiguous: instance names that are not plain file names stay inside the project', async w => {
    const s = w.open(); for (const name of ['../evil', 'a/b', '', '..', 'x'.repeat(300)]) { const r = await s.ask('mount', { name, program: 'counter' }); assert.ok(refused(r) || val(r).status === 'mounted', short(r)); w.note(`${short(name, 20) || '(empty)'}: ${val(r).status}`) }
    const e = await s.end(); assert.ok(!fs.readdirSync(w.dir).some(f => f.includes('evil')), 'a project file was written outside the project'); w.note(`exit ${e.code}`)
  })
  check('ambiguous: two supervisors on one journal', async w => {
    const a = w.open(); await a.mount('c', 'counter'); await a.dispatch('c', 'add', { by: 1 }); const b = w.open(); const r = await b.send('mount', { name: 'c', program: 'counter' }, uuid(), 4000).catch(() => 'waiting')
    w.note(`the second ${r === 'waiting' ? 'waits' : r ? 'opens too (the journal is meant to be single-writer)' : 'refuses to open'}`); if (r && r !== 'waiting') return
    is(await a.dispatch('c', 'add', { by: 1 }), { status: 'accepted', revision: 2, total: 2 }, 'the first is undisturbed'); await a.close()
  })
})
