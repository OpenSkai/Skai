'use strict'
const { suite, check, everyStep, finished, heavy, val, ok, is, same, refused, until, uuid, sleep, short, assert, fs, mark, add, persist, create, read, call, sub, start, flush } = require('./lib/harness.js')

// Mounts a set of instances; false if the supervisor was killed meanwhile.
const mountAll = async (s, list) => { for (const [name, program, bind] of list) { const r = await s.send('mount', { name, program, ...(bind && { with: bind }) }); if (!r) return false; assert.equal(val(r).status, 'mounted', short(r)); assert.equal(val(r).copy, 'ok', `only Skai wrote the project files, received ${short(r)}`) } return true }
const family = [['think', 'think'], ['w', 'wired', { brain: 'think' }], ['n', 'counter'], ['top', 'outer', { inner: 'w', tally: 'n' }]]
// Two requests that each change several instances: one flushed, one not.
const big = { do: [persist('r1'), create('kid', 'tree'), sub('kid', [persist('k1'), create('g', 'counter'), call('g', ...add(3))]), call('tally', ...add(5)), sub('inner', [persist('i1')]), persist('r2')], end: flush }
const small = { do: [persist('u'), call('tally', ...add(1)), sub('kid', [call('g', ...add(1))])] }

for (const lose of [false, true]) suite(`kill at every step${lose ? ' with -lose-unflushed' : ''}`, () => {
  check('a request over several instances happened entirely or not at all, and its retry is exact', { ms: 170000 }, async w => {
    const last = await everyStep(async n => {
      const x = w.child(), ids = [uuid(), uuid()], seen = []; let s = x.open({ crashAt: n, lose })
      if (await mountAll(s, family)) for (const [i, q] of [big, small].entries()) { const r = await s.trySend('top', 'run', q, { id: ids[i] }); if (!r) break; ok(r); seen[i] = r }
      const end = await finished(s); s.sound(); if (seen[0]) assert.equal(seen[0].saved, true, short(seen[0])); if (seen[1]) assert.equal(seen[1].saved, false, short(seen[1])); if (end) assert.equal(seen.length, 2)
      const copied = fs.existsSync(x.copyPath('top')) ? x.copy('top').revision : 0
      s = x.open(); await mountAll(s, family); const at = await s.revs('top', 'top/kid', 'n', 'w'), done = [[0, null, 0, 0], [2, 1, 1, 1], [3, 1, 2, 1]].findIndex(v => JSON.stringify(v) === JSON.stringify(at))
      assert.ok(done >= 0, `expected all of a request or none of it; revisions of top, top/kid, n, w are ${short(at)}`); assert.ok(done >= 1 || !seen[0], 'a saved request was lost'); assert.ok(copied <= at[0], `the project file left Skai before the journal was flushed: file ${copied}, journal ${at[0]}`)
      if (done >= 1) { const g = ok(await s.run('top', [sub('kid', [read('g')])])).results[0].results[0]; assert.equal(g.revision, done, `the grandchild belongs to the same requests, received ${short(g)}`) }
      const final = []; for (let round = 0; round < 2; round++) for (const [i, q] of [big, small].entries()) { const r = await s.dispatch('top', 'run', q, { id: ids[i] }); ok(r, `retry of request ${i + 1}`); if (seen[i] && done > i) same(r, seen[i], `retry of request ${i + 1}`); if (final[i]) same(r, final[i], 'second retry'); else final[i] = r }
      assert.deepEqual(await s.revs('top', 'top/kid', 'n', 'w'), [3, 1, 2, 1], 'after retries'); assert.equal(val(await s.dispatch('n', 'save')).total, 6); await s.close()
      s = x.open(); await mountAll(s, family); for (const [i, q] of [big, small].entries()) same(await s.dispatch('top', 'run', q, { id: ids[i] }), final[i], 'retry after another restart'); assert.deepEqual(await s.revs('top', 'top/kid', 'n', 'w'), [3, 1, 2, 1]); await s.close(); await x.destroy()
      return end
    }); assert.ok(last > 20, `expected at least 20 step points, the run finished with -crash-at ${last}`)
  })

  check('a start: nothing runs without its commit, one delivery with it, interrupted at worst', { ms: 170000 }, async w => {
    const kinds = {}, q = { do: [persist('q'), start('brain', 'ask', { text: 'why?' }, ['self'])] }, mounts = family.slice(0, 2)
    const values = async s => ok(await s.dispatch('w', 'show')).values, got = v => v.filter(x => x?.got).map(x => x.got)
    await everyStep(async n => {
      const x = w.child(), id = uuid(); let s = x.open({ crashAt: n, lose }), first = null, delivered = false
      if (await mountAll(s, mounts) && (first = await s.trySend('w', 'run', q, { id }))) { ok(first); await until(() => s.exit || s.changed.some(m => m.name === 'w' && Object.values(m.revisions).includes(2)), 'an answer or a kill') }
      const end = await finished(s); s.sound(); delivered = s.changed.some(m => Object.values(m.revisions).includes(2)); if (end) assert.ok(first && delivered)
      s = x.open(); await mountAll(s, mounts); const early = await values(s); if (first?.saved) assert.ok(early.length, 'a saved request was lost')
      if (!early.length) { await sleep(60); assert.deepEqual(await values(s), [], 'something started without a commit') }
      const r = await s.dispatch('w', 'run', q, { id }); ok(r); if (first && early.length) same(r, first, 'retry')
      const [g] = await until(async () => { const g = got(await values(s)); return g.length && g }, 'the delivery'); await sleep(60); const all = await values(s); assert.equal(all.length, 2, `expected the question and one delivery, received ${short(all)}`); assert.equal(g.start, val(r).handle)
      assert.ok(['ok', 'interrupted'].includes(g.result.status), short(g)); if (g.result.status === 'interrupted') assert.deepEqual(g.result, { status: 'interrupted' }); else { assert.ok(g.result.text.includes('why?')); assert.deepEqual(Object.values(g.result.revisions), [1]) }
      if (delivered || !early.length) assert.equal(g.result.status, 'ok', delivered ? 'a delivered result was flushed first, so it cannot become interrupted' : 'nothing had been sent'); const kind = delivered ? 'delivered' : early.length ? g.result.status : 'ran again'; kinds[kind] = (kinds[kind] || 0) + 1
      await s.close(); s = x.open(); await mountAll(s, mounts); await sleep(40); assert.deepEqual(await values(s), all, 'final across another restart'); await s.close(); await x.destroy(); return end
    }); assert.ok(kinds.interrupted && kinds.delivered && kinds['ran again'], `expected kills before the commit, while sent and after delivery; received ${JSON.stringify(kinds)}`)
  })
})

