'use strict'
const { suite, check, fail, assert, short, uuid, canonical, hash, handleOf, CANVAS, until, descendants, fs, path } = require('./lib/harness.js')
const { made, strokes, unmoved, at, stem, arch } = require('./lib/paper.js')
const node = (args = {}, more) => ({ core: 'node', args, ...more }), leaf = n => node({ value: { leaf: n } }), leafHandle = n => handleOf('node@1', [], { leaf: n })
const log = async s => (await s.state()).state?.log ?? []

suite('cores of an application of our own', () => {
  check('yield gives exactly {handle, definition, value}, and what a core returns becomes its handle, repeats included', async w => {
    const s = await w.lab(), r = await s.read(await s.do('run', { do: [leaf(1), node({ value: { up: 1 }, do: [leaf(2)], parts: [0, 0] }), { read: leafHandle(1) }], parts: [1, 0, 1], echo: true })), [a, b, c] = r.value.got
    assert.deepEqual(a, { handle: leafHandle(1), definition: { producer: 'node@1', dependencies: [] }, value: { leaf: 1 } }); assert.deepEqual(c, a, 'read gives the same thing'); assert.deepEqual(b, { handle: hash(b), definition: { producer: 'node@1', dependencies: [leafHandle(2), leafHandle(2)] }, value: { up: 1 } })
    assert.deepEqual(r.definition, { producer: 'lab@1', dependencies: [b.handle, a.handle, b.handle], previous: null }); assert.deepEqual(await s.read(b.handle), b); await s.read(leafHandle(2)); await s.close()
  })
  check('event is {op, args, parts, input}, and every core in a request gets the same input', async w => {
    const s = await w.lab(), id = uuid(), inner = node({ echo: true }, { op: 'look', parts: [0] }), args = { do: [leaf(1), inner], echo: true, parts: ['input'] }, r = await s.read(await s.do('run', args, { id })), v = r.value, n = v.got[1].value
    assert.equal(v.op, 'run'); assert.deepEqual(v.args, args); assert.deepEqual(v.parts, []); assert.deepEqual([n.op, n.args, n.parts, n.input], ['look', inner.args, [leafHandle(1)], v.input]); const input = await s.read(v.input); assert.equal(input.definition.producer, 'input@1'); assert.equal(input.value.id, id); assert.deepEqual(Object.keys(input.value).sort(), ['args', 'id', 'op']); assert.ok(canonical(input.value.args).includes(canonical(args))); await s.close()
  })
  check('make is given the holder\'s state', async w => {
    const s = await w.lab(); await s.do('run', { value: { n: 1 } }); await s.do('run', { value: { n: 2 } }); assert.deepEqual((await s.read(await s.do('run', { echo: true }))).value.state, { log: [{ n: 1 }, { n: 2 }] }); await s.close()
  })
  check('a refusal or a throw at any depth ends the whole request: nothing is recorded and no state changes', async w => {
    let s = await w.lab(); await s.do('run', { value: { n: 0 } }); const was = await s.state(); let who = await s.observer(), n = 100; const lost = []
    for (const end of [{ refuse: 'no' }, { throw: 'oops' }, { core: 'nothing' }, { core: 'menu', args: { name: 'soup' } }, { read: 'h/' + 'f'.repeat(64) }]) for (const depth of [0, 1, 3]) {
      let work = { do: [leaf(++n), end], value: { after: n } }; lost.push(n); for (let d = 0; d < depth; d++) { work = { do: [leaf(++n), node(work), leaf(++n)], parts: [0, 1, 2] }; lost.push(n - 1, n) } fail(await s.dispatch('c', 'run', work), `${short(end)} at depth ${depth}`)
    }
    const nothing = async () => { assert.deepEqual(await s.state(), was); assert.deepEqual(await s.observer(), who); for (const n of lost) await s.unreadable(leafHandle(n), `a core before the refusal made leaf ${n}, which must be gone`) }
    await nothing(); await s.do('run', { do: [leaf(lost[0])], parts: [0] }); await s.read(leafHandle(lost[0])); await s.undo(); who = await s.observer(); lost.shift(); await nothing(); await s.close(); s = await w.lab(); await nothing(); await s.close()
  })
  check('a core cannot catch another\'s refusal: it still ends the whole request', async w => {
    const s = await w.lab(); for (const end of [{ refuse: 'no' }, { throw: 'oops' }]) fail(await s.dispatch('c', 'run', { do: [leaf(1), { ...node({ do: [end] }), catch: true }], value: {} }), short(end)); assert.deepEqual(await log(s), []); await s.unreadable(leafHandle(1), 'nothing in it is recorded'); await s.close()
  })
  check('on the canvas too: a word that fails at its last letter leaves none of its chars behind', async w => {
    const other = await w.child().canvas(), q = (await other.item(await other.place('char', { letter: 'q' }, at()))).thing, parts = [...(await other.crawl([q])).keys()]; await other.close()
    const s = await w.canvas(); await s.place('mark', { path: stem }, at()); const was = [await s.state(), await s.observer()]; fail(await s.dispatch('c', 'place', { core: 'word', args: { text: 'qqq日' }, place: at() }), 'word'); assert.deepEqual([await s.state(), await s.observer()], was); for (const h of parts) await s.unreadable(h, 'a char or mark of the refused word')
    assert.equal((await s.item(await s.place('char', { letter: 'q' }, at()))).thing, q); await s.read(q); await s.close()
  })
  check('a refused request adds nothing to the journal', async w => {
    const s = await w.lab(), size = async () => { await s.ask('flush', {}); return w.size() }; await s.do('run', { value: { n: 1 } }); await size(); const a = await size(), b = await size(); fail(await s.dispatch('c', 'run', { do: [leaf('x'.repeat(5000)), { refuse: 'no' }] })); const c = await size(); assert.equal(c - b, b - a, `the journal grew by ${c - b} bytes`); await s.close()
  })
  check('a commit that depends on something never recorded is refused, and the next request works', async w => {
    let s = await w.lab(); const ok = await s.do('run', { value: { n: 1 } }), ghost = 'h/' + '1'.repeat(64)
    for (const args of [{ parts: [ghost] }, { do: [node({ parts: [ghost], value: { bad: 1 } })], parts: [0] }, { do: [leaf(7)], parts: [0, 'nonsense'] }]) { fail(await s.dispatch('c', 'run', args), short(args)); assert.equal((await s.state()).handle, ok) }
    await s.unreadable(leafHandle(7), 'part of a refused commit'); const next = await s.do('run', { value: { n: 2 } }); assert.equal((await s.read(next)).definition.previous, ok); await s.close(); s = await w.lab(); assert.deepEqual(await log(s), [{ n: 1 }, { n: 2 }]); await s.close()
  })
  check('an application that ends its process halfway changes nothing, and the next request works', async w => {
    const s = await w.lab(); await s.mount('d', 'lab'); await s.do('run', { value: { n: 1 } }); await s.do('run', { value: { n: 9 } }, { target: 'd' }); fail(await s.dispatch('c', 'run', { do: [leaf(1), node({ do: [{ exit: true }] })] }), 'exit'); await s.unreadable(leafHandle(1), 'made before the exit'); await s.do('run', { value: { n: 2 } }); assert.deepEqual(await log(s), [{ n: 1 }, { n: 2 }]); assert.deepEqual((await s.state(undefined, 'd')).state.log, [{ n: 9 }]); await s.close()
  })
  check('a process killed between requests is replaced and the state is the same', async w => {
    const s = await w.canvas(); await s.place('word', { text: 'hi' }, at()); const was = await s.state(), pids = descendants(s.child.pid); assert.ok(pids.length, 'expected an application process'); for (const p of pids) try { process.kill(p, 'SIGKILL') } catch {}
    await until(async () => assert.deepEqual(await s.state(), was) ?? true, 'the same state'); await s.place('word', { text: 'yo' }, at()); assert.equal((await s.items()).length, 2); await s.close()
  })
  check('files a core needs sit beside it', async w => {
    const s = await w.lab(), h = await s.read(await s.do('run', { do: [{ core: 'menu', args: { name: 'cake' } }], parts: [0] })); assert.deepEqual((await s.read(h.definition.dependencies[0])).value, { name: 'cake', price: 5 }); await s.close()
  })
  check('handles hash awkward values correctly: canonical JSON, with -0 as 0', async w => {
    let s = await w.lab(); const values = [{ b: 1, a: { d: 1, c: [] } }, { n: [0.1, 1e21, 1e-7, 123456789012345680000, 5e-324, -1.5] }, { t: 'a\u2028b <&> "q" \\ \u0007 \u007f 日本 🎨' }, { '': 0, 'é': 1, Z: 2, a: 3, 10: 4, 9: 5 }, { list: [null, true, false, [], {}] }], handles = []
    for (const value of values) { const h = await s.do('run', { value }); assert.deepEqual((await s.read(h)).value, value); handles.push(h) }
    const zero = await s.do('run', { do: [node({ strange: 'minus' }), node({ value: { v: 0 } })], parts: [0, 1] }), d = (await s.read(zero)).definition.dependencies; assert.equal(d[0], d[1], '-0 and 0 are the same value'); await s.close(); s = await w.lab(); for (const [i, h] of handles.entries()) assert.deepEqual((await s.read(h)).value, values[i]); await s.close()
  })
  check('-0 in a request is written as 0', async w => {
    const s = await w.canvas(), id = uuid(); s.sent.set(id, 'dispatch'); const p = s.next(id); s.raw(`{"id":"${id}","op":"dispatch","args":{"target":"c","op":"place","args":{"core":"mark","args":{"path":[[0,0],[-0.0,1.50]]},"place":{"from":null,"dx":-0,"dy":0,"scale":1}}}}`); const { value } = await p; assert.equal(value.status, 'ok', short(value)); await s.crawl([value.handle, (await s.observer()).handle]); await s.close()
  })
})

