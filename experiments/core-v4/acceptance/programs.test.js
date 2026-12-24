'use strict'
const { suite, check, val, mark, refused, deny, is, uuid, count, short, assert, fs, path, BIN, PROGRAMS } = require('./lib/harness.js')
const custom = require('./lib/programs.js')
const failed = (r, why) => {
  assert.equal(val(r)?.status, 'failed', `${why}: expected {"status":"failed","error"}, received ${short(r)}`)
  assert.ok(val(r).error, `${why}: a failure needs an error, received ${short(r)}`)
}

suite('shipped programs', () => {
  check('stroke/create persists, flushes, then replies committed with saved true', async w => {
    const s = w.open(); await s.mount('canvas', 'pencils')
    for (let i = 0; i < 3; i++) {
      const r = await s.dispatch('canvas', 'stroke/create', mark(i))
      is(r, { status: 'committed', revision: i + 1 }, 'stroke'); assert.equal(r.saved, true, `a committed stroke is saved, received ${short(r)}`)
    }
    await s.close()
    assert.deepEqual(w.copy('canvas').changes, [mark(0), mark(1), mark(2)])
  })
  check('pencils validates marks as experiments/core-v1 does', async w => {
    const s = w.open(); await s.mount('canvas', 'pencils')
    const bad = [{ ...mark(), color: 'red' }, { ...mark(), size: 0 }, { ...mark(), size: -1 }, { ...mark(), size: '4' }, { ...mark(), points: [[1, 2]] },
      { ...mark(), points: [] }, { ...mark(), points: [[1, 2], [3]] }, { ...mark(), points: [[1, 2], [3, 4, 5]] }, { ...mark(), points: [[1, 2], [3, null]] },
      { ...mark(), points: 'line' }, {}, { color: '#354152', size: 4 }]
    for (const v of bad) {
      const r = await s.dispatch('canvas', 'stroke/create', v)
      assert.ok(refused(r), `expected ${short(v)} to be refused, received ${short(r)}`)
    }
    is(await s.dispatch('canvas', 'stroke/create', mark()), { status: 'committed', revision: 1 }, 'a valid mark after invalid ones')
    await s.close()
    assert.deepEqual(w.copy('canvas').changes, [mark()])
  })
  check('counter add replies accepted without flushing; save flushes', async w => {
    const s = w.open(); await s.mount('c', 'counter')
    let r = await s.dispatch('c', 'add', { by: 5 }); is(r, { status: 'accepted', revision: 1, total: 5 }, 'add')
    assert.equal(r.saved, false, `an unflushed add is not saved, received ${short(r)}`)
    r = await s.dispatch('c', 'add', { by: -8 }); is(r, { status: 'accepted', revision: 2, total: -3 }, 'negative add'); assert.equal(r.saved, false, short(r))
    r = await s.dispatch('c', 'save', {}); is(r, { status: 'flushed', total: -3 }, 'save'); assert.equal(r.saved, true, `save flushes, received ${short(r)}`)
    r = await s.dispatch('c', 'add', { by: 0 }); is(r, { status: 'accepted', revision: 3, total: -3 }, 'add after save'); assert.equal(r.saved, false, short(r))
    await s.close()
  })
  check('counter add accepts only an integer', async w => {
    const s = w.open(); await s.mount('c', 'counter')
    for (const v of [{ by: 1.5 }, { by: '1' }, { by: null }, {}]) { const r = await s.dispatch('c', 'add', v); assert.ok(refused(r), `expected ${short(v)} to be refused, received ${short(r)}`) }
    is(await s.dispatch('c', 'add', { by: 2 }), { status: 'accepted', revision: 1, total: 2 }, 'after bad adds')
    await s.close()
  })
  check('human count() and value($n) read the viewed instance', async w => {
    const s = w.open(); await s.mount('canvas', 'pencils'); await s.mount('human')
    is(await s.dispatch('human', 'eval', { text: 'count()', view: 'canvas' }), { status: 'ok', revision: 0, result: 0 }, 'empty count')
    for (let i = 0; i < 3; i++) await s.dispatch('canvas', 'stroke/create', mark(i))
    is(await s.dispatch('human', 'eval', { text: 'count()', view: 'canvas' }), { status: 'ok', revision: 3, result: 3 }, 'count')
    for (const n of [1, 3]) is(await s.dispatch('human', 'eval', { text: `value($${n})`, view: 'canvas' }), { status: 'ok', revision: 3, result: mark(n - 1) }, `value($${n})`)
    for (const text of ['value($0)', 'value($4)', 'process.exit()', '']) { const r = await s.dispatch('human', 'eval', { text, view: 'canvas' }); assert.ok(refused(r), `expected ${text || 'empty text'} to be refused, received ${short(r)}`) }
    await s.close()
  })
})

