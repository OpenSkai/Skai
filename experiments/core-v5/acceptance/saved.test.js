'use strict'
const { suite, check, everyStep, finished, val, ok, short, assert, add, persist, flush, sleep } = require('./lib/harness.js')
const failLimit = 128

suite('the meaning of saved', () => {
  // Every saved:true reply names revisions it depends on. After a power loss at any
  // step, no instance may have fallen below them.
  check('nothing a saved:true reply or changed message depends on is lost, whichever instance flushed it', { ms: 170000 }, async w => {
    let trues = 0
    await everyStep(async n => {
      const x = w.child(), s = x.open({ crashAt: n, lose: true }), floor = { a: 0, b: 0, t: 0 }, why = {}, top = { a: 0, b: 0, t: 0 }
      const claim = (r, need) => { if (r?.saved) { trues++; for (const [k, v] of Object.entries(need)) if (v > floor[k]) { floor[k] = v; why[k] = short(r) } } return r }
      const does = (k, r) => { if (r) top[k]++; return claim(r, { [k]: top[k] }) }
      const grow = async (k, end) => does(k, await (k === 't' ? s.trySend('t', 'run', { do: [persist(1)], end }) : s.trySend(k, ...add(1))))
      await (async () => {
        for (const [name, program] of [['a', 'counter'], ['b', 'counter'], ['t', 'tree'], ['human', 'human']]) if (!await s.send('mount', { name, program })) return
        if (!await grow('a') || !await grow('b')) return
        if (!claim(await s.trySend('human', 'eval', { text: 'count()' }, { view: ['a'] }), { a: 1 })) return // reading unflushed state is not saved either
        const save = await s.trySend('a', 'save'); if (!save) return; assert.equal(save.saved, true, short(save)); claim(save, { a: 1, b: 1 })
        if (!await grow('b')) return; const f = await grow('t', flush); if (!f) return; assert.equal(f.saved, true, short(f)); claim(f, { b: 2 })
        if (!await grow('a') || !await s.send('unmount', { name: 'a' })) return; if (!claim(await s.send('mount', { name: 'a', program: 'counter' }), { a: 2 })) return
        if (!await grow('b')) return; const h = await s.send('flush', {}); if (!h) return; assert.equal(h.saved, true, short(h)); claim(h, { a: 2, b: 3, t: 1 }); await grow('a')
      })()
      const end = await finished(s); s.sound(); for (const m of s.changed) if (m.revisions[m.name] !== undefined) claim(m, { [m.name]: m.revisions[m.name] })
      const after = x.open(); for (const [k, p] of [['a', 'counter'], ['b', 'counter'], ['t', 'tree']]) { const m = await after.mount(k, p); assert.ok(m.revision >= floor[k], `${k} lost a saved change: expected at least ${floor[k]} because of ${why[k]}, reopened at ${m.revision}`); assert.equal(m.copy, 'ok', `${k}: only Skai wrote the project file`) }
      await after.close(); await x.destroy(); return end
    })
    assert.ok(trues > 0, 'expected some saved:true replies')
  })
  check('a failed journal write stops the supervisor and it never reports saved after', { ms: 60000 }, async w => {
    // A file size limit makes writes fail for real once the journal reaches it.
    let s = w.open({ wrap: (bin, args) => ['/bin/sh', ['-c', `ulimit -f ${failLimit}; exec "$0" "$@"`, bin, ...args]] }); await s.mount('t', 'tree'); const big = 'x'.repeat(4000); let saved = 0, stopped = false
    for (let i = 0; i < 100 && !stopped; i++) { const r = await s.trySend('t', 'run', { do: [persist(big)], end: flush }); if (r?.saved) { assert.equal(val(r).results[0].revision, saved + 1, short(r)); saved++ } else stopped = r ? 'unsaved' : 'gone' }
    assert.ok(stopped, 'expected writes to fail under the file size limit'); if (stopped === 'unsaved') { const late = await s.trySend('t', 'run', { do: [], end: flush }); assert.ok(!late?.saved, `reported saved after a failed write: ${short(late)}`) }
    const e = await Promise.race([s.exited, sleep(5000).then(() => null)]); assert.ok(e, 'expected the supervisor to stop, it is still running'); assert.notEqual(e.code, 0); assert.ok(saved > 0)
    s = w.open(); const m = await s.mount('t', 'tree'); assert.ok(m.revision >= saved, `${saved} reported saved, reopened at ${m.revision}`); assert.equal(ok(await s.run('t', [persist(1)], flush)).results[0].revision, m.revision + 1); await s.close()
  })
})