suite('a new kind of thing', () => {
  // Its own shape, unknown to every other core: marks around a circle.
  const star = `module.exports = { *make(state, event) {
    const { rays = 3, at } = event.args || {}
    if (event.parts && event.parts.length) return { value: { bound: true, at }, parts: event.parts }
    if (!(rays > 1)) return { refuse: 'a star needs rays' }
    const parts = [], places = []
    for (let i = 0; i < rays; i++) { const m = yield { core: 'mark', op: event.op, args: { path: [[0, 0], [10, i]] }, parts: [] }; parts.push(m.handle); places.push({ dx: 0, dy: i, scale: 1 }) }
    return { value: { rays, at: places }, parts }
  } }`
  check('a core dropped in as a new file works, with no other change', async w => {
    let s = await w.canvas(); const word = await s.place('word', { text: 'hi' }, at(3, 4)), was = await s.state(); fail(await s.dispatch('c', 'place', { core: 'star', args: {}, place: at() }), 'before the file exists'); await s.close()
    w.file(CANVAS, 'cores/star.js', star); s = await w.canvas(); assert.deepEqual(await s.state(), was); const a = await s.place('star', { rays: 5 }, at(50, 60, 2, word)); fail(await s.dispatch('c', 'place', { core: 'star', args: { rays: 1 }, place: at() }), 'its own refusal')
    const h = await s.read((await s.item(a)).thing); assert.ok(made(h, 'star')); assert.equal(h.value.rays, 5); assert.equal(h.definition.dependencies.length, 5); const m = await s.place('mark', { path: arch }, at(1, 1, 2, a)), before = await strokes(s, await s.items())
    const b = await s.place('star', {}, undefined, { items: [m, a, word] }); unmoved(before, await strokes(s, await s.items()), 'combined by the new core'); assert.equal((await s.read((await s.item(b)).thing)).value.bound, true); const live = await s.state(); await s.do('move', { item: b, place: at(1, 1) }); await s.undo(); await s.close(); s = await w.canvas(); assert.deepEqual(await s.state(), live); await s.close()
  })
  check('a new version of an application keeps its state; what it makes from then on carries the new version', async w => {
    let s = await w.lab(); const a = await s.do('run', { do: [leaf(1)], parts: [0], value: { n: 1 } }); await s.close(); const f = path.join(w.apps, 'lab/app.json'); fs.writeFileSync(f, JSON.stringify({ ...JSON.parse(fs.readFileSync(f)), version: 2 }))
    s = await w.lab(); assert.deepEqual(await log(s), [{ n: 1 }]); const b = await s.read(await s.do('run', { do: [leaf(1)], parts: [0], value: { n: 2 } })); assert.equal(b.definition.producer, 'lab@2'); assert.deepEqual([b.definition.previous, b.definition.dependencies], [a, [handleOf('node@2', [], { leaf: 1 })]]); assert.deepEqual(await log(s), [{ n: 1 }, { n: 2 }]); await s.close(); s = await w.lab(); assert.deepEqual(await log(s), [{ n: 1 }, { n: 2 }]); assert.equal(await s.undo(), a); await s.close()
  })
  check('an application that does not load is refused and takes nothing else down', async w => {
    const s = await w.canvas(); for (const app of ['broken', 'rootless']) { const r = await s.ask('mount', { name: app, app }); if (r.value.status !== 'failed') fail(await s.dispatch(app, 'run', {}), app) } await s.place('word', { text: 'hi' }, at()); await s.close()
  })
})
