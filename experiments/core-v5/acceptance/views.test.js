'use strict'
const { suite, check, refused, is, ok, blocked, count, short, assert, mark, add, persist, create, call, sub } = require('./lib/harness.js')

suite('views', () => {
  check('any program may be given a view: name, program, revision and {handle, value} changes, in order', async w => {
    const s = w.open(); await s.mount('t', 'tree'); await s.mount('c', 'counter'); await s.dispatch('c', ...add(1)); await s.dispatch('c', ...add(2)); ok(await s.run('t', [create('kid', 'tree'), sub('kid', [persist('k')])]))
    await s.mount('eye', 'tree'); const v = ok(await s.dispatch('eye', 'see', {}, { view: ['t/kid', 'c', 't'] })).view
    assert.deepEqual(v.map(e => [e.name, e.program, e.revision, e.changes.length]), [['t/kid', 'tree', 1, 1], ['c', 'counter', 2, 2], ['t', 'tree', 0, 0]]); assert.equal(v[0].changes[0].value, 'k')
    for (const e of v) for (const c of e.changes) assert.ok(typeof c.handle === 'string' && 'value' in c, short(c)); await s.close()
  })
  check('a host view of something not mounted, or not a list of names, is refused', async w => {
    const s = w.open(); await s.mount('human'); await s.mount('c', 'counter')
    for (const view of [['nobody'], ['c', 'nobody'], ['c/kid'], [7]]) { const r = await s.dispatch('human', 'eval', { text: 'count()' }, { view }); assert.ok(refused(r), `view ${short(view)}: expected a refusal, received ${short(r)}`) }
    await s.close()
  })
  check('a host view is fixed when the request arrives', async w => {
    const s = w.open(); await s.mount('c', 'counter'); await s.mount('eye', 'tree'); s.eye = true; await s.dispatch('c', ...add(1))
    // eye is kept busy, so the view request waits while c changes.
    const busy = s.run('eye', Array.from({ length: 60 }, (_, i) => persist(i))); const seen = s.look('c'); const later = s.dispatch('c', ...add(1))
    await Promise.all([busy, later]); assert.equal((await seen).c.revision, 1, 'the add was sent after the view request'); await s.close()
  })
  check('a view given by a core names self and children, and shows the provisional state at the call', async w => {
    const s = w.open(); await s.mount('t', 'tree'); const v = ok(await s.run('t', [persist('mine'), create('a', 'counter'), create('b', 'tree'), call('a', ...add(1)), call('b', 'see', {}, ['self', 'a']), persist('later'), call('b', 'see', {}, ['self'])])).results
    const first = v[4].view; assert.deepEqual(first.map(e => [e.program, e.revision]), [['tree', 1], ['counter', 1]], short(first)); assert.deepEqual(first[0].changes.map(c => c.value), ['mine']); assert.equal(first[1].name, 'a'); assert.equal(v[6].view[0].revision, 2); await s.close()
  })
  check('a core may view only self and children', async w => {
    const s = w.open(); await s.mount('x', 'counter'); await s.mount('y', 'counter'); await s.mount('think'); await s.mount('w', 'wired', { brain: 'think' }); await s.mount('top', 'outer', { inner: 'w', tally: 'x' }); ok(await s.run('top', [create('kid', 'tree')]))
    for (const view of [['tally'], ['inner'], ['x'], ['y'], ['self', 'y'], ['top'], ['top/kid'], ['none']]) blocked(await s.run('top', [call('kid', 'see', {}, view)]), `view ${short(view)}`); await s.close()
  })
  check('human: count() totals the view and value($n) numbers it in view order', async w => {
    const s = w.open(); await s.mount('human'); await s.mount('a', 'tree'); await s.mount('b', 'strokes'); await s.run('a', [persist(null), persist({ deep: [1, 'é'] })]); for (let i = 0; i < 2; i++) ok(await s.dispatch('b', 'add', mark(i)))
    assert.equal(await count(s, 'a', 'b'), 4); assert.equal(await count(s, 'b'), 2)
    const b = (await s.look('b')).b.values; const want = { a: [null, { deep: [1, 'é'] }], b }
    for (const view of [['a', 'b'], ['b', 'a']]) for (const [i, x] of view.flatMap(n => want[n]).entries()) assert.deepEqual(ok(await s.dispatch('human', 'eval', { text: `value($${i + 1})` }, { view })).result, x, `value($${i + 1}) over ${view}`)
    for (const text of ['value($0)', 'value($5)', 'process.exit()', '']) { const r = await s.dispatch('human', 'eval', { text }, { view: ['a', 'b'] }); assert.ok(refused(r), `${text || 'empty text'}: received ${short(r)}`) }
    await s.close()
  })
})