suite('extension', () => {
  check('a new program is a new directory: no rebuild', { programs: ['ledger'] }, async w => {
    let s = w.open(); await s.mount('l', 'ledger')
    is({ args: { value: { ...val(await s.dispatch('l', 'put', { key: 'x', to: { deep: [1, { two: null }] } })), handle: 0 } } }, { status: 'ok', revision: 1, handle: 0, saved: true }, 'put')
    await s.dispatch('l', 'put', { key: 'y', to: 2 }); await s.dispatch('l', 'drop', { key: 'y' })
    const before = val(await s.dispatch('l', 'show', {}))
    assert.deepEqual(before.entries, { x: { to: { deep: [1, { two: null }] }, at: 1 } }); assert.equal(before.revision, 3)
    await s.close()
    s = w.open(); assert.equal((await s.mount('l', 'ledger')).revision, 3)
    const after = val(await s.dispatch('l', 'show', {}))
    assert.deepEqual(after.entries, before.entries, 'structured state after a restart')
    await s.close()
  })
  check('the supervisor has no special knowledge of a shipped program: a renamed copy behaves the same', { programs: ['ledger'] }, async w => {
    const from = path.join(PROGRAMS, 'pencils'), to = path.join(w.programs, 'zorp')
    fs.cpSync(from, to, { recursive: true, dereference: true })
    const m = JSON.parse(fs.readFileSync(path.join(from, 'program.json')))
    fs.writeFileSync(path.join(to, 'program.json'), JSON.stringify({ ...m, name: 'zorp' }))
    fs.rmSync(path.join(w.programs, 'pencils'), { recursive: true })
    const s = w.open(); await s.mount('z', 'zorp')
    const r = await s.dispatch('z', 'stroke/create', mark()); is(r, { status: 'committed', revision: 1 }, 'renamed pencils'); assert.equal(r.saved, true)
    deny(await s.ask('mount', { name: 'p', program: 'pencils' }), 'a removed program')
    await s.close()
    assert.deepEqual(w.copy('z'), { instance: 'z', program: 'zorp', revision: 1, changes: [mark()] })
  })
  check('the executable contains no shipped program or operation names', async () => {
    const bytes = fs.readFileSync(BIN)
    for (const word of ['pencils', 'stroke/create']) assert.equal(bytes.indexOf(word), -1, `found "${word}" inside ${BIN}`)
  })
  check('a change is an opaque JSON value: every JSON type survives a restart', { programs: ['ledger'] }, async w => {
    const values = [false, 0, '', [], {}, true, -1.5e-7, 9007199254740991, 1e21, 'a\u2028b <&> "q" \\ 日本 🎨', [[], [null, { a: [{}] }]], { status: 'failed', handle: 'h', value: null }, null]
    let s = w.open(); await s.mount('l', 'ledger'); await s.mount('human')
    for (const [i, v] of values.entries()) assert.equal(val(await s.dispatch('l', 'raw', { v })).revision, i + 1, `storing ${short(v)}`)
    await s.close()
    assert.deepEqual(w.copy('l').changes, values)
    s = w.open(); assert.deepEqual(await s.mount('l', 'ledger'), { status: 'mounted', revision: values.length, copy: 'ok' }); await s.mount('human')
    assert.deepEqual(val(await s.dispatch('l', 'show', {})).changes.map(c => c.value), values)
    for (const [i, v] of values.entries()) is(await s.dispatch('human', 'eval', { text: `value($${i + 1})`, view: 'l' }), { status: 'ok', revision: values.length, result: v }, `value($${i + 1})`)
    await s.close()
  })
})

