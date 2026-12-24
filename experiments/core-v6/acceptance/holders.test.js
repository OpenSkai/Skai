'use strict'
const { isDeepStrictEqual } = require('node:util')
const { suite, check, fail, is, same, assert, short, uuid, path } = require('./lib/harness.js')
const { stem, arch, at } = require('./lib/paper.js')
const nowhere = 'h/' + '0'.repeat(64)
const log = async s => (await s.state()).state?.log ?? []

suite('a holder', () => {
  // Folds the core's own `add` here, in this process, over the revisions as read back.
  const fold = async (s, core, last) => { const revs = []; for (const h of last) revs.push(structuredClone(await s.read(h))); return [undefined, null, {}].map(first => { try { return JSON.parse(JSON.stringify(revs.reduce((state, m) => core.add(state, m), first) ?? null)) } catch (e) { return `add threw ${e.message}` } }) }
  check('its state is exactly add over its revisions from the first to the current one, live, after undo and after a restart', async w => {
    const core = require(path.join(w.apps, require('./lib/harness.js').CANVAS, 'cores/canvas.js')); let s = await w.canvas(); const chain = []
    const agree = async why => { const st = await s.state(), all = await fold(s, core, chain); assert.equal(st.handle, chain.at(-1) ?? null); assert.ok(all.some(x => isDeepStrictEqual(x, st.state)), `${why}: state is ${short(st.state)}, add gives ${short(all)}`) }
    const a = await s.place('mark', { path: stem }, at(1, 1)); chain.push(a); await agree('place'); const b = await s.place('mark', { path: arch }, at(1, 8, 1, a)); chain.push(b); chain.push(await s.do('move', { item: a, place: at(9, 9) })); await agree('move')
    chain.push(await s.place('char', { letter: 'h' }, undefined, { items: [a, b] })); await agree('combine'); chain.push(await s.do('remove', { item: chain.at(-1) })); await agree('remove'); chain.pop(); await s.undo(); await agree('undo'); chain.push(await s.place('word', { text: 'hi' }, at(4, 4))); await agree('a change after undo')
    await s.close(); s = await w.canvas(); await agree('restart'); for (const [i, h] of chain.entries()) if (i) assert.equal((await s.read(h)).definition.dependencies[0], chain[i - 1]); await s.close()
  })
  check('undo goes back one revision at a time to null, and the next change continues from there', async w => {
    let s = await w.canvas(); const empty = await s.state(), a = await s.place('word', { text: 'a' }, at()), one = await s.state(), b = await s.place('word', { text: 'b' }, at()); await s.place('word', { text: 'c' }, at())
    assert.equal(empty.handle, null); assert.equal(await s.undo(), b); assert.equal(await s.undo(), a); assert.deepEqual(await s.state(), one); const d = await s.place('word', { text: 'd' }, at(3, 3)); assert.equal((await s.read(d)).definition.dependencies[0], a); assert.deepEqual((await s.items()).map(i => i.item), [a, d])
    await s.close(); s = await w.canvas(); assert.deepEqual((await s.items()).map(i => i.item), [a, d]); assert.equal(await s.undo(), a); assert.equal(await s.undo(), null); assert.deepEqual(await s.state(), empty); await s.read(b)
    await s.close(); s = await w.canvas(); assert.deepEqual(await s.state(), empty); const e = await s.place('word', { text: 'e' }, at()); assert.deepEqual((await s.items()).map(i => i.item), [e]); assert.equal((await s.read(e)).definition.dependencies.length, 2, 'a first revision again'); await s.close()
  })
  check('a revision that comes out as one already recorded still becomes the current one', async w => {
    let s = await w.lab(); const v = n => ({ value: { n } }), a = await s.do('run', v(1)), b = await s.do('run', v(2)); await s.undo(); assert.equal(await s.do('run', v(2)), b, 'the same change to the same revision is the same handle'); assert.deepEqual(await log(s), [{ n: 1 }, { n: 2 }])
    await s.undo(); await s.undo(); assert.equal(await s.do('run', v(1)), a); assert.deepEqual(await log(s), [{ n: 1 }]); await s.close(); s = await w.lab(); assert.deepEqual(await log(s), [{ n: 1 }]); await s.close()
  })
  check('two names are two independent holders, and one application can be mounted twice', async w => {
    let s = await w.canvas(); await s.mount('d'); await s.mount('l', 'lab'); const a = await s.place('word', { text: 'a' }, at()), b = await s.place('word', { text: 'b' }, at(), { target: 'd' }), l = await s.do('run', { value: { x: 1 } }, { target: 'l' })
    const all = async () => { assert.deepEqual((await s.items()).map(i => i.item), [a]); assert.deepEqual((await s.items('d')).map(i => i.item), [b]); assert.equal((await s.state(undefined, 'l')).handle, l) }; await all(); await s.close(); s = await w.canvas(); await s.mount('d'); await s.mount('l', 'lab'); await all(); await s.undo({ target: 'd' }); assert.equal((await s.state()).handle, a); await s.close()
  })
  check('only the root is an instance: another core with add just makes handles', async w => {
    const s = await w.lab(), r = await s.do('run', { do: [{ core: 'tally', args: { n: 1 } }, { core: 'tally', args: { n: 2 } }], parts: [0, 1] }), h = await s.read(r); assert.equal(h.definition.dependencies.length, 2); for (const d of h.definition.dependencies) assert.deepEqual((await s.read(d)).definition, { producer: 'tally@1', dependencies: [] }); await s.close()
  })
})

