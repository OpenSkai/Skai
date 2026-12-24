'use strict'
const { suite, check, val, mark, refused, deny, is, until, descendants, alive, uuid, short, assert, fs, path } = require('./lib/harness.js')

suite('host interface', () => {
  check('search lists name, version and operations of every program, built-in or directory', { programs: ['ledger'] }, async w => {
    const s = w.open()
    const r = await s.ask('search', {})
    const list = val(r).programs
    assert.ok(Array.isArray(list), `expected {"programs":[…]}, received ${short(r)}`)
    for (const name of ['pencils', 'counter', 'ledger']) {
      const m = JSON.parse(fs.readFileSync(path.join(w.programs, name, 'program.json')))
      const got = list.find(p => p.name === name)
      assert.deepEqual(got && { name: got.name, version: got.version, operations: got.operations },
        { name, version: m.version, operations: m.operations }, `search entry for ${name}, received ${short(list)}`)
    }
    for (const [name, op] of [['human', 'eval'], ['think', 'ask']]) {
      assert.ok(list.find(p => p.name === name)?.operations?.includes(op), `expected ${name} with ${op} in search, received ${short(list)}`)
    }
    await s.close()
  })

  check('shipped programs declare the documented operations', async w => {
    const s = w.open()
    const list = val(await s.ask('search', {})).programs
    assert.ok(list.find(p => p.name === 'pencils')?.operations.includes('stroke/create'), short(list))
    for (const op of ['add', 'save']) assert.ok(list.find(p => p.name === 'counter')?.operations.includes(op), short(list))
    await s.close()
  })

  check('mount gives mounted, revision 0 and copy ok for a new instance', async w => {
    const s = w.open()
    is(await s.ask('mount', { name: 'canvas', program: 'pencils' }), { status: 'mounted', revision: 0, copy: 'ok' }, 'mount')
    await s.close()
  })

  check('two names give two independent instances of one program', async w => {
    const s = w.open()
    await s.mount('a', 'counter'); await s.mount('b', 'counter')
    is(await s.dispatch('a', 'add', { by: 5 }), { status: 'accepted', revision: 1, total: 5 }, 'a')
    is(await s.dispatch('b', 'add', { by: 7 }), { status: 'accepted', revision: 1, total: 7 }, 'b')
    is(await s.dispatch('a', 'add', { by: 1 }), { status: 'accepted', revision: 2, total: 6 }, 'a')
    await s.close()
  })

  check('the same name after a restart gives the same instance', async w => {
    let s = w.open()
    await s.mount('a', 'counter'); await s.mount('b', 'counter')
    await s.dispatch('a', 'add', { by: 5 }); await s.dispatch('b', 'add', { by: -7 }); await s.dispatch('b', 'add', { by: 1 })
    await s.close()
    s = w.open()
    assert.equal((await s.mount('b', 'counter')).revision, 2)
    assert.equal((await s.mount('a', 'counter')).revision, 1)
    is(await s.dispatch('a', 'add', { by: 1 }), { status: 'accepted', revision: 2, total: 6 }, 'a after restart')
    is(await s.dispatch('b', 'add', { by: 1 }), { status: 'accepted', revision: 3, total: -5 }, 'b after restart')
    await s.close()
  })

  check('a name keeps its program: mounting it as a different program is refused', async w => {
    let s = w.open()
    await s.mount('a', 'counter'); await s.dispatch('a', 'add', { by: 1 })
    await s.ask('unmount', { name: 'a' })
    const r = await s.ask('mount', { name: 'a', program: 'pencils' })
    assert.ok(refused(r), `expected a refusal, received ${short(r)}`)
    await s.close()
    s = w.open()
    const again = await s.ask('mount', { name: 'a', program: 'pencils' })
    assert.ok(refused(again), `after a restart: expected a refusal, received ${short(again)}`)
    assert.equal((await s.mount('a', 'counter')).revision, 1)
    await s.close()
  })

  check('unmount removes the route and the state remains', async w => {
    const s = w.open()
    await s.mount('a', 'counter'); await s.dispatch('a', 'add', { by: 3 })
    is(await s.ask('unmount', { name: 'a' }), { status: 'unmounted' }, 'unmount')
    deny(await s.dispatch('a', 'add', { by: 3 }), 'dispatch after unmount')
    assert.equal((await s.mount('a', 'counter')).revision, 1)
    is(await s.dispatch('a', 'add', { by: 3 }), { status: 'accepted', revision: 2, total: 6 }, 'after remount')
    await s.close()
  })

  check('the host mounts again after each start: an unmounted target is denied', async w => {
    let s = w.open()
    await s.mount('a', 'counter'); await s.dispatch('a', 'add', { by: 3 }); await s.close()
    s = w.open()
    deny(await s.dispatch('a', 'add', { by: 3 }), 'dispatch before mounting')
    assert.equal((await s.mount('a', 'counter')).revision, 1)
    await s.close()
  })

  check('a missing target, unknown operation, unknown program or unknown request is denied', { programs: ['ledger'] }, async w => {
    const s = w.open()
    await s.mount('a', 'counter'); await s.mount('l', 'ledger')
    deny(await s.dispatch('nobody', 'add', { by: 1 }), 'missing target')
    deny(await s.dispatch('counter', 'add', { by: 1 }), 'a program name is not an instance')
    deny(await s.ask('dispatch', { op: 'add', args: { by: 1 } }), 'no target given')
    deny(await s.dispatch('a', 'subtract', { by: 1 }), 'unknown operation')
    deny(await s.dispatch('l', 'hidden', {}), 'an operation the core handles but program.json does not list')
    deny(await s.ask('mount', { name: 'z', program: 'nothing' }), 'unknown program')
    deny(await s.ask('frobnicate', {}), 'unknown host request')
    is(await s.dispatch('a', 'add', { by: 1 }), { status: 'accepted', revision: 1, total: 1 }, 'still working')
    await s.close()
  })

  check('host flush gives flushed with saved true', async w => {
    const s = w.open()
    await s.mount('a', 'counter'); await s.dispatch('a', 'add', { by: 1 })
    const r = await s.ask('flush', {})
    is(r, { status: 'flushed' }, 'flush'); assert.equal(r.saved, true, short(r))
    await s.close()
  })

  check('bad input lines are denied when they carry an id, otherwise reported on stderr', async w => {
    const s = w.open()
    await s.mount('a', 'counter')
    const before = s.stderr.length
    s.raw('this is not json')
    await until(() => s.stderr.length > before, 'a stderr report about the bad line')
    for (const line of ['[]', 'null', '7', '{}', '{"op":"search"}', '{"id":7,"op":"search"}']) s.raw(line)
    for (const extra of [{}, { op: 5 }, { op: 'dispatch' }, { op: 'dispatch', args: 'text' }, { op: 'mount', args: [] }, { op: 'mount', args: {} }]) {
      const id = uuid(); const p = s.next(id)
      s.sent.set(id, undefined); s.raw(JSON.stringify({ id, ...extra }))
      const r = await p
      assert.equal(val(r)?.status, 'denied', `for ${short(extra)}: expected a denied reply, received ${short(r)}`)
    }
    is(await s.dispatch('a', 'add', { by: 1 }), { status: 'accepted', revision: 1, total: 1 }, 'still working')
    // Lines without a usable id may not produce a normal result.
    for (const [id, list] of s.unclaimed) for (const r of list) assert.ok(refused(r), `unexpected reply for id ${id}: ${short(r)}`)
    s.problems = s.problems.filter(p => !/id was never sent/.test(p))
    await s.close()
  })

  check('a request line of several hundred kilobytes is accepted', async w => {
    let s = w.open()
    await s.mount('canvas', 'pencils')
    const big = { ...mark(), points: Array.from({ length: 30000 }, (_, i) => [i + 0.25, i / 7]) }
    is(await s.dispatch('canvas', 'stroke/create', big), { status: 'committed', revision: 1 }, 'big stroke')
    await s.close()
    assert.deepEqual(w.copy('canvas').changes, [big])
    s = w.open()
    assert.deepEqual(await s.mount('canvas', 'pencils'), { status: 'mounted', revision: 1, copy: 'ok' })
    await s.close()
  })

  check('closing stdin finishes work in flight, then exits 0', async w => {
    const s = w.open({ delay: '400ms' })
    await s.mount('canvas', 'pencils'); await s.mount('a', 'counter'); await s.mount('t', 'think')
    const all = [s.trySend('t', 'ask', { text: 'last words' }),
      ...Array.from({ length: 6 }, (_, i) => s.trySend('canvas', 'stroke/create', mark(i))),
      ...Array.from({ length: 6 }, () => s.trySend('a', 'add', { by: 1 }))]
    await s.close()
    const [think, ...rest] = await Promise.all(all)
    assert.equal(val(think)?.status, 'ok', `expected Think to finish before exit, received ${short(think)}`)
    for (const half of [rest.slice(0, 6), rest.slice(6)]) {
      assert.deepEqual(half.map(r => val(r)?.revision).sort(), [1, 2, 3, 4, 5, 6], `every request in flight at close should finish, received ${short(half.map(val))}`)
    }
    assert.equal(w.copy('canvas').revision, 6); assert.equal(w.copy('a').revision, 6)
  })

  check('closing stdin at once with no requests exits 0', async w => { await w.open().close() })

  check('refusing to open exits non-zero and prints no replies', async w => {
    fs.mkdirSync(w.journal) // a directory cannot be a journal
    const s = w.open(); const p = s.send('search', {})
    const e = await s.end()
    assert.ok(e.code !== 0 && e.code !== null, `expected a non-zero exit, received ${JSON.stringify(e)}`)
    assert.equal(await p, null, 'expected no replies')
    assert.equal(s.replies.length, 0)
  })

  check('program processes exit when the supervisor dies', async w => {
    const s = w.open()
    await s.mount('a', 'counter'); await s.mount('canvas', 'pencils'); await s.dispatch('a', 'add', { by: 1 })
    s.keepGroup = true // the harness normally kills the whole group; here the programs must exit by themselves
    const pids = descendants(s.child.pid)
    assert.ok(pids.length > 0, 'expected at least one program process under the supervisor')
    process.kill(s.child.pid, 'SIGKILL')
    try { await until(() => pids.every(p => !alive(p)), `program processes ${pids} to exit`, 5000) }
    finally { for (const p of pids) try { process.kill(p, 'SIGKILL') } catch {} }
  })
})