suite('core events and calls', () => {
  check('restore arrives once, before anything else, with revision and {handle, value} oldest first', { programs: ['ledger'] }, async w => {
    let s = w.open(); await s.mount('l', 'ledger')
    const handles = []
    for (let i = 0; i < 4; i++) handles.push(val(await s.dispatch('l', 'raw', { v: { i } })).handle)
    let v = val(await s.dispatch('l', 'show', {}))
    assert.equal(v.restored, 0, 'an empty instance restores at revision 0')
    assert.equal(v.events[0], 'restore'); assert.equal(v.events.filter(e => e === 'restore').length, 1, short(v.events))
    await s.close()
    s = w.open(); await s.mount('l', 'ledger'); v = val(await s.dispatch('l', 'show', {}))
    assert.equal(v.restored, 4); assert.deepEqual(v.events, ['restore', 'request'])
    assert.deepEqual(v.changes, handles.map((handle, i) => ({ handle, value: { i } })), 'a recorded change keeps the handle of the request that caused it')
    await s.close()
  })
  check('ref is any string the core picks and comes back on the result; persist and flush return the documented values', { programs: ['ledger', 'reach-storage'] }, async w => {
    const s = w.open(); await s.mount('l', 'ledger'); await s.mount('r', 'reach-storage')
    assert.equal(val(await s.dispatch('l', 'keep', { key: 'a', to: 1 })).status, 'ok') // ledger throws on a wrong ref or flush result
    is(await s.dispatch('r', 'call', { target: 'storage', op: 'persist', args: { base: 0, change: 'c' } }), { status: 'saw', result: { status: 'accepted', revision: 1 } }, 'persist')
    is(await s.dispatch('r', 'call', { op: 'flush' }), { status: 'saw', result: { status: 'flushed' } }, 'flush')
    await s.close()
  })
  check('a stale base, or one ahead, fails and records nothing', { programs: ['rogue', 'reach-storage'] }, async w => {
    const s = w.open(); await s.mount('g', 'rogue'); await s.mount('r', 'reach-storage'); await s.mount('human')
    await s.dispatch('g', 'ok', {})
    for (const op of ['stale', 'future']) {
      const r = await s.dispatch('g', op, {}); const got = val(r).seen?.[0]
      assert.ok(val(r).status === 'done' && got?.status === 'failed' && got.error, `${op}: expected the core to see {"status":"failed","error"}, received ${short(r)}`)
    }
    for (const base of [1, -1, null, '0', 0.5]) {
      const r = await s.dispatch('r', 'call', { target: 'storage', op: 'persist', args: { base, change: 1 } })
      assert.ok(refused(r) || ['failed', 'denied'].includes(val(r).result?.status), `base ${base}: expected a failure, received ${short(r)}`)
    }
    assert.equal(await count(s, 'g'), 1); assert.equal(await count(s, 'r'), 0)
    is(await s.dispatch('g', 'ok', {}), { status: 'done', seen: [{ status: 'accepted', revision: 2 }] }, 'the current base still works')
    await s.close()
  })
  check('one request records at most one change', { programs: ['rogue'] }, async w => {
    const s = w.open(); await s.mount('human')
    for (const op of ['persist-twice', 'pair']) {
      await s.mount(op, 'rogue'); const r = await s.dispatch(op, op, {})
      assert.ok(val(r)?.status, `${op}: expected a definite answer, received ${short(r)}`)
      const accepted = (val(r).seen || []).filter(x => x.status === 'accepted').length
      assert.ok(accepted <= 1, `${op}: expected at most one accepted persist, received ${short(r)}`)
      assert.equal(await count(s, op), 1, `${op}: number of recorded changes`)
    }
    await s.close()
  })
  check('each instance handles one request at a time', { programs: ['ledger'] }, async w => {
    const s = w.open(); await s.mount('l', 'ledger'); await s.mount('c', 'counter')
    const a = Array.from({ length: 20 }, (_, i) => s.trySend('l', i % 2 ? 'keep' : 'put', { key: `k${i}`, to: i }))
    const b = Array.from({ length: 20 }, () => s.trySend('c', 'add', { by: 3 }))
    const ra = await Promise.all(a), rb = await Promise.all(b)
    ra.forEach((r, i) => assert.ok(val(r)?.status === 'ok', `ledger request ${i} should not overlap, received ${short(r)}`))
    assert.deepEqual(ra.map(r => val(r).revision).sort((x, y) => x - y), Array.from({ length: 20 }, (_, i) => i + 1))
    rb.forEach(r => assert.equal(val(r)?.total, val(r)?.revision * 3, `total and revision should agree, received ${short(r)}`))
    assert.equal(new Set(rb.map(r => val(r).revision)).size, 20)
    await s.close()
  })
})

