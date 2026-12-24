'use strict'
const { suite, check, val, refused, deny, is, same, ok, blocked, count, short, assert, add, persist, create, read, call, sub, flush, fail, kids } = require('./lib/harness.js')
const failed = (r, why) => { assert.equal(val(r)?.status, 'failed', `${why}: expected {"status":"failed","error"}, received ${short(r)}`); assert.ok(val(r).error, `${why}: a failure needs an error`) }
const show = async (s, t) => ok(await s.dispatch(t, 'show'))
// top -> inner (which may start Think), tally, and children it creates.
const wire = async s => { await s.mount('think'); await s.mount('w', 'wired', { brain: 'think' }); await s.mount('n', 'counter'); await s.mount('top', 'outer', { inner: 'w', tally: 'n' }) }

suite('one request, one commit', () => {
  check('a request may change itself, bound instances, children and grandchildren, and all of it is recorded', async w => {
    let s = w.open(); await wire(s)
    const v = ok(await s.run('top', [persist('r1'), create('kid', 'tree'), sub('kid', [persist('k1'), create('g', 'counter'), call('g', ...add(3)), call('g', ...add(4))]), call('tally', ...add(5)), sub('inner', [persist('i1')]), persist('r2')], flush))
    assert.deepEqual(v.results[0], { revision: 1 }, 'persist gives {"revision"}'); assert.deepEqual(v.results[1], { status: 'created' }, 'create gives {"status":"created"}')
    assert.deepEqual(v.results.at(-1), { revision: 2 }, 'an instance may record several changes in one request')
    assert.deepEqual([v.results[2].results[2].total, v.results[2].results[3].total], [3, 7], 'later calls see earlier provisional changes')
    const verify = async () => {
      const seen = await s.look('top', 'top/kid', 'n', 'w')
      assert.deepEqual(Object.values(seen).map(x => x.revision), [2, 1, 1, 1]); assert.deepEqual([seen.top.values, seen['top/kid'].values, seen.w.values], [['r1', 'r2'], ['k1'], ['i1']])
      const g = ok(await s.run('top', [sub('kid', [read('g')])])).results[0].results[0]; assert.equal(g.revision, 2, `the grandchild, received ${short(g)}`)
    }
    await verify(); await s.close(); s = w.open(); await wire(s); await verify(); await s.close()
  })

  check('a throw, exit, missing reply or second reply deep in a tree fails the request and records nothing in it', { ms: 60000 }, async w => {
    let s = w.open(); await wire(s)
    ok(await s.run('top', [persist('base'), create('kid', 'tree'), sub('kid', [persist('k0'), create('g', 'tree')]), call('tally', ...add(1)), sub('inner', [persist('i0')])]))
    const names = ['top', 'top/kid', 'n', 'w']; const before = await s.look(...names)
    for (const bad of [{ throw: 'on purpose' }, { silent: true }, { twice: true }, { exit: true }]) {
      const what = Object.keys(bad)[0]
      const steps = [persist('x'), call('tally', ...add(10)), create('late', 'tree'), sub('inner', [persist('x')]), sub('kid', [persist('x'), sub('g', [persist('x'), bad])])]
      failed(await s.run('top', steps), `${what} two levels down`)
      failed(await s.run('top', [persist('x'), call('tally', ...add(10)), bad]), `${what} at the root`)
      assert.deepEqual(await s.look(...names), before, `after ${what}: nothing in the tree may be recorded`)
      assert.deepEqual((await show(s, 'top')).values, ['base'], `after ${what}: the core must not keep provisional state`)
      const v = ok(await s.run('top', [call('tally', ...add(0)), sub('kid', [sub('g', [read('self')])])], fail).then(r => ({ args: { value: { ...val(r), status: val(r).status === 'failed' ? 'ok' : 'wrong' } } })))
      assert.equal(v.results[0].total, 1, `after ${what}: total`); assert.equal(v.results[1].results[0].results[0].revision, 0, `after ${what}: the grandchild`)
      assert.deepEqual(await s.revs('top/late'), [null], `after ${what}: a provisional child must not exist`)
    }
    ok(await s.run('top', [create('late', 'tree'), sub('late', [persist('now')])]), 'the name is free again')
    await s.close(); s = w.open(); await wire(s); assert.deepEqual((await s.look('top/late'))['top/late'].values, ['now']); assert.deepEqual((await show(s, 'top')).values, ['base']); await s.close()
  })

  check('one core failing takes nothing else down', async w => {
    const s = w.open(); await wire(s); await s.mount('a', 'tree'); await s.mount('b', 'tree'); await s.mount('c', 'counter')
    await s.run('a', [persist(1)]); await s.run('b', [persist(1)]); await s.dispatch('c', ...add(2))
    for (const bad of [{ throw: 'x' }, { exit: true }, { silent: true }, { twice: true }]) {
      const [x, y, z] = await Promise.all([s.run('a', [persist('no'), bad]), s.run('b', [persist('yes')]), s.dispatch('c', ...add(1))])
      failed(x, short(bad)); ok(y, `another instance of the program, during ${short(bad)}`); assert.equal(val(z).status, 'accepted', short(z))
    }
    assert.deepEqual((await show(s, 'a')).values, [1]); assert.equal((await show(s, 'b')).values.length, 5); assert.deepEqual(await s.revs('c'), [5])
    await s.close()
  })

  check('a core that replies failed: its changes and those below it are discarded, and its caller carries on', async w => {
    let s = w.open(); await wire(s)
    const v = ok(await s.run('top', [persist('kept'), create('kid', 'tree'), sub('inner', [persist('lost'), create('gone', 'tree'), sub('gone', [persist('lost')])], fail), call('tally', ...add(4)), sub('kid', [persist('also kept')])], flush))
    assert.equal(v.results[2].status, 'failed', `the caller decides what to do with it, received ${short(v)}`)
    const verify = async () => { const x = await s.look('top', 'top/kid', 'w', 'n'); assert.deepEqual([x.top.values, x['top/kid'].values, x.w.values, x.n.revision], [['kept'], ['also kept'], [], 1]); assert.deepEqual(await s.revs('w/gone'), [null], 'a child created by the failed core must not exist'); assert.deepEqual((await show(s, 'w')).values, []) }
    await verify()
    is(await s.dispatch('w', 'run', { do: [persist('next')] }).then(r => ({ args: { value: val(r).results } })), [{ revision: 1 }], 'the failed core starts again from what is recorded')
    await s.close(); s = w.open(); await wire(s); assert.equal((await s.look('w')).w.revision, 1); assert.deepEqual(await s.revs('w/gone'), [null]); await s.close()
  })

  check('after a call fails, the same instance can be called again in the same tree', async w => {
    const s = w.open(); await wire(s)
    const v = ok(await s.run('top', [create('kid', 'tree'), sub('kid', [persist('bad')], fail), sub('kid', [read('self'), persist('good')])]))
    assert.deepEqual(v.results[2].results.map(r => r.revision), [0, 1], short(v)); assert.deepEqual((await s.look('top/kid'))['top/kid'].values, ['good']); await s.close()
  })

  check('a root that replies failed changes nothing', async w => {
    const s = w.open(); await wire(s); const r = await s.run('top', [persist(1), call('tally', ...add(1)), create('kid', 'tree')], fail); failed(r, 'root')
    assert.deepEqual(await s.revs('top', 'n', 'top/kid'), [0, 0, null]); await s.close()
  })

  check('instances touched by a tree are held: no other request sees provisional state', async w => {
    const s = w.open(); await s.mount('x', 'counter'); await s.mount('y', 'counter'); await s.mount('p', 'pair', { one: 'x', two: 'y' }); await s.mount('eye', 'tree'); s.eye = true
    const writes = [], looks = []
    for (let i = 0; i < 15; i++) { writes.push(s.run('p', [call('one', ...add(1)), persist(i), call('two', ...add(1)), ...(i % 5 === 4 ? [{ throw: 'undo' }] : [])])); looks.push(s.look('x', 'y', 'p')) }
    for (const v of await Promise.all(looks)) assert.ok(v.x.revision === v.y.revision && v.y.revision === v.p.revision, `a view saw half a request: x=${v.x.revision} y=${v.y.revision} p=${v.p.revision}`)
    await Promise.all(writes); assert.deepEqual(await s.revs('x', 'y', 'p'), [12, 12, 12]); await s.close()
  })

  check('connections between instances do not allow a deadlock', async w => {
    const s = w.open(); await s.mount('x', 'counter'); await s.mount('y', 'counter'); await s.mount('p', 'pair', { one: 'x', two: 'y' }); await s.mount('q', 'pair', { one: 'y', two: 'x' })
    const steps = [call('one', ...add(1)), persist(0), call('two', ...add(1))]
    const all = await Promise.all(Array.from({ length: 12 }, () => [s.run('p', steps), s.run('q', steps), s.dispatch('x', ...add(1)), s.dispatch('y', ...add(1))]).flat())
    all.forEach(r => assert.ok(!refused(r), `expected every request to finish, received ${short(r)}`))
    assert.deepEqual(await s.revs('x', 'y', 'p', 'q'), [36, 36, 12, 12]); await s.close()
  })

  check('one instance bound under two names, and several calls at once, stay consistent', async w => {
    const s = w.open(); await s.mount('x', 'counter'); await s.mount('p', 'pair', { one: 'x', two: 'x' })
    const v = ok(await s.run('p', [call('one', ...add(1)), call('two', ...add(2)), { together: [call('one', ...add(4)), call('two', ...add(8))] }]))
    assert.deepEqual(v.results.slice(0, 2).map(r => r.total), [1, 3]); assert.equal(Math.max(...v.results.map(r => r.total)), 15, short(v)); assert.equal(await count2(s), 4)
    async function count2(s) { return (await s.revs('x'))[0] }
    await s.close()
  })

  check('each instance handles one request at a time', async w => {
    const s = w.open(); await s.mount('t', 'tree'); await s.mount('c', 'counter')
    ok(await s.run('t', [create('kid', 'counter')]))
    const a = await Promise.all(Array.from({ length: 12 }, (_, i) => s.run('t', [persist(i), call('kid', ...add(1)), persist(i)])))
    const b = await Promise.all(Array.from({ length: 12 }, () => s.dispatch('c', ...add(3))))
    for (const r of a) { const v = ok(r); assert.equal(v.results[2].revision, v.results[0].revision + 1, `requests overlapped: ${short(r)}`) }
    b.forEach(r => assert.equal(val(r).total, val(r).revision * 3, short(r))); assert.deepEqual(await s.revs('t', 't/kid'), [24, 12]); await s.close()
  })
})

