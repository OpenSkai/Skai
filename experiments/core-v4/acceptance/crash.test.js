'use strict'
const { suite, check, everyStep, finished, val, mark, is, recorded, uuid, count, short, assert, fs } = require('./lib/harness.js')

for (const lose of [false, true]) suite(`kill at every step${lose ? ' with -lose-unflushed' : ''}`, () => {
  check('a saved stroke: reopens, applies exactly once, keeps its original revision', { ms: 200000 }, async w => {
    const last = await everyStep(async n => {
      const x = w.child(); const id = uuid(), next = uuid()
      let s = x.open({ crashAt: n, lose }); let first = null
      if (await s.send('mount', { name: 'canvas', program: 'pencils' })) first = await s.trySend('canvas', 'stroke/create', mark(), id)
      const end = await finished(s); s.sound()
      if (end) assert.ok(first, 'a run that finished must have replied')
      if (first) { is(first, { status: 'committed', revision: 1 }, 'first reply'); assert.equal(first.saved, true, `a committed stroke is saved, received ${short(first)}`) }

      const copied = fs.existsSync(x.copyPath('canvas')) ? x.copy('canvas').revision : 0
      s = x.open(); const at = await s.mount('canvas', 'pencils')
      assert.ok(copied <= at.revision, `the project file left Skai before the journal was flushed: file revision ${copied}, journal ${at.revision}`)
      assert.ok(at.revision === 1 || (at.revision === 0 && !first), `reopened at revision ${at.revision}; the reply before the kill was ${short(first)}`)
      assert.equal(at.copy, 'ok', 'only Skai wrote the project file')
      await s.mount('human')
      recorded(await s.dispatch('canvas', 'stroke/create', mark(), id), 1, 'retry')
      const again = await s.dispatch('canvas', 'stroke/create', mark(), id); recorded(again, 1, 'second retry')
      assert.equal(await count(s, 'canvas'), 1, 'after retries')
      is(await s.dispatch('canvas', 'stroke/create', mark(1), next), { status: 'committed', revision: 2 }, 'a new stroke')
      recorded(await s.dispatch('canvas', 'stroke/create', mark(), id), 1, 'retry after another stroke')
      await s.close()
      assert.deepEqual(x.copy('canvas'), { instance: 'canvas', program: 'pencils', revision: 2, changes: [mark(0), mark(1)] })

      s = x.open(); assert.deepEqual(await s.mount('canvas', 'pencils'), { status: 'mounted', revision: 2, copy: 'ok' })
      recorded(await s.dispatch('canvas', 'stroke/create', mark(), id), 1, 'retry after another restart')
      is(await s.dispatch('canvas', 'stroke/create', mark(1), next), { status: 'committed', revision: 2 }, 'the second stroke, retried')
      await s.close()
      return end
    })
    // Append, sync, program messages, replies and the rename each have a point before and after.
    assert.ok(last > 14, `expected at least 14 step points for a mount, one stroke and a close; the run finished with -crash-at ${last}`)
  })

  check('several counter adds then a save: exactly once, in order, nothing saved is lost', { ms: 240000 }, async w => {
    const by = [1, 2, 4], totals = [1, 3, 7]
    await everyStep(async n => {
      const x = w.child(); const ids = by.map(uuid), saveID = uuid(); const seen = []
      let s = x.open({ crashAt: n, lose }); let save = null
      if (await s.send('mount', { name: 'c', program: 'counter' })) {
        for (const [i, b] of by.entries()) { const r = await s.trySend('c', 'add', { by: b }, ids[i]); if (!r) break; is(r, { status: 'accepted', revision: i + 1, total: totals[i] }, `add ${i + 1}`); assert.equal(r.saved, false, `nothing was flushed yet, received ${short(r)}`); seen[i] = r }
        if (seen.length === 3) { save = await s.trySend('c', 'save', {}, saveID); if (save) { is(save, { status: 'flushed', total: 7 }, 'save'); assert.equal(save.saved, true, short(save)) } }
      }
      const end = await finished(s); s.sound(); if (end) assert.ok(save, 'a run that finished must have replied')

      s = x.open(); const m = await s.mount('c', 'counter'); await s.mount('human')
      assert.ok(m.revision <= 3 && (!save || m.revision === 3), `reopened at revision ${m.revision}; save had replied ${short(save)}`)
      for (let round = 1; round <= 2; round++) for (const [i, b] of by.entries()) {
        const r = await s.dispatch('c', 'add', { by: b }, ids[i]); recorded(r, i + 1, `retry ${round} of add ${i + 1} (reopened at ${m.revision})`)
        if ('total' in val(r)) assert.equal(val(r).total, totals[i], `retry ${round} of add ${i + 1}: total, received ${short(r)}`)
      }
      assert.equal(await count(s, 'c'), 3, 'after retries')
      const r = await s.dispatch('c', 'save', {}, saveID); is(r, { status: 'flushed', total: 7 }, 'save retried')
      const f = await s.dispatch('c', 'save', {}); is(f, { status: 'flushed', total: 7 }, 'a fresh save'); assert.equal(f.saved, true)
      await s.close(); assert.deepEqual(x.copy('c'), { instance: 'c', program: 'counter', revision: 3, changes: x.copy('c').changes })
      assert.equal(x.copy('c').changes.length, 3)
      s = x.open(); assert.deepEqual(await s.mount('c', 'counter'), { status: 'mounted', revision: 3, copy: 'ok' })
      for (const [i, b] of by.entries()) recorded(await s.dispatch('c', 'add', { by: b }, ids[i]), i + 1, `add ${i + 1} after another restart`)
      is(await s.dispatch('c', 'add', { by: 8 }), { status: 'accepted', revision: 4, total: 15 }, 'a new add'); await s.close()
      return end
    })
  })

  check('a Think question: answered, run again, or finally interrupted, and never a second answer', { ms: 240000 }, async w => {
    const kinds = {}
    await everyStep(async n => {
      const x = w.child(); const id = uuid(), args = { text: 'why is the sky blue', view: 'c' }
      let s = x.open({ crashAt: n, lose }); let first = null
      const go = async () => {
        for (const [name, p] of [['c', 'counter'], ['think', 'think']]) if (!await s.send('mount', { name, program: p })) return
        if (!await s.trySend('c', 'add', { by: 5 })) return
        first = await s.trySend('think', 'ask', args, id)
      }
      await go(); const end = await finished(s); s.sound()
      if (end) assert.ok(first, 'a run that finished must have replied')
      if (first) { assert.equal(val(first).status, 'ok', short(first)); assert.equal(first.saved, true, `the answer and its view were flushed before delivery, received ${short(first)}`) }

      s = x.open(); const m = await s.mount('c', 'counter'); await s.mount('think')
      const r = await s.dispatch('think', 'ask', args, id); const v = val(r)
      assert.ok(v.status === 'ok' || v.status === 'interrupted', `expected ok or interrupted, received ${short(r)}`)
      if (first) assert.deepEqual(v, val(first), 'the retry must return the delivered answer')
      if (v.status === 'interrupted') { assert.deepEqual(v, { status: 'interrupted' }); assert.equal(m.revision, 1, 'the add was logged before the model call, so it must have been flushed with it') }
      else { assert.ok(v.text.includes(args.text), short(v)); assert.equal(v.revision, first ? 1 : v.revision); assert.equal(v.references.length, v.revision, short(v)) }
      is(await s.dispatch('think', 'ask', args, id), v, 'asked again with the same id')
      kinds[first ? 'delivered' : v.status] = (kinds[first ? 'delivered' : v.status] || 0) + 1
      await s.close()
      s = x.open(); await s.mount('c', 'counter'); await s.mount('think')
      is(await s.dispatch('think', 'ask', args, id), v, 'the answer is final across another restart')
      const fresh = val(await s.dispatch('think', 'ask', args)); assert.equal(fresh.status, 'ok', `a new id asks again, received ${short(fresh)}`)
      await s.close(); return end
    })
    assert.ok(kinds.interrupted && kinds.ok && kinds.delivered, `expected some kills to give each of: not yet sent (run again), interrupted, delivered; received ${JSON.stringify(kinds)}`)
  })

  // One journal survives a kill at step 1, then 2, then 3… while the host retries the same ids.
  // This also kills recovery itself.
  check('one project killed over and over, including during recovery, converges to exactly-once', { ms: 240000 }, async w => {
    const strokes = [0, 1, 2].map(i => ({ id: uuid(), i })), adds = [1, 2, 4].map(by => ({ id: uuid(), by })), ask = uuid()
    const floor = { p: 0, c: 0 }; let answer = null, n = 0
    const revs = new Map()
    const note = (r, k, id) => {
      const rev = val(r).revision
      if (revs.get(id)?.saved) assert.equal(rev, revs.get(id).rev, `${k}: a saved change must keep its revision, received ${short(r)}`)
      if (r.saved) { floor[k] = Math.max(floor[k], rev); revs.set(id, { rev, saved: true }) }
    }
    const session = async s => {
      for (const [name, program] of [['p', 'pencils'], ['c', 'counter'], ['think', 'think']]) {
        const r = await s.send('mount', { name, program }); if (!r) return false
        assert.equal(val(r).status, 'mounted', short(r)); assert.equal(val(r).copy, 'ok', short(r))
        if (name in floor) assert.ok(val(r).revision >= floor[name] && val(r).revision <= 3, `${name}: expected revision ${floor[name]}..3, received ${short(r)}`)
      }
      for (let k = 0; k < 3; k++) {
        let r = await s.trySend('c', 'add', { by: adds[k].by }, adds[k].id); if (!r) return false
        recorded(r, k + 1, `add ${k + 1}`); note(r, 'c', adds[k].id)
        r = await s.trySend('p', 'stroke/create', mark(k), strokes[k].id); if (!r) return false
        recorded(r, k + 1, `stroke ${k + 1}`); note(r, 'p', strokes[k].id)
      }
      const r = await s.trySend('think', 'ask', { text: 'again?', view: 'p' }, ask); if (!r) return false
      assert.ok(['ok', 'interrupted'].includes(val(r).status), short(r))
      if (answer) is(r, answer, 'the Think answer is final'); answer = val(r)
      return true
    }
    for (;;) {
      n++; assert.ok(n < 1500, 'expected -crash-at N to pass the end of the run')
      const s = w.open({ crashAt: n, lose })
      try { await session(s); const end = await finished(s); s.sound(); w.runs.pop(); if (end) break } catch (e) { e.message = `with -crash-at ${n}: ${e.message}`; e.run = s; throw e }
    }
    const s = w.open(); assert.equal((await s.mount('p', 'pencils')).revision, 3); assert.equal((await s.mount('c', 'counter')).revision, 3)
    is(await s.dispatch('c', 'save', {}), { status: 'flushed', total: 7 }, 'final total'); await s.close()
    assert.deepEqual(w.copy('p').changes, [mark(0), mark(1), mark(2)])
  })
})
