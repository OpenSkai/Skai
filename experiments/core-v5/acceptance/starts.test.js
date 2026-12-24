'use strict'
const { suite, check, val, ok, until, uuid, sleep, short, assert, add, persist, create, call, sub, start, flush, fail } = require('./lib/harness.js')
const open = async (w, o) => { const s = w.open(o); await s.mount('think'); await s.mount('n', 'counter'); await s.mount('w', 'wired', { brain: 'think' }); await s.mount('top', 'outer', { inner: 'w', tally: 'n' }); return s }
const got = async (s, t = 'w') => ok(await s.dispatch(t, 'show')).values.filter(v => v?.got).map(v => v.got)
const wait = (s, n = 1, t = 'w', ms = 6000) => until(async () => { const g = await got(s, t); return g.length >= n && g }, `${n} delivered result(s) in ${t}`, ms)
const ask = (text, view) => start('brain', 'ask', { text }, view)

suite('work that leaves Skai', () => {
  check('a start runs after the commit; its result arrives once as a new request to `then`, naming the request that asked', async w => {
    let s = await open(w); const r = await s.run('w', [persist('q'), ask('What is “this”?', ['self'])]); const v = ok(r)
    const g = await wait(s); assert.deepEqual(Object.keys(g[0]).sort(), ['result', 'start']); assert.equal(g[0].start, v.handle, 'start is the handle of the request that asked')
    const a = g[0].result; assert.equal(a.status, 'ok', short(a)); assert.ok(a.text.includes('What is “this”?')); assert.deepEqual(Object.values(a.revisions), [1], short(a))
    const seen = (await s.look('w')).w; assert.deepEqual(a.references, [seen.changes[0].handle], 'references lists the handles in the view')
    await sleep(200); assert.equal((await got(s)).length, 1); await s.close()
    for (let i = 0; i < 2; i++) { s = await open(w); await sleep(150); assert.deepEqual(await got(s), g, 'exactly once across restarts'); await s.close() }
  })
  check('the request that starts work replies without waiting for it, and its instance keeps working', async w => {
    const s = await open(w, { delay: '1500ms' }); const t = Date.now(); ok(await s.run('w', [persist('q'), ask('slow', ['self'])])); for (let i = 0; i < 5; i++) ok(await s.run('w', [persist(i)]))
    assert.equal((await got(s)).length, 0, 'the answer should still be out'); assert.ok(Date.now() - t < 1400, `six requests took ${Date.now() - t} ms, as long as Think`)
    const [g] = await wait(s); assert.deepEqual(Object.values(g.result.revisions), [1], 'the view was fixed at the commit, not when the answer came'); await s.close()
  })
  check('the view of a start is fixed when it commits: it includes the whole request, and nothing later', async w => {
    const s = await open(w, { delay: '500ms' }); ok(await s.run('w', [create('kid', 'counter'), ask('q', ['self', 'kid']), persist('after the start'), call('kid', ...add(1))])); ok(await s.run('w', [persist('later'), call('kid', ...add(1))]))
    const [g] = await wait(s); assert.deepEqual(Object.values(g.result.revisions), [1, 1], short(g)); assert.equal(g.result.references.length, 2, short(g)); await s.close()
  })
  check('nothing starts when the request does not commit', async w => {
    let s = await open(w)
    for (const bad of [{ throw: 'x' }, { silent: true }, { twice: true }, { exit: true }]) { assert.equal(val(await s.run('w', [ask('no'), persist(1), bad])).status, 'failed'); assert.equal(val(await s.run('top', [sub('inner', [ask('no'), persist(1)]), bad])).status, 'failed') }
    assert.equal(val(await s.run('w', [ask('no'), persist(1)], fail)).status, 'failed')
    const quiet = async when => { await sleep(400); assert.deepEqual(ok(await s.dispatch('w', 'show')).values, [], `${when}: nothing should have been recorded or delivered`) }
    await quiet('in process'); await s.close(); s = await open(w); await quiet('after a restart'); await s.close()
  })
  check('a start from a core lower in the tree returns to that core', async w => {
    const s = await open(w); ok(await s.run('top', [persist('t'), sub('inner', [persist('i'), ask('deep', ['self'])]), call('tally', ...add(1))])); const g = await wait(s)
    assert.equal(g[0].result.status, 'ok'); assert.equal((await got(s, 'top')).length, 0); assert.deepEqual(await s.revs('top', 'n', 'w'), [1, 1, 2]); await s.close()
  })
  check('a sent start without a result is delivered on open as interrupted, once, and never sent again', async w => {
    let s = await open(w, { delay: '30s' }); const id = uuid(); const steps = [persist('q'), ask('lost', ['self'])]; const first = await s.run('w', steps, undefined, { id }); ok(first); await sleep(600); assert.equal((await got(s)).length, 0); await s.kill()
    for (let i = 0; i < 2; i++) {
      s = await open(w, { delay: '30s' }); const g = await wait(s, 1, 'w', 8000); assert.deepEqual(g, [{ start: val(first).handle, result: { status: 'interrupted' } }]); assert.deepEqual((await s.run('w', steps, undefined, { id })).args, first.args, 'retrying the request returns its original reply'); await sleep(200); assert.equal((await got(s)).length, 1); await s.kill()
    }
    s = await open(w); ok(await s.run('w', [ask('new id')])); const g = await wait(s, 2); assert.equal(g[1].result.status, 'ok', 'a new request asks again'); await s.close()
  })
  check('a commit with a start in it is always flushed', async w => {
    const s = await open(w, { delay: '30s' }); await s.run('top', [persist('unflushed')]); const r = await s.run('w', [ask('q')]); ok(r); if (!r.saved) w.note('ambiguous: the reply to a request with a start is sent before its flush')
    await sleep(300); await s.kill() // the crash checks cover power loss
    const t = await open(w, { delay: '30s' }); assert.deepEqual(await t.revs('top'), [1]); await wait(t); await t.kill()
  })
  check('retrying a request whose start is running does not start it again', async w => {
    const s = await open(w, { delay: '600ms' }); const id = uuid(), steps = [persist('q'), ask('once', ['self'])]; const a = await s.run('w', steps, undefined, { id }), b = await s.run('w', steps, undefined, { id }); assert.deepEqual(b.args, a.args); await wait(s); await sleep(1000); assert.equal((await got(s)).length, 1); await s.close()
  })
  check('a core that throws on a result keeps nothing and does not take the supervisor down', async w => {
    // `tree` cannot throw in `got`, so break the program between runs.
    const fs = require('node:fs'), file = `${w.programs}/wired/core.js`; let s = await open(w, { delay: '30s' }); ok(await s.run('w', [persist('q'), ask('x')])); await sleep(300); await s.kill()
    const good = fs.readFileSync(file, 'utf8'); fs.writeFileSync(file, good.replace("event.op === 'got' ? {", "event.op === 'got' ? { do: [{ persist: 'half' }, { throw: 'cannot take it' }] } : event.op === 'never' ? {"))
    s = await open(w); await sleep(400); assert.deepEqual(ok(await s.dispatch('w', 'show')).values, ['q'], 'a failed delivery records nothing'); assert.equal(val(await s.dispatch('n', ...add(1))).status, 'accepted'); await s.close()
    fs.writeFileSync(file, good); s = await open(w); await sleep(400); w.note(`ambiguous: after a delivery that failed, a fixed program ${(await got(s)).length ? 'gets the result on the next open' : 'never gets the result'}`); await s.close()
  })
})