suite('misbehaving programs', () => {
  for (const [op, why] of [['throw', 'a core that throws'], ['silent', 'a core that never replies'], ['twice', 'a core that replies twice']]) {
    check(`${why} fails that request and takes nothing else down`, { programs: ['rogue'] }, async w => {
      const s = w.open(); await s.mount('g', 'rogue'); await s.mount('g2', 'rogue'); await s.mount('c', 'counter')
      await s.dispatch('c', 'add', { by: 1 })
      const id = uuid(); const r = await s.dispatch('g', op, {}, id); failed(r, op)
      is(await s.dispatch('c', 'add', { by: 1 }), { status: 'accepted', revision: 2, total: 2 }, 'another program')
      is(await s.dispatch('g2', 'echo', 1), { status: 'ok', echo: 1 }, 'another instance of the same program')
      is(await s.dispatch('g', 'echo', 2), { status: 'ok', echo: 2 }, 'the same instance, next request')
      is(await s.dispatch('g', op, {}, id), val(r), 'a retry gets the same failure')
      assert.equal(s.replies.filter(x => x.id === id).length, 2, 'exactly one reply per request line')
      await s.close()
    })
  }
  for (const op of ['persist-throw', 'persist-silent']) {
    check(`${op}: the request fails, the recorded change stays recorded, and a retry does not repeat it`, { programs: ['rogue'] }, async w => {
      let s = w.open(); await s.mount('g', 'rogue'); await s.mount('human'); await s.mount('c', 'counter')
      const id = uuid(); const r = await s.dispatch('g', op, {}, id); failed(r, op)
      assert.equal(await count(s, 'g'), 1)
      is(await s.dispatch('g', op, {}, id), val(r), 'retry'); assert.equal(await count(s, 'g'), 1, 'after the retry')
      is(await s.dispatch('c', 'add', { by: 1 }), { status: 'accepted', revision: 1, total: 1 }, 'another program')
      await s.close(); assert.deepEqual(w.copy('g').changes, [{ by: op }])
      s = w.open(); assert.equal((await s.mount('g', 'rogue')).revision, 1)
      is(await s.dispatch('g', op, {}, id), val(r), 'retry after a restart')
      is(await s.dispatch('g', 'ok', {}), { status: 'done', seen: [{ status: 'accepted', revision: 2 }] }, 'the instance works after a restart')
      await s.close()
    })
  }
  check('a program that does not load is refused and takes nothing else down', { programs: ['broken', 'bad-start'] }, async w => {
    const s = w.open(); await s.mount('c', 'counter')
    for (const p of ['broken', 'bad-start']) {
      const m = await s.ask('mount', { name: p, program: p })
      if (!refused(m)) { const r = await s.dispatch(p, 'go', {}); assert.ok(refused(r), `${p}: expected the mount or the request to fail, received ${short(r)}`) }
    }
    is(await s.dispatch('c', 'add', { by: 1 }), { status: 'accepted', revision: 1, total: 1 }, 'counter')
    await s.close()
  })
  check('a call to anything not in needs is denied', { programs: ['reach-none', 'reach-storage'] }, async w => {
    const s = w.open({ delay: '10ms' })
    await s.mount('n', 'reach-none'); await s.mount('r', 'reach-storage'); await s.mount('c', 'counter'); await s.mount('human'); await s.mount('think')
    const blocked = (r, what) => assert.ok(val(r)?.status === 'denied' || val(r)?.status === 'failed' || (val(r)?.status === 'saw' && ['denied', 'failed'].includes(val(r).result?.status)), `${what}: expected a denial, received ${short(r)}`)
    blocked(await s.dispatch('n', 'call', { target: 'storage', op: 'persist', args: { base: 0, change: 1 } }), 'storage without needing it')
    for (const target of ['think', 'human', 'counter', 'c', 'n', 'nobody']) {
      const op = { think: 'ask', human: 'eval' }[target] || 'add'
      blocked(await s.dispatch('r', 'call', { target, op, args: { text: 'count()', by: 1 } }), `${target} without needing it`)
    }
    assert.equal(await count(s, 'n'), 0); assert.equal(await count(s, 'c'), 0)
    is(await s.dispatch('n', 'call', { op: 'flush' }), { status: 'saw', result: { status: 'flushed' } }, 'every core may flush')
    await s.close()
  })
  check('storage always means the calling instance: another instance cannot be named', { programs: ['reach-storage'] }, async w => {
    const s = w.open(); await s.mount('r', 'reach-storage'); await s.mount('r2', 'reach-storage'); await s.mount('human')
    for (const target of ['r2', 'storage/r2', 'r2/storage']) {
      const r = await s.dispatch('r', 'call', { target, op: 'persist', args: { base: 0, change: 1 } })
      assert.notEqual(val(r).result?.status, 'accepted', `${target}: received ${short(r)}`)
    }
    for (const x of ['name', 'instance', 'target']) await s.dispatch('r', 'call', { target: 'storage', op: 'persist', args: { base: 0, change: x, [x]: 'r2' } })
    assert.equal(await count(s, 'r2'), 0, 'r2 must be untouched')
    await s.close()
  })
  check('a program cannot set saved', { programs: ['ledger'] }, async w => {
    const s = w.open(); await s.mount('l', 'ledger')
    let r = await s.dispatch('l', 'put', { key: 'a', to: 1 })
    assert.equal(val(r).saved, true, 'the core claims it inside its own value')
    assert.equal(r.saved, false, `the change was not flushed, received ${short(r)}`)
    r = await s.dispatch('l', 'keep', { key: 'a', to: 2 }); assert.equal(r.saved, true, `the core flushed, received ${short(r)}`)
    await s.close()
  })
})
