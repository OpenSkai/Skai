'use strict'
const { suite, check, val, mark, refused, deny, is, until, descendants, alive, uuid, short, assert, fs, path } = require('./lib/harness.js')
const { ok, same, add, persist, create, sub, flush } = require('./lib/harness.js')

suite('host interface', () => {
  check('search lists name, version and operations of every program, built-in or directory', async w => {
    const s = w.open()
    const r = await s.ask('search', {})
    const list = val(r).programs
    assert.ok(Array.isArray(list), `expected {"programs":[…]}, received ${short(r)}`)
    for (const name of ['pencils', 'counter', 'strokes', 'notes', 'tree']) {
      const m = JSON.parse(fs.readFileSync(path.join(w.programs, name, 'program.json')))
      const got = list.find(p => p.name === name)
      for (const op of { pencils: ['stroke', 'open', 'note', 'move', 'pin', 'strike', 'ask'], counter: ['add', 'save'], strokes: ['add'], notes: ['add', 'move', 'pin'] }[name] || []) assert.ok(m.operations.includes(op), `${name} should list ${op}`)
      assert.deepEqual(got && { name: got.name, version: got.version, operations: got.operations },
        { name, version: m.version, operations: m.operations }, `search entry for ${name}, received ${short(list)}`)
    }
    for (const [name, op] of [['human', 'eval'], ['think', 'ask']]) {
      assert.ok(list.find(p => p.name === name)?.operations?.includes(op), `expected ${name} with ${op} in search, received ${short(list)}`)
    }
    await s.close()
  })

  check('mount gives mounted, revision 0 and copy ok for a new instance', async w => {
    const s = w.open()
    is(await s.ask('mount', { name: 'canvas', program: 'strokes' }), { status: 'mounted', revision: 0, copy: 'ok' }, 'mount')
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
    const r = await s.ask('mount', { name: 'a', program: 'notes' })
    assert.ok(refused(r), `expected a refusal, received ${short(r)}`)
    await s.close()
    s = w.open()
    const again = await s.ask('mount', { name: 'a', program: 'notes' })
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

  check('a missing target, unknown operation, unknown program or unknown request is denied', async w => {
    const s = w.open()
    await s.mount('a', 'counter')
    deny(await s.dispatch('nobody', 'add', { by: 1 }), 'missing target')
    deny(await s.dispatch('counter', 'add', { by: 1 }), 'a program name is not an instance')
    deny(await s.ask('dispatch', { op: 'add', args: { by: 1 } }), 'no target given')
    deny(await s.dispatch('a', 'subtract', { by: 1 }), 'unknown operation')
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
    await s.mount('canvas', 'strokes')
    const big = { ...mark(), points: Array.from({ length: 30000 }, (_, i) => [i + 0.25, i / 7]) }
    is(await s.dispatch('canvas', 'add', big), { status: 'ok', revision: 1 }, 'big stroke')
    await s.close()
    const [stored] = w.copy('canvas').changes; assert.ok(JSON.stringify(stored).includes(JSON.stringify(big.points)), 'the mark in the project file')
    s = w.open()
    assert.deepEqual(await s.mount('canvas', 'strokes'), { status: 'mounted', revision: 1, copy: 'ok' })
    await s.close()
  })

  check('closing stdin finishes work in flight, then exits 0', async w => {
    let s = w.open(); await s.canvas(); await s.mount('a', 'counter')
    const all = [...Array.from({ length: 6 }, (_, i) => s.trySend('canvas', 'stroke', mark(i))), ...Array.from({ length: 6 }, () => s.trySend('a', 'add', { by: 1 }))]
    await s.close(); const done = await Promise.all(all); done.forEach((r, i) => assert.ok(r && !refused(r), `request ${i} in flight at close, received ${short(r)}`))
    s = w.open(); await s.canvas(); await s.mount('a', 'counter'); assert.deepEqual(await s.revs('canvas/strokes', 'a'), [6, 6]); await s.close()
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
    await s.mount('a', 'counter'); await s.mount('canvas', 'strokes'); await s.dispatch('a', 'add', { by: 1 })
    s.keepGroup = true // the harness normally kills the whole group; here the programs must exit by themselves
    const pids = descendants(s.child.pid)
    assert.ok(pids.length > 0, 'expected at least one program process under the supervisor')
    process.kill(s.child.pid, 'SIGKILL')
    try { await until(() => pids.every(p => !alive(p)), `program processes ${pids} to exit`, 5000) }
    finally { for (const p of pids) try { process.kill(p, 'SIGKILL') } catch {} }
  })
})

suite('handles and values', () => {
  check('every reply has its own handle; equal values share an output identity', async w => {
    const s = w.open(); const a = await s.ask('flush', {}), b = await s.ask('flush', {}), c = await s.ask('search', {})
    assert.equal(a.args.definition.output, b.args.definition.output); assert.notEqual(a.args.definition.output, c.args.definition.output)
    await s.mount('a', 'counter'); await s.mount('b', 'counter'); const d = await s.dispatch('a', ...add(2)), e = await s.dispatch('b', ...add(2)); assert.equal(d.args.definition.output, e.args.definition.output)
    const handles = s.replies.map(r => r.args.handle); assert.equal(new Set(handles).size, handles.length, short(handles)); await s.close()
  })
  check('only the supervisor assigns handles', async w => {
    const s = w.open(); await s.mount('t', 'tree'); const r = await s.sendLine({ id: uuid(), op: 'dispatch', handle: 'forged/1', definition: { producer: 'x', dependencies: [], output: 'forged/2' }, args: { target: 't', op: 'run', handle: 'forged/3', args: { do: [persist(1)] } } })
    assert.ok(r && !JSON.stringify(r).includes('forged'), `received ${short(r)}`); await s.close()
  })
  check('a change is an opaque JSON value: every JSON type survives calls, views, files and a restart', async w => {
    const values = [false, 0, '', [], {}, true, -1.5e-7, 9007199254740991, 1e21, 'a\u2028b <&> "q" \\ 日本 🎨', [[], [null, { a: [{}] }]], { status: 'failed', handle: 'h', value: null }, null]
    let s = w.open(); await s.mount('t', 'tree'); ok(await s.run('t', [create('kid', 'tree'), sub('kid', values.map(persist)), ...values.map(persist)])); await s.close(); assert.deepEqual(w.copy('t').changes, values)
    s = w.open(); assert.deepEqual(await s.mount('t', 'tree'), { status: 'mounted', revision: values.length, copy: 'ok' }); for (const n of ['t', 't/kid']) { assert.deepEqual((await s.look(n))[n].values, values); assert.deepEqual(ok(await s.dispatch(n, 'show')).values, values) } await s.close()
  })
  check('a program that does not load is refused and takes nothing else down', { programs: ['broken', 'bad-start'] }, async w => {
    const s = w.open(); await s.mount('c', 'counter')
    for (const p of ['broken', 'bad-start']) if (!refused(await s.ask('mount', { name: p, program: p }))) assert.ok(refused(await s.dispatch(p, 'go')), `${p}: expected the mount or the request to fail`)
    is(await s.dispatch('c', ...add(1)), { status: 'accepted', revision: 1, total: 1 }, 'counter'); await s.close()
  })
  check('the supervisor knows no shipped program: a renamed copy works, and the executable holds no program names', async w => {
    fs.renameSync(path.join(w.programs, 'pencils'), path.join(w.programs, 'zorp')); const f = path.join(w.programs, 'zorp/program.json'); fs.writeFileSync(f, JSON.stringify({ ...JSON.parse(fs.readFileSync(f)), name: 'zorp' }))
    const s = w.open(); await s.mount('think'); await s.mount('z', 'zorp', { think: 'think' }); const r = await s.dispatch('z', 'stroke', mark()); assert.equal(val(r).status, 'committed', short(r)); deny(await s.ask('mount', { name: 'p', program: 'pencils', with: { think: 'think' } }), 'a removed program'); await s.close()
    const bytes = fs.readFileSync(require('./lib/harness.js').BIN); for (const word of ['pencils', 'strokes', 'strike']) assert.equal(bytes.indexOf(word), -1, `found "${word}" inside the executable`)
  })
})
