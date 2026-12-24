'use strict'
const { suite, check, val, mark, deny, is, same, ok, uuid, sleep, assert, add, persist, create, call, sub, flush } = require('./lib/harness.js')
const tree = [persist('r'), create('kid', 'tree'), sub('kid', [persist('k')])]

suite('retrying a request', () => {
  check('a committed request gets its original reply exactly: handle, value and definition, in process and after restarts', async w => {
    let s = w.open(); const open = async () => { await s.canvas(); await s.mount('t', 'tree'); await s.mount('c', 'counter') }; await open(); await s.dispatch('canvas', 'open', { conversation: 'talk' })
    const list = [['canvas', 'stroke', mark()], ['canvas', 'note', { conversation: 'talk', id: 'a', text: 'a', width: 10, height: 10 }], ['canvas', 'strike', { conversation: 'talk', id: 'a', mark: mark(1) }], ['t', 'run', { do: tree }], ['c', 'add', { by: 2 }]].map(q => [q, uuid()])
    const first = []; for (const [q, id] of list) first.push(await s.dispatch(...q, { id })); await s.dispatch('c', ...add(9)); await s.dispatch('canvas', 'stroke', mark(2)); await s.run('t', [persist('more')])
    const names = ['canvas', 'canvas/strokes', 'canvas/talk', 't', 't/kid', 'c'], revs = await s.revs(...names)
    const again = async when => { for (const [i, [q, id]] of list.entries()) same(await s.dispatch(...q, { id }), first[i], `${q[0]} ${q[1]}, ${when}`); assert.deepEqual(await s.revs(...names), revs, when) }
    await again('in process'); await s.close(); for (let i = 1; i < 3; i++) { s = w.open(); await open(); await again(`after restart ${i}`); await s.close() }
  })
  check('no commit, so it runs again: a request that failed or was denied can succeed later under the same id', async w => {
    const s = w.open(); const id = uuid(); deny(await s.dispatch('c', ...add(1), { id }), 'not mounted yet'); await s.mount('c', 'counter'); is(await s.dispatch('c', ...add(1), { id }), { status: 'accepted', revision: 1, total: 1 }, 'the same id once mounted')
    await s.mount('t', 'tree'); const bad = uuid(), steps = [persist('x'), { throw: 'always' }]; for (let i = 0; i < 2; i++) assert.equal(val(await s.run('t', steps, undefined, { id: bad })).status, 'failed'); assert.deepEqual(await s.revs('t', 'c'), [0, 1]); await s.close()
  })
  check('the same id with different content is denied, in process and after a restart', async w => {
    let s = w.open(); const id = uuid(); const open = async () => { for (const n of ['c', 'd']) await s.mount(n, 'counter'); await s.mount('t', 'tree') }; await open(); const r = await s.dispatch('c', ...add(2), { id }); const seen = uuid(); const v = await s.dispatch('t', 'see', {}, { id: seen, view: ['c'] })
    const probe = async when => {
      deny(await s.dispatch('c', ...add(3), { id }), `other args ${when}`); deny(await s.dispatch('d', ...add(2), { id }), `other target ${when}`); deny(await s.dispatch('c', 'save', { by: 2 }, { id }), `other operation ${when}`); deny(await s.dispatch('t', 'see', {}, { id: seen, view: ['d'] }), `other view ${when}`)
      same(await s.dispatch('c', ...add(2), { id }), r, `the original ${when}`); same(await s.dispatch('t', 'see', {}, { id: seen, view: ['c'] }), v, `the original view ${when}`); assert.deepEqual(await s.revs('c', 'd'), [1, 0])
    }
    await probe('in process'); await s.close(); s = w.open(); await open(); await probe('after a restart'); await s.close()
  })
  check('search, mount, unmount and flush always run when asked, whatever their id', async w => {
    let s = w.open(); const m = uuid(), f = uuid(), u = uuid(), args = { name: 'c', program: 'counter' }; await s.ask('mount', args, m); await s.ask('flush', {}, f); await s.dispatch('c', ...add(1)); const r = await s.ask('flush', {}, f); is(r, { status: 'flushed' }, 'flush again'); assert.equal(r.saved, true)
    await s.ask('unmount', { name: 'c' }, u); deny(await s.dispatch('c', ...add(1)), 'unmounted'); is(await s.ask('mount', args, m), { status: 'mounted', revision: 1, copy: 'ok' }, 'mounted again under the old id'); await s.dispatch('c', ...add(1)); await s.ask('unmount', { name: 'c' }, u); deny(await s.dispatch('c', ...add(1)), 'unmounted again under the old id')
    await s.close(); s = w.open(); is(await s.ask('mount', args, m), { status: 'mounted', revision: 2, copy: 'ok' }, 'after a restart'); is(await s.dispatch('c', ...add(1)), { status: 'accepted', revision: 3, total: 3 }, 'really mounted'); await s.close()
  })
  check('a retry sent before the original has replied applies once', async w => {
    const s = w.open(); await s.mount('t', 'tree'); const id = uuid(); const [a, b] = [s.run('t', tree, undefined, { id }), s.run('t', tree, undefined, { id })]; b.catch(() => {}); ok(await a)
    const late = await Promise.race([b, sleep(2500).then(() => null)]); if (late) same(late, await a, 'the overlapping retry'); else w.note('ambiguous: the overlapping retry line got no reply of its own'); assert.deepEqual(await s.revs('t', 't/kid'), [1, 1]); await s.close()
  })
  check('after SIGKILL with work in flight, every request is applied exactly once', async w => {
    let s = w.open(); await s.mount('t', 'tree'); ok(await s.run('t', [create('kid', 'counter')], flush)); const ids = Array.from({ length: 10 }, uuid), steps = [persist('x'), call('kid', ...add(1)), persist('y')]
    const sent = ids.map((id, i) => s.trySend('t', 'run', { do: steps, end: { flush: i % 2 === 0 } }, { id })); await sent[3]; await s.kill(); await Promise.all(sent); const old = new Map(s.replies.map(r => [r.id, r])); const saved = ids.filter(id => old.get(id)?.saved).length
    s = w.open(); const at = (await s.mount('t', 'tree')).revision; assert.ok(at % 2 === 0 && at >= 2 * saved, `reopened at revision ${at} with ${saved} saved replies`); const kid = (await s.revs('t/kid'))[0]; assert.equal(kid * 2, at, 'both instances hold the same requests')
    for (const [i, id] of ids.entries()) { const r = await s.dispatch('t', 'run', { do: steps, end: { flush: i % 2 === 0 } }, { id }); ok(r); if (old.get(id)?.saved) same(r, old.get(id), `request ${i}`) } assert.deepEqual(await s.revs('t', 't/kid'), [20, 10]); await s.close()
  })
})
