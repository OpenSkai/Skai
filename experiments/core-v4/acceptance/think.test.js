'use strict'
const { suite, check, val, mark, refused, is, uuid, count, sleep, short, assert } = require('./lib/harness.js')
const plain = h => String(h?.handle ?? h).replace(/@\d+$/, '')
const DELAY = '2000ms'

suite('Think', () => {
  check('ask gives ok, text containing the question, revision and references', { programs: ['ledger'] }, async w => {
    const s = w.open(); await s.mount('l', 'ledger'); await s.mount('think'); const h = []
    for (let i = 0; i < 3; i++) h.push(val(await s.dispatch('l', 'put', { key: `${i}`, to: i })).handle)
    const r = await s.dispatch('think', 'ask', { text: 'What is “this”?', view: 'l' }); const v = val(r)
    assert.equal(v.status, 'ok', short(r)); assert.ok(v.text.includes('What is “this”?'), short(r)); assert.equal(v.revision, 3)
    assert.deepEqual(v.references.map(plain), h.map(plain), 'references are exactly the handles in the view')
    for (const x of h) assert.ok(r.args.definition.dependencies.map(plain).includes(plain(x)), `dependencies must include ${x}, received ${short(r)}`)
    assert.equal(r.saved, true, `the view was flushed before the model call and the answer before delivery, received ${short(r)}`)
    await s.close()
  })

  check('other instances keep working while Think waits, and its view stays fixed', { programs: ['ledger'] }, async w => {
    const s = w.open({ delay: DELAY }); await s.mount('l', 'ledger'); await s.mount('canvas', 'pencils'); await s.mount('c', 'counter'); await s.mount('human'); await s.mount('think')
    const h1 = val(await s.dispatch('l', 'put', { key: 'a', to: 1 })).handle
    let done = false; const id = uuid(); const asked = s.dispatch('think', 'ask', { text: 'slow', view: 'l' }, id).then(r => { done = true; return r }); asked.catch(() => {})
    const h2 = val(await s.dispatch('l', 'put', { key: 'b', to: 2 })).handle // the viewed instance itself changes
    is(await s.dispatch('canvas', 'stroke/create', mark()), { status: 'committed', revision: 1 }, 'a stroke during Think')
    is(await s.dispatch('c', 'add', { by: 1 }), { status: 'accepted', revision: 1, total: 1 }, 'an add during Think')
    assert.equal(await count(s, 'l'), 2, 'Human during Think')
    assert.equal(done, false, 'expected all of that to finish before a 2 s Think')
    const r = await asked; assert.equal(val(r).revision, 1, short(r)); assert.deepEqual(val(r).references.map(plain), [plain(h1)])
    const deps = r.args.definition.dependencies.map(plain); assert.ok(deps.includes(plain(h1)) && !deps.includes(plain(h2)), `dependencies must be the view at arrival, received ${short(r)}`)
    is(await s.dispatch('think', 'ask', { text: 'slow', view: 'l' }, id), val(r), 'a retry after more changes keeps the original view')
    await s.close()
  })

  check('the view is captured when the request arrives, not when it starts', async w => {
    const s = w.open({ delay: '800ms' }); await s.mount('canvas', 'pencils'); await s.mount('think')
    // All sent back to back: the second question may have to wait its turn.
    const a = s.trySend('think', 'ask', { text: 'one', view: 'canvas' }), b = s.trySend('think', 'ask', { text: 'two', view: 'canvas' })
    const c = s.trySend('canvas', 'stroke/create', mark())
    is(await c, { status: 'committed', revision: 1 }, 'stroke')
    for (const p of [a, b]) { const r = await p; assert.deepEqual([val(r)?.status, val(r)?.revision, val(r)?.references], ['ok', 0, []], `asked before the stroke, received ${short(r)}`) }
    await s.close()
  })

  check('a retry while the model call is running gets the same eventual result, from one call', async w => {
    const s = w.open({ delay: DELAY }); await s.mount('think'); await s.mount('c', 'counter'); const id = uuid(); const args = { text: 'once', view: 'c' }
    const t = Date.now(); const first = s.trySend('think', 'ask', args, id); await sleep(300); await s.dispatch('c', 'add', { by: 1 })
    const retry = s.trySend('think', 'ask', args, id); retry.catch(() => {})
    const r = await first; assert.equal(val(r).status, 'ok', `a running call is not interrupted, received ${short(r)}`)
    const second = await Promise.race([retry, sleep(1200).then(() => null)])
    if (second) is(second, val(r), 'the overlapping retry'); else w.note('ambiguous: the overlapping retry line got no reply of its own')
    assert.ok(Date.now() - t < 3800, `expected one 2 s call, both answers took ${Date.now() - t} ms`)
    is(await s.dispatch('think', 'ask', args, id), val(r), 'a later retry'); await s.close()
  })

  check('a call in flight at a kill is interrupted, finally; a new id asks again', async w => {
    const args = { text: 'lost', view: 'c' }, id = uuid(); let s = w.open({ delay: '30s' }); await s.mount('c', 'counter'); await s.mount('think'); await s.dispatch('c', 'add', { by: 1 })
    const p = s.trySend('think', 'ask', args, id, 60000); await sleep(1000); await s.kill(); assert.equal(await p, null)
    for (let i = 0; i < 2; i++) {
      // With a 30 s delay, a repeated model call could not answer in time.
      s = w.open({ delay: '30s' }); await s.mount('c', 'counter'); await s.mount('think')
      for (let k = 0; k < 2; k++) is(await s.dispatch('think', 'ask', args, id, 8000), { status: 'interrupted' }, `restart ${i + 1}, retry ${k + 1}`)
      await s.kill()
    }
    s = w.open(); assert.equal((await s.mount('c', 'counter')).revision, 1); await s.mount('think')
    const r = await s.dispatch('think', 'ask', args); assert.equal(val(r).status, 'ok', `a new id, received ${short(r)}`); await s.close()
  })

  check('a finished answer is returned after a restart without a second model call', async w => {
    const args = { text: 'kept', view: 'c' }, id = uuid(); let s = w.open(); await s.mount('c', 'counter'); await s.mount('think')
    const r = await s.dispatch('think', 'ask', args, id); await s.kill()
    s = w.open({ delay: '30s' }); await s.mount('c', 'counter'); await s.dispatch('c', 'add', { by: 1 }); await s.mount('think')
    is(await s.dispatch('think', 'ask', args, id, 8000), val(r), 'after a kill'); await s.kill()
  })

  check('view is optional, and naming something unmounted is refused', async w => {
    const s = w.open(); await s.mount('think'); await s.mount('human')
    const r = await s.dispatch('think', 'ask', { text: 'no view' }); assert.equal(val(r).status, 'ok', short(r)); assert.ok(val(r).text.includes('no view')); assert.deepEqual(val(r).references ?? [], [])
    for (const [t, op, text] of [['think', 'ask', 'x'], ['human', 'eval', 'count()']]) { const q = await s.dispatch(t, op, { text, view: 'nobody' }); assert.ok(refused(q), `${t} with an unmounted view: expected a refusal, received ${short(q)}`) }
    await s.close()
  })
})
