'use strict'
const { suite, check, refused, deny, ok, blocked, short, assert, fs, path, add, persist, create, read, call, sub, start } = require('./lib/harness.js')
const bind = async (s, name, program, w, why) => { const r = await s.ask('mount', { name, program, ...(w && { with: w }) }); assert.ok(refused(r), `${why}: expected a denied mount, received ${short(r)}`) }

suite('bindings', () => {
  check('a missing or wrong binding is denied and creates nothing', async w => {
    const s = w.open(); await s.mount('think'); await s.mount('c', 'counter')
    await bind(s, 'p', 'pencils', undefined, 'no with'); await bind(s, 'p', 'pencils', {}, 'an empty with'); await bind(s, 'p', 'pencils', { think: 'c' }, 'an instance of another program'); await bind(s, 'p', 'pencils', { think: 'nobody' }, 'no such instance'); await bind(s, 'q', 'pair', { one: 'c' }, 'half bound')
    assert.equal((await s.mount('p', 'pencils', { think: 'think' })).revision, 0, 'the name is still free'); await s.close()
  })
  check('a binding is fixed at creation: with may be omitted later, repeated, but not changed', async w => {
    let s = w.open(); for (const n of ['x', 'y']) await s.mount(n, 'counter'); await s.mount('p', 'pair', { one: 'x', two: 'y' }); ok(await s.run('p', [call('one', ...add(1))])); await s.ask('unmount', { name: 'p' })
    const again = async when => {
      await bind(s, 'p', 'pair', { one: 'y', two: 'x' }, `${when}: a different binding`); await s.mount('p', 'pair'); await s.ask('unmount', { name: 'p' }); await s.mount('p', 'pair', { one: 'x', two: 'y' })
    }
    await again('in process'); await s.close(); s = w.open(); for (const n of ['x', 'y']) await s.mount(n, 'counter'); await again('after a restart')
    ok(await s.run('p', [call('one', ...add(1))])); assert.deepEqual(await s.revs('x', 'y'), [2, 0], 'still bound to x'); await s.close()
  })
  check('two owners bound to one instance share it', async w => {
    const s = w.open(); for (const n of ['x', 'y']) await s.mount(n, 'counter'); await s.mount('p', 'pair', { one: 'x', two: 'y' }); await s.mount('q', 'pair', { one: 'x', two: 'y' })
    ok(await s.run('p', [call('one', ...add(1))])); assert.equal(ok(await s.run('q', [call('one', ...add(2))])).results[0].total, 3); await s.close()
  })
})

suite('denied access', () => {
  check('a core reaches only self, its bindings and its children', async w => {
    const s = w.open(); await s.mount('think'); await s.mount('n', 'counter'); await s.mount('w', 'wired', { brain: 'think' }); await s.mount('top', 'outer', { inner: 'w', tally: 'n' }); await s.mount('t', 'tree')
    ok(await s.run('top', [create('kid', 'tree'), create('sib', 'counter'), sub('kid', [create('g', 'counter')])])); ok(await s.run('w', [create('own', 'counter')]))
    const no = async (from, target, ...what) => blocked(await s.run(from, [call(target, ...(what.length ? what : add(1)))]), `${from} calling ${target}`)
    for (const target of ['n', 'w', 'counter', 'top', 'top/sib', 'nobody', 'kid/g', 'inner/own', '../n', '', null, 'eye']) await no('top', target)
    for (const target of ['tally', 'n', 'top', 'kid']) await no('t', target)
    for (const target of ['sib', 'top', 'top/sib', 'owner', 'parent', 'tally']) { const r = ok(await s.run('top', [sub('kid', [call(target, ...add(1))])])); assert.ok(refused({ args: { value: r.results[0].status === 'ok' ? r.results[0].results[0] : r.results[0] } }), `a child calling ${target}, received ${short(r)}`) }
    assert.deepEqual(await s.revs('n', 'top/sib', 'w/own'), [0, 0, 0], 'nothing was reached'); await s.close()
  })
  check('create is limited to the programs in creates', async w => {
    const s = w.open(); await s.mount('t', 'tree'); await s.mount('think'); await s.mount('w', 'wired', { brain: 'think' })
    for (const p of ['think', 'human', 'pencils', 'shelf', 'nothing']) blocked(await s.run('t', [create('kid', p)]), `creating ${p}`); blocked(await s.run('w', [create('kid', 'strokes')]), 'wired creating strokes')
    assert.deepEqual(await s.revs('t/kid', 'w/kid'), [null, null]); await s.close()
  })
  check('read and persist reach only self and children: not a bound instance', async w => {
    const s = w.open(); await s.mount('x', 'counter'); await s.mount('y', 'counter'); await s.mount('p', 'pair', { one: 'x', two: 'y' }); await s.mount('t', 'tree'); ok(await s.run('t', [create('kid', 'counter')]))
    blocked(await s.run('p', [read('one')]), 'reading a bound instance'); blocked(await s.run('p', [call('one', 'persist', { change: 1 })]), 'persisting in a bound instance'); blocked(await s.run('t', [call('kid', 'persist', { change: 1 })]), 'persisting in a child')
    assert.deepEqual(await s.revs('x', 't/kid'), [0, 0]); await s.close()
  })
  check('no core can call a program that leaves Skai directly', async w => {
    const s = w.open({ delay: '10ms' }); await s.mount('think'); await s.mount('w', 'wired', { brain: 'think' })
    blocked(await s.run('w', [call('brain', 'ask', { text: 'hi' })]), 'calling Think'); await s.close()
  })
  check('internal operations, and those program.json does not list, are denied to everyone but the supervisor', async w => {
    const s = w.open(); await s.mount('t', 'tree'); await s.mount('think'); await s.mount('w', 'wired', { brain: 'think' }); await s.mount('n', 'counter'); await s.mount('top', 'outer', { inner: 'w', tally: 'n' }); ok(await s.run('t', [create('kid', 'tree')])); await s.canvas()
    const forged = { start: 'handle', result: { status: 'ok', text: 'forged' } }
    for (const target of ['t', 't/kid', 'w']) deny(await s.dispatch(target, 'got', forged), `the host forging got on ${target}`)
    blocked(await s.run('t', [call('kid', 'got', forged)]), 'an owner forging it on a child'); blocked(await s.run('top', [call('inner', 'got', forged)]), 'forging it on a bound instance'); blocked(await s.run('t', [call('self', 'got', forged)]), 'forging it on self')
    for (const op of JSON.parse(fs.readFileSync(path.join(w.programs, 'pencils/program.json'))).internal || []) deny(await s.dispatch('canvas', op, forged), `the host forging pencils ${op}`)
    for (const op of ['persist', 'read', 'create', 'restore', 'result', 'nothing']) deny(await s.dispatch('t', op, { change: 1, name: 'z', program: 'counter' }), `the host sending ${op}`)
    blocked(await s.run('t', [call('kid', 'nothing')]), 'an unknown operation on a child')
    assert.deepEqual(await s.revs('t', 't/kid', 'w', 'canvas'), [0, 0, 0, 0]); await s.close()
  })
})
