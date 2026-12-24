'use strict'
const { suite, check, everyStep, finished, val, mark, is, uuid, short, assert, fs, path } = require('./lib/harness.js')

suite('the meaning of saved', () => {
  // Every reply that says saved:true names a revision it depends on. After a power
  // loss at any step, no instance may have fallen below it.
  check('nothing a saved:true reply depends on is lost, whichever instance flushed it', { ms: 240000, programs: ['ledger'] }, async w => {
    let trues = 0
    await everyStep(async n => {
      const x = w.child(); x.programs = w.programs
      const floor = { a: 0, b: 0, l: 0 }; const why = {}; const order = []
      const s = x.open({ crashAt: n, lose: true })
      const claim = (r, need) => { if (r?.saved) { trues++; for (const [k, v] of Object.entries(need)) if (v > floor[k]) { floor[k] = v; why[k] = short(r) } } return r }
      const top = { a: 0, b: 0, l: 0 }
      const add = async (t, by) => { const r = await s.trySend(t, 'add', { by }); if (r) { top[t]++; order.push(t) } return claim(r, { [t]: top[t] }) }
      const run = async () => {
        for (const [name, p] of [['a', 'counter'], ['b', 'counter'], ['l', 'ledger'], ['human', 'human']]) if (!claim(await s.send('mount', { name, program: p }), {})) return
        if (!await add('a', 1) || !await add('b', 1)) return
        // Reading unflushed state through another instance is not saved either.
        if (!claim(await s.trySend('human', 'eval', { text: 'count()', view: 'a' }), { a: 1 })) return
        // a's own flush covers b.
        const save = await s.trySend('a', 'save', {}); if (!save) return
        assert.equal(save.saved, true, `save flushed, received ${short(save)}`); claim(save, { a: 1, b: 1 })
        if (!await add('b', 1)) return
        if (!claim(await s.trySend('l', 'keep', { key: 'k', to: 1 }), { l: 1, b: 2 })) return
        if (!await add('a', 1)) return
        if (!await s.send('unmount', { name: 'a' })) return
        if (!claim(await s.send('mount', { name: 'a', program: 'counter' }), { a: 2 })) return
        if (!await add('b', 1)) return
        const f = await s.send('flush', {}); if (!f) return
        assert.equal(f.saved, true, `a host flush reply is saved, received ${short(f)}`); claim(f, { a: 2, b: 3, l: 1 })
        await add('a', 1)
      }
      await run(); const end = await finished(s); s.sound()
      const after = x.open()
      const m = { a: await after.mount('a', 'counter'), b: await after.mount('b', 'counter'), l: await after.mount('l', 'ledger') }
      for (const k of ['a', 'b', 'l']) {
        assert.ok(m[k].revision >= floor[k], `${k} lost a saved change: expected at least revision ${floor[k]} because of ${why[k]}, reopened at ${m[k].revision}`)
        assert.equal(m[k].copy, 'ok', `${k}: only Skai wrote the project file`)
      }
      await after.close()
      return end
    })
    assert.ok(trues > 0, 'expected some saved:true replies')
  })

  // The log order is a1, stroke1, a2, stroke2. Any recovered state is a prefix of it.
  for (const lose of [false, true]) check(`recovered state is always a prefix of the log, with no holes between instances${lose ? ', after -lose-unflushed' : ''}`, { ms: 200000 }, async w => {
    const allowed = ['0,0', '1,0', '1,1', '2,1', '2,2']
    await everyStep(async n => {
      const x = w.child(); const s = x.open({ crashAt: n, lose })
      let sent = 0, committed = 0
      const steps = [() => s.send('mount', { name: 'c', program: 'counter' }), () => s.send('mount', { name: 'p', program: 'pencils' }),
        ...[0, 1].flatMap(i => [() => s.trySend('c', 'add', { by: 1 }), async () => { const r = await s.trySend('p', 'stroke/create', mark(i)); if (r?.saved) committed = i + 1; return r }])]
      for (const f of steps) { if (!await f()) break; sent++ }
      const end = await finished(s)
      const after = x.open(); const c = (await after.mount('c', 'counter')).revision, p = (await after.mount('p', 'pencils')).revision
      assert.ok(allowed.includes(`${c},${p}`), `expected adds,strokes to be one of ${allowed.join(' ')}, received ${c},${p}`)
      assert.ok(p >= committed && c >= committed, `stroke ${committed} was saved, which also covers add ${committed}; received adds=${c} strokes=${p}`)
      if (end) assert.equal(`${c},${p}`, '2,2')
      await after.close(); return end
    })
  })

  check('a failed journal write stops the supervisor and it never reports saved after', { ms: 60000 }, async w => {
    // A file size limit makes writes fail for real once the journal reaches it.
    let s = w.open({ wrap: (bin, args) => ['/bin/sh', ['-c', 'ulimit -f 128; exec "$0" "$@"', bin, ...args]] })
    await s.mount('canvas', 'pencils')
    const points = Array.from({ length: 300 }, (_, i) => [i + 0.5, i])
    let saved = 0, stopped = false
    for (let i = 0; i < 200; i++) {
      const r = await s.trySend('canvas', 'stroke/create', { ...mark(i), points })
      if (!r) { stopped = true; break }
      if (r.saved) { assert.equal(val(r).revision, saved + 1, `saved after a failure: ${short(r)}`); saved++ } else { stopped = 'unsaved'; break }
    }
    assert.ok(stopped, 'expected writes to fail under the file size limit; 200 large strokes were all saved')
    if (stopped === 'unsaved') { const late = await s.trySend('canvas', 'stroke/create', mark()); assert.ok(!late?.saved, `reported saved after a failed write: ${short(late)}`) }
    const e = await Promise.race([s.exited, new Promise(r => setTimeout(r, 5000, null))])
    assert.ok(e, 'expected the supervisor to stop after a failed write, it is still running')
    assert.notEqual(e.code, 0, `expected an abnormal exit, received ${JSON.stringify(e)}`)
    assert.ok(saved > 0, 'expected some strokes to fit under the limit')
    s = w.open(); const m = await s.mount('canvas', 'pencils')
    assert.ok(m.revision >= saved, `${saved} strokes were reported saved, reopened at ${m.revision}`)
    is(await s.dispatch('canvas', 'stroke/create', mark()), { status: 'committed', revision: m.revision + 1 }, 'the project works again')
    await s.close()
  })
})