suite('observers', () => {
  check('whoever acts, "human" if left out, is left holding the thing placed or moved', async w => {
    const s = await w.canvas(), thing = async i => (await s.item(i)).thing, a = await s.place('word', { text: 'a' }, at()), b = await s.place('word', { text: 'b' }, at(), { by: 'ai' })
    assert.deepEqual((await s.observer()).holds, [await thing(a)]); assert.deepEqual((await s.observer('ai')).holds, [await thing(b)]); await s.do('move', { item: b, place: at(1, 1) }, { by: 'human' }); assert.deepEqual((await s.observer()).holds, [await thing(b)])
    const m = await s.place('mark', { path: stem }, at()), c = await s.place('char', { letter: 'l' }, undefined, { by: 'ai', items: [m] }); assert.deepEqual((await s.observer('ai')).holds, [await thing(c)]); await s.close()
  })
  check('an observer is a holder: its revisions are {"holds"} with those handles as dependencies, after the one before', async w => {
    let s = await w.canvas(); const x = (await s.item(await s.place('word', { text: 'x' }, at()))).thing, y = (await s.item(await s.place('word', { text: 'y' }, at()))).thing, start = (await s.observer()).handle
    const one = await s.hold([y, x, y]), two = await s.hold([]), three = await s.hold([x]), ai = await s.hold([x], { by: 'ai' }); let h = await s.read(one); assert.deepEqual(h.value, { holds: [y, x, y] }); assert.deepEqual(h.definition.dependencies, [start, y, x, y])
    h = await s.read(two); assert.deepEqual([h.value, h.definition.dependencies], [{ holds: [] }, [one]]); h = await s.read(three); assert.deepEqual([h.value, h.definition.dependencies], [{ holds: [x] }, [two, x]]); h = await s.read(ai); assert.deepEqual([h.value, h.definition.dependencies], [{ holds: [x] }, [x]], 'the first revision has none before it')
    assert.deepEqual(await s.observer(), { handle: three, holds: [x] }); await s.close(); s = await w.canvas(); assert.deepEqual(await s.observer(), { handle: three, holds: [x] }); assert.deepEqual(await s.observer('ai'), { handle: ai, holds: [x] }); await s.close()
  })
  check('an input depends on the acting observer\'s current handle, if there is one', async w => {
    const s = await w.canvas(), input = async item => { for (const d of (await s.read(item)).definition.dependencies) { const h = await s.read(d); if (h.definition.producer === 'input@1') return h } }
    const a = await s.place('word', { text: 'a' }, at()); assert.deepEqual((await input(a)).definition.dependencies, []); const mine = (await s.observer()).handle, b = await s.place('word', { text: 'b' }, at(), { by: 'ai' }); assert.deepEqual((await input(b)).definition.dependencies, [], 'the ai had done nothing before')
    const c = await s.place('word', { text: 'c' }, at()); assert.deepEqual((await input(c)).definition.dependencies, [mine]); const held = await s.hold([(await s.item(a)).thing], { by: 'ai' }), d = await s.place('word', { text: 'd' }, at(), { by: 'ai' }); assert.deepEqual((await input(d)).definition.dependencies, [held]); await s.close()
  })
  check('holding does not change the root, undo does not change an observer, and observers do not change each other', async w => {
    const s = await w.canvas(), a = await s.place('word', { text: 'a' }, at()), root = await s.state(); await s.hold([(await s.item(a)).thing], { by: 'ai' }); assert.deepEqual(await s.state(), root); await s.place('word', { text: 'b' }, at()); const ai = await s.observer('ai'), human = await s.observer(); await s.undo({ by: 'ai' }); assert.deepEqual([await s.observer('ai'), await s.observer()], [ai, human]); await s.close()
  })
  check('holding a handle that was never recorded is refused', async w => {
    const s = await w.canvas(); await s.place('word', { text: 'a' }, at()); const was = await s.observer(); for (const handles of [[nowhere], [was.handle, nowhere], ['x'], 'x', undefined, [7]]) fail(await s.ask('hold', { target: 'c', handles }), `hold ${short(handles)}`); assert.deepEqual(await s.observer(), was); await s.close()
  })
  check('a request that ends without hold leaves its observer as it was; hold decides exactly what is held', async w => {
    const s = await w.lab(); await s.do('run', { value: { n: 1 } }); assert.equal((await s.observer()).handle, null); await s.do('run', { do: [{ core: 'node', args: { value: { n: 1 } } }, { core: 'node', args: { value: { n: 2 } } }], hold: [1, 0] }); const { holds } = await s.observer(); assert.deepEqual([(await s.read(holds[0])).value, (await s.read(holds[1])).value], [{ n: 2 }, { n: 1 }]); await s.close()
  })
})