suite('handles', () => {
  check('every reply has its own handle; equal values share an output identity', async w => {
    const s = w.open()
    const a = await s.ask('flush', {}); const b = await s.ask('flush', {}); const c = await s.ask('search', {})
    assert.equal(a.args.definition.output, b.args.definition.output, 'two {"status":"flushed"} replies should share an output')
    assert.notEqual(a.args.definition.output, c.args.definition.output, 'different values should not share an output')
    await s.mount('a', 'counter'); await s.mount('b', 'counter')
    const d = await s.dispatch('a', 'add', { by: 2 }); const e = await s.dispatch('b', 'add', { by: 2 })
    assert.equal(d.args.definition.output, e.args.definition.output, 'equal add results from two instances should share an output')
    const handles = s.replies.map(r => r.args.handle)
    assert.equal(new Set(handles).size, handles.length, `expected distinct handles, received ${short(handles)}`)
    await s.close()
  })

  check('a request has its own handle, distinct from its reply and from other requests', { programs: ['ledger'] }, async w => {
    const s = w.open(); await s.mount('l', 'ledger')
    const all = []
    for (let i = 0; i < 4; i++) { const r = await s.dispatch('l', 'put', { key: 'same', to: 1 }); all.push(val(r).handle, r.args.handle) }
    assert.ok(all.every(h => typeof h === 'string' && h), short(all))
    assert.equal(new Set(all).size, 8, `expected 8 distinct handles, received ${short(all)}`)
    await s.close()
  })

  check('only the supervisor assigns handles', { programs: ['ledger'] }, async w => {
    const s = w.open(); await s.mount('l', 'ledger')
    const id = uuid()
    const r = await s.sendLine({ id, op: 'dispatch', handle: 'forged/1', definition: { producer: 'x', dependencies: [], output: 'forged/2' }, args: { target: 'l', op: 'put', handle: 'forged/3', args: { key: 'k', to: 1 } } })
    assert.ok(r, 'expected a reply')
    assert.ok(!JSON.stringify(r).includes('forged'), `a host-supplied handle must not be adopted, received ${short(r)}`)
    await s.close()
  })
})