suite('kill at every step of real work', () => {
  const talk = v => ({ conversation: 'talk', ...v }), note = id => ({ id, text: id, width: 50, height: 20 })
  check('pencils: a note, a strike and a stroke are each all or nothing, and an answer arrives at most once', { ms: 170000 }, async w => {
    const list = [['open', talk({})], ['note', talk(note('a'))], ['strike', talk({ id: 'a', mark: mark() })], ['ask', talk(note('q'))]], names = ['canvas/strokes', 'canvas/talk'], mounts = [['think', 'think'], ['canvas', 'pencils', { think: 'think' }]]
    const look = async s => { const out = []; for (const n of names) out.push((await s.revs(n))[0] === null ? [] : (await s.look(n))[n].values); return out }
    const answered = v => JSON.stringify(v).includes('"q/answer"')
    // One undisturbed run gives the states a prefix may be in.
    const ref = w.child(), r = ref.open(); await mountAll(r, mounts); const states = [await look(r)]; for (const [op, v] of list) { assert.ok(!refused(await r.dispatch('canvas', op, v)), op); if (op !== 'ask') states.push(await look(r)) } await until(async () => answered(await look(r)), 'an answer'); const full = await look(r); await r.close()
    await everyStep(async n => {
      const x = w.child(), ids = list.map(uuid), seen = []; let s = x.open({ crashAt: n, lose: n % 2 === 0 })
      if (await mountAll(s, mounts)) for (const [i, [op, v]] of list.entries()) { const r = await s.trySend('canvas', op, v, { id: ids[i] }); if (!r) break; assert.ok(!refused(r), short(r)); seen[i] = r; if (op === 'ask') await until(() => s.exit || s.changed.length >= 1 && s.changed.filter(m => m.name === 'canvas').length >= 4, 'an answer or a kill', 2000).catch(() => {}) }
      const end = await finished(s); s.sound(); s = x.open(); await mountAll(s, mounts); const at = await look(s)
      if (!at[1].some(v => JSON.stringify(v).includes('"q"'))) assert.ok(states.some(v => JSON.stringify(v) === JSON.stringify(at)), `expected one of the states between requests, received ${short(at)}`); if (seen[2]?.saved) assert.equal(at[0].length, 1, 'a saved strike was lost')
      for (const [i, [op, v]] of list.entries()) { const r = await s.dispatch('canvas', op, v, { id: ids[i] }); assert.ok(!refused(r), `retry of ${op}: ${short(r)}`); if (seen[i]?.saved) same(r, seen[i], `retry of ${op}`) }
      await sleep(150); const now = await look(s); assert.equal(now[0].length, 1); if (answered(now)) {
        // A question sent just before the kill may come back interrupted. Only the answer's words may then differ.
        const words = v => v.replace(/"text":"[^"]*interrupted[^"]*"/, '"text":"q (seen 4 changes)"')
        assert.equal(words(JSON.stringify(now)), JSON.stringify(full), 'the same requests give the same paper')
      } await s.close(); s = x.open(); await mountAll(s, mounts); await sleep(30); assert.deepEqual(await look(s), now, 'nothing changes on another restart'); await s.close(); await x.destroy(); return end
    })
  })
  // One journal survives a kill at step 1, then 2, then 3… while the host retries the
  // same ids. This also kills recovery and redelivery.
  check('one project killed over and over, including during recovery, converges to exactly once', { ms: 170000 }, async w => {
    const work = [big, small, { do: [sub('inner', [persist('i2'), start('brain', 'ask', { text: 'again?' }, ['self'])]), call('tally', ...add(1))] }].map(q => ({ q, id: uuid(), saved: null })); let answer = null, n = 0
    for (let end = false; !end;) {
      n++; assert.ok(n < 1500, 'expected -crash-at N to pass the end of the run'); const s = w.open({ crashAt: n, lose: n % 2 === 0 })
      try { end = await heavy(async () => {
        if (await mountAll(s, family)) { let r; for (const x of work) { r = await s.trySend('top', 'run', x.q, { id: x.id }); if (!r) break; ok(r); if (x.saved) same(r, x.saved, 'a saved reply'); if (r.saved) x.saved = r }
          if (r) for (let i = 0; i < 40; i++) { const v = await s.trySend('w', 'show'); if (!v) break; const g = val(v).values.filter(x => x?.got); assert.ok(g.length <= 1, `delivered twice: ${short(g)}`); if (g[0] && v.saved) { if (answer) assert.deepEqual(g[0], answer, 'a saved answer changed'); answer = g[0] } if (g[0]) break; await sleep(10) } }
        return finished(s)
      }); s.sound(); w.runs.pop() } catch (e) { e.message = `with -crash-at ${n}: ${e.message}`; e.run = s; throw e }
    }
    const s = w.open(); await mountAll(s, family); await sleep(100); assert.deepEqual(await s.revs('top', 'top/kid', 'n', 'w'), [3, 1, 3, 3]); assert.equal(val(await s.dispatch('n', 'save')).total, 7); await s.close()
  })
})