suite('retries', () => {
  check('dispatch, hold and undo are remembered by id: a retry gives the exact original reply and does nothing, also later and after a restart', async w => {
    let s = await w.canvas(); const ids = [uuid(), uuid(), uuid(), uuid()], first = await s.dispatch('c', 'place', { core: 'mark', args: { path: stem }, place: at() }, { id: ids[0] }), thing = (await s.items())[0].thing
    const second = await s.dispatch('c', 'place', { core: 'mark', args: { path: stem }, place: at() }, { id: ids[1] }), held = await s.ask('hold', { target: 'c', handles: [thing] }, { id: ids[2] }), undone = await s.ask('undo', { target: 'c' }, { id: ids[3] }); is(undone, { status: 'ok', handle: first.value.handle }, 'undo')
    await s.place('word', { text: 'later' }, at()); const was = [await s.state(), await s.observer()]
    const again = async () => { for (let i = 0; i < 2; i++) { same(await s.ask('undo', { target: 'c' }, { id: ids[3] }), undone, 'undo'); same(await s.ask('hold', { target: 'c', handles: [thing] }, { id: ids[2] }), held, 'hold'); for (const [n, r] of [first, second].entries()) same(await s.dispatch('c', 'place', { core: 'mark', args: { path: stem }, place: at() }, { id: ids[n] }), r, 'place') } assert.deepEqual([await s.state(), await s.observer()], was, 'retries change nothing') }
    await again(); await s.close(); s = await w.canvas(); await again(); await s.close()
  })
  check('a refusal is not recorded and runs again if retried', async w => {
    let s = await w.lab(); const id = uuid(), args = { do: [{ needs: 1 }], value: { late: true } }; fail(await s.dispatch('c', 'run', args, { id })); fail(await s.dispatch('c', 'run', args, { id })); await s.do('run', { value: { n: 1 } }); const r = await s.dispatch('c', 'run', args, { id }); assert.equal(r.value.status, 'ok', short(r)); same(await s.dispatch('c', 'run', args, { id }), r, 'now it is remembered'); assert.deepEqual(await log(s), [{ n: 1 }, { late: true }]); await s.close()
  })
  check('the same line sent twice at once happens once, and many requests at once all happen in one unbroken chain', async w => {
    const s = await w.canvas(), id = uuid(), args = { core: 'word', args: { text: 'hi' }, place: at() }, [a, b] = await Promise.all([s.dispatch('c', 'place', args, { id }), s.dispatch('c', 'place', args, { id })]); same(a, b, 'both lines'); assert.equal((await s.items()).length, 1)
    const all = await Promise.all(Array.from({ length: 16 }, (_, i) => s.place('char', { letter: 'h' }, at(i, 0), { by: i % 2 ? 'ai' : 'human' }))), items = await s.items(); assert.equal(items.length, 17); assert.deepEqual(items.slice(1).map(i => i.item).sort(), [...all].sort()); for (let i = 1; i < items.length; i++) assert.equal((await s.read(items[i].item)).definition.dependencies[0], items[i - 1].item); await s.close()
  })
})