suite('flush in a reply', () => {
  check('flush:true from the root or from any core below it saves the whole commit; without it nothing is saved', async w => {
    const s = w.open(); await wire(s); await s.run('top', [create('kid', 'tree')], flush)
    assert.equal((await s.run('top', [persist(1), call('tally', ...add(1))])).saved, false, 'no core asked for a flush')
    assert.equal((await s.run('top', [persist(2)], flush)).saved, true, 'the root asked')
    assert.equal((await s.run('top', [persist(3), sub('kid', [persist(1)], flush)])).saved, true, 'a child asked')
    assert.equal((await s.run('top', [persist(4), call('tally', 'save')])).saved, true, 'a bound instance asked')
    assert.equal((await s.run('top', [persist(5)], { saved: true })).saved, false, 'a program cannot set saved'); await s.close()
  })
  check('the V4 flush call and the V4 storage target are gone', async w => {
    const s = w.open(); await s.mount('t', 'tree')
    blocked(await s.run('t', [{ call: { op: 'flush' } }]), 'flush call'); blocked(await s.run('t', [call('storage', 'persist', { base: 0, change: 1 })]), 'storage')
    assert.deepEqual(await s.revs('t'), [0]); await s.close()
  })
})

suite('children', () => {
  check('children are created at run time, start at revision 0, survive restarts and are named in the restore event', async w => {
    let s = w.open(); await s.mount('t', 'tree'); let v = await show(s, 't')
    assert.equal(v.restored.revision, 0, 'restore arrives for an empty instance too'); assert.equal(v.restored.first, true); assert.equal(Object.keys(v.restored.children ?? {}).length, 0, `no children yet, received ${short(v)}`)
    ok(await s.run('t', [create('a', 'counter'), create('b', 'tree'), call('a', ...add(9)), sub('b', [create('deep', 'counter'), call('deep', ...add(1))]), persist('p')]))
    ok(await s.run('t', [create('c', 'counter'), read('c')])).results.at(-1).revision === 0 || assert.fail('a child starts at revision 0'); await s.close()
    for (let i = 1; i <= 2; i++) {
      s = w.open(); assert.equal((await s.mount('t', 'tree')).revision, 1); v = await show(s, 't')
      const text = JSON.stringify(v.restored.children); for (const n of ['a', 'b', 'c']) assert.ok(text.includes(`"${n}"`), `restore should name child ${n}, received ${text}`); assert.ok(text.includes('counter') && text.includes('tree') && !text.includes('deep'), `names and programs of its own children, received ${text}`)
      const r = ok(await s.run('t', [call('a', ...add(1)), sub('b', [call('deep', ...add(1))])])); assert.deepEqual([r.results[0].total, r.results[1].results[0].total], [9 + i, 1 + i], `restart ${i}`); await s.close()
    }
    const c = w.copy('t'); assert.deepEqual(Object.keys(kids(c)).sort(), ['a', 'b', 'c']); assert.equal(kids(kids(c).b).deep.revision, 3)
  })
  check('child names are local to their owner', async w => {
    const s = w.open(); await s.mount('t', 'tree'); await s.mount('u', 'tree')
    for (const [t, by] of [['t', 1], ['u', 2]]) ok(await s.run(t, [create('kid', 'counter'), call('kid', ...add(by))]))
    ok(await s.run('t', [create('t', 'tree'), sub('t', [create('kid', 'counter')])]), 'the same names one level down')
    assert.deepEqual([val(await s.dispatch('t/kid', 'save')).total, val(await s.dispatch('u/kid', 'save')).total], [1, 2]); await s.close()
  })
  check('the host reaches a child as owner/child, only while the owner is mounted, and never mounts it alone', async w => {
    let s = w.open(); await s.mount('t', 'tree'); await s.mount('human'); ok(await s.run('t', [create('kid', 'counter')]))
    is(await s.dispatch('t/kid', ...add(2)), { status: 'accepted', revision: 1, total: 2 }, 'dispatch to a child'); assert.equal(await count(s, 't/kid'), 1)
    deny(await s.dispatch('t/none', ...add(1)), 'no such child'); deny(await s.dispatch('kid', ...add(1)), 'a bare child name')
    const alone = async when => { for (const n of ['t/kid', 't/new']) { const r = await s.ask('mount', { name: n, program: 'counter' }); assert.ok(refused(r), `${when}: mounting ${n} alone, received ${short(r)}`) } }
    await alone('owner mounted'); await s.ask('unmount', { name: 't' })
    const gone = async when => { deny(await s.dispatch('t/kid', ...add(2)), `child, ${when}`); const r = await s.dispatch('human', 'eval', { text: 'count()' }, { view: ['t/kid'] }); assert.ok(refused(r), `view of a child, ${when}: received ${short(r)}`) }
    await gone('owner unmounted'); await s.close(); s = w.open(); await s.mount('human'); await gone('after a restart'); await alone('after a restart')
    await s.mount('t', 'tree'); is(await s.dispatch('t/kid', ...add(2)), { status: 'accepted', revision: 2, total: 4 }, 'owner mounted again'); await s.close()
  })
  check('read gives revision and {handle, value} changes of self or a child, provisional ones included', async w => {
    const s = w.open(); await s.mount('t', 'tree')
    const v = ok(await s.run('t', [read('self'), persist('a'), read('self'), create('kid', 'tree'), sub('kid', [persist({ k: 1 })]), read('kid')])).results
    assert.deepEqual(v[0], { revision: 0, changes: [] }); assert.deepEqual([v[2].revision, v[2].changes.map(c => c.value)], [1, ['a']]); assert.deepEqual([v[5].revision, v[5].changes.map(c => c.value)], [1, [{ k: 1 }]])
    const seen = await s.look('t', 't/kid'); assert.deepEqual([v[2].changes, v[5].changes], [seen.t.changes, seen['t/kid'].changes], 'handles assigned while provisional are the recorded ones')
    for (const c of [...v[2].changes, ...v[5].changes]) assert.ok(typeof c.handle === 'string' && c.handle, short(c)); await s.close()
  })
})