suite('telling the host', () => {
  const rev = (m, ...names) => { for (const n of names) if (n in m.revisions) return m.revisions[n] }
  check('changed follows the reply, names the top-level instance and gives revisions', async w => {
    const s = await open(w); await s.mount('t', 'tree'); s.stream.length = 0
    const r = await s.run('t', [persist(1), create('kid', 'counter'), call('kid', ...add(1))]); await until(() => s.changed.length, 'a changed message')
    const m = s.changed[0]; assert.equal(m.name, 't'); assert.ok(s.stream.indexOf(m) > s.stream.indexOf(r), 'changed comes after the reply'); assert.equal(rev(m, 't', 'self'), 1, short(m)); assert.equal(rev(m, 't/kid', 'kid'), 1, short(m)); assert.equal(m.saved, false, 'nothing was flushed')
    s.changed.length = 0; await s.run('t', [persist(2)], flush); await until(() => s.changed.length, 'a changed message'); assert.equal(s.changed[0].saved, true)
    s.changed.length = 0; await s.dispatch('t/kid', ...add(1)); await until(() => s.changed.length, 'a changed message'); assert.equal(s.changed[0].name, 't', 'a child is reported under its owner'); assert.equal(rev(s.changed[0], 't/kid', 'kid'), 2); await s.close()
  })
  check('changed names every top-level instance a tree changed', async w => {
    const s = await open(w); await s.run('top', [call('tally', ...add(1)), sub('inner', [persist(1)])]); await until(() => ['n', 'w'].every(n => s.changed.some(m => m.name === n)), 'changed for n and w'); assert.equal(rev(s.changed.find(m => m.name === 'n'), 'n', 'self'), 1); await s.close()
  })
  check('no changed message for reads, refusals, failures or retries', async w => {
    const s = await open(w); const id = uuid(); await s.run('w', [persist(1)], undefined, { id }); await until(() => s.changed.length, 'the first'); await sleep(100); s.changed.length = 0
    await s.run('w', [persist(1)], undefined, { id }); await s.dispatch('w', 'show'); await s.dispatch('w', 'none'); await s.run('w', [persist(2), { throw: 'x' }]); await s.run('w', [persist(2)], fail); await s.look('w'); await sleep(200)
    assert.deepEqual(s.changed, []); await s.close()
  })
  check('an answer that arrives later is announced', async w => {
    const s = await open(w, { delay: '300ms' }); await s.run('w', [persist('q'), ask('x')]); const m = await until(() => s.changed.find(m => rev(m, 'w', 'self') === 2), 'changed for the answer'); assert.equal(m.name, 'w'); assert.equal((await got(s)).length, 1); await s.close()
  })
})
