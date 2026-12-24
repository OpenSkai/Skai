'use strict'
const { suite, check, val, mark, deny, is, uuid, count, recorded, sleep, short, assert } = require('./lib/harness.js')

suite('retrying a request', () => {
  check('a finished request returns the original result and original revision, in process and after a restart', async w => {
    let s = w.open(); await s.mount('canvas', 'pencils'); await s.mount('c', 'counter'); await s.mount('human')
    const stroke = uuid(), add = uuid()
    const r1 = await s.dispatch('canvas', 'stroke/create', mark(), stroke), a1 = await s.dispatch('c', 'add', { by: 2 }, add)
    for (let i = 1; i < 3; i++) { await s.dispatch('canvas', 'stroke/create', mark(i)); await s.dispatch('c', 'add', { by: 10 }) }
    const again = async where => {
      is(await s.dispatch('canvas', 'stroke/create', mark(), stroke), val(r1), `stroke ${where}`)
      is(await s.dispatch('c', 'add', { by: 2 }, add), val(a1), `add ${where}`)
      assert.equal(await count(s, 'canvas'), 3, `strokes ${where}`); assert.equal(await count(s, 'c'), 3, `adds ${where}`)
    }
    await again('in process'); await s.close()
    for (const where of ['after one restart', 'after two restarts']) {
      s = w.open(); await s.mount('canvas', 'pencils'); await s.mount('c', 'counter'); await s.mount('human'); await again(where); await s.close()
    }
  })
  check('the same id with different content is denied, in process and after a restart', async w => {
    let s = w.open(); await s.mount('c', 'counter'); await s.mount('d', 'counter'); await s.mount('human')
    const id = uuid(); const r = await s.dispatch('c', 'add', { by: 2 }, id)
    const probe = async where => {
      deny(await s.dispatch('c', 'add', { by: 3 }, id), `other args ${where}`)
      deny(await s.dispatch('d', 'add', { by: 2 }, id), `other target ${where}`)
      deny(await s.dispatch('c', 'save', { by: 2 }, id), `other operation ${where}`)
      deny(await s.ask('flush', {}, id), `other host request ${where}`)
      is(await s.dispatch('c', 'add', { by: 2 }, id), val(r), `the original ${where}`)
      assert.equal(await count(s, 'c'), 1); assert.equal(await count(s, 'd'), 0)
    }
    await probe('in process'); await s.close()
    s = w.open(); await s.mount('c', 'counter'); await s.mount('d', 'counter'); await s.mount('human'); await probe('after a restart'); await s.close()
  })
  check('equal content under two ids is two changes', async w => {
    const s = w.open(); await s.mount('canvas', 'pencils')
    is(await s.dispatch('canvas', 'stroke/create', mark()), { status: 'committed', revision: 1 }, 'first')
    is(await s.dispatch('canvas', 'stroke/create', mark()), { status: 'committed', revision: 2 }, 'second')
    await s.close()
  })
  check('a retry sent before the original has replied applies once', async w => {
    const s = w.open(); await s.mount('canvas', 'pencils'); await s.mount('c', 'counter'); await s.mount('human')
    const a = uuid(), b = uuid()
    const all = [s.trySend('canvas', 'stroke/create', mark(), a), s.trySend('c', 'add', { by: 4 }, b), s.trySend('canvas', 'stroke/create', mark(), a), s.trySend('c', 'add', { by: 4 }, b)]
    is(await all[0], { status: 'committed', revision: 1 }, 'stroke'); is(await all[1], { status: 'accepted', revision: 1, total: 4 }, 'add')
    all.slice(2).forEach(p => p.catch(() => {}))
    assert.equal(await count(s, 'canvas'), 1); assert.equal(await count(s, 'c'), 1)
    const late = await Promise.race([Promise.all(all.slice(2)), sleep(3000).then(() => null)])
    if (!late) w.note('ambiguous: the overlapping retry line got no reply of its own')
    else { is(late[0], { status: 'committed', revision: 1 }, 'overlapping stroke retry'); is(late[1], { status: 'accepted', revision: 1, total: 4 }, 'overlapping add retry') }
    await s.close()
  })
  check('a killed process does not leave anything in limbo: retries after SIGKILL are definite', async w => {
    let s = w.open(); await s.mount('canvas', 'pencils'); await s.mount('c', 'counter')
    const strokes = Array.from({ length: 8 }, uuid), adds = Array.from({ length: 8 }, uuid)
    const sent = [...strokes.map((id, i) => s.trySend('canvas', 'stroke/create', mark(i), id)), ...adds.map(id => s.trySend('c', 'add', { by: 1 }, id))]
    await sent[2]; await s.kill(); await Promise.all(sent)
    const savedStrokes = s.replies.filter(r => strokes.includes(r.id) && r.saved).length
    const s0 = s; s = w.open(); const m = await s.mount('canvas', 'pencils'); await s.mount('c', 'counter'); await s.mount('human')
    assert.ok(m.revision >= savedStrokes, `${savedStrokes} strokes were reported saved, revision is ${m.revision}`)
    const seen = new Map(s0.replies.map(r => [r.id, r]))
    for (const [what, ids, send] of [['stroke', strokes, (id, i) => s.dispatch('canvas', 'stroke/create', mark(i), id)], ['add', adds, id => s.dispatch('c', 'add', { by: 1 }, id)]]) {
      const revisions = []
      for (const [i, id] of ids.entries()) {
        const r = await send(id, i); recorded(r, val(r).revision, `${what} ${i + 1}`); revisions.push(val(r).revision)
        if (seen.get(id)?.saved) assert.equal(val(r).revision, val(seen.get(id)).revision, `${what} ${i + 1} was reported saved before the kill`)
      }
      assert.deepEqual(revisions.sort(), [1, 2, 3, 4, 5, 6, 7, 8], `${what}s: each applied exactly once`)
    }
    assert.equal(await count(s, 'canvas'), 8); assert.equal(await count(s, 'c'), 8)
    await s.close()
  })
})
