'use strict'
const { suite, check, fail, refused, assert, short, hash, nameOf, coreHandle, runHandle, actorHandle, CANVAS, until, descendants, fs, path } = require('./lib/harness.js')
const { draw, word, type, combine, move, undo, remove, strokes, unmoved, stem, arch, dot } = require('./lib/paper.js')
const run = (value, parts = []) => ({ value, parts }), node = (value, parts = []) => ({ core: 'node', value, parts }), leaf = n => node({ value: { leaf: n } }), leafHandle = n => hash({ leaf: n })
const log = async s => (await s.state()).state.log, nowhere = 'h/' + 'f'.repeat(64)
const nodeRun = (value, parts, out, core = coreHandle('node', 'lab', 1)) => runHandle(core, hash(value, parts), out)

suite('cores of an application of our own', () => {
  check('the root is given {"value":"act"} made of its current handle and the act, and nothing else', async w => {
    const s = await w.lab(), begin = (await s.state()).handle, r = await s.step(run({ echo: true })); assert.equal(begin, hash('lab')); assert.deepEqual((await s.read(r.handle)).value.input, { handle: r.input, value: 'act', parts: [begin, r.act] }); await s.close()
  })
  check('a yield gives exactly {handle, value, parts}, for a read and for what another core makes, repeats included', async w => {
    const s = await w.lab(), v = await s.read(await s.land(run({ do: [leaf(1), node({ value: { up: 1 }, do: [leaf(2)], parts: [0, 0] }, [0]), { read: leafHandle(1) }], parts: [1, 0, 1], echo: true }))), [a, b, c] = v.value.got
    assert.deepEqual(a, { handle: leafHandle(1), value: { leaf: 1 }, parts: [] }); assert.deepEqual(c, a); assert.deepEqual(b, { handle: hash({ up: 1 }, [leafHandle(2), leafHandle(2)]), value: { up: 1 }, parts: [leafHandle(2), leafHandle(2)] }); assert.deepEqual(v.parts.slice(2), [b.handle, a.handle, b.handle]); await s.read(leafHandle(2)); await s.close()
  })
  check('a core is given {handle, value, parts} of its input and nothing else', async w => {
    const s = await w.lab(), v = await s.read(await s.land(run({ do: [leaf(1), node({ echo: true, tag: 5 }, [0])], echo: true }))); assert.deepEqual(v.value.got[1].value.input, { handle: hash({ echo: true, tag: 5 }, [leafHandle(1)]), value: { echo: true, tag: 5 }, parts: [leafHandle(1)] }); await s.close()
  })
  check('every run of a core is recorded, and the same core given the same input is the same run', async w => {
    let s = await w.lab(); const inner = { value: { up: 1 }, do: [leaf(2)], parts: [0] }, out = hash({ up: 1 }, [leafHandle(2)]), runs = [nodeRun(inner, [], out), nodeRun({ value: { leaf: 2 } }, [], leafHandle(2))]; for (const h of runs) await s.unreadable(h, 'before'); await s.land(run({ do: [node(inner)], parts: [0] })); for (const h of runs) await s.crawl([h])
    await s.land(run({ do: [node(inner), node(inner)], parts: [1] }), { by: 'ai' }); await s.close(); s = await w.lab(); for (const h of runs) await s.crawl([h]); await s.close()
  })
  check('add starts from the beginning with undefined, and is given each version as {handle, value, parts}', async w => {
    const s = await w.lab(), begin = hash('lab'); assert.deepEqual((await s.state()).state, { first: { handle: begin, value: 'lab', parts: [] }, log: [] }); await s.land(run({ value: { n: 1 } })); const v = await s.land(run({ value: { n: 2 } })); assert.deepEqual(await log(s), [{ n: 1 }, { n: 2 }]); assert.deepEqual((await s.state(begin)).state.log, []); await s.close()
  })
  check('a core can yield the root\'s state at one of its versions', async w => {
    const s = await w.lab(), begin = hash('lab'), a = await s.land(run({ value: { n: 1 } })); await s.land(run({ value: { n: 2 } })); const got = (await s.read(await s.land(run({ do: [{ state: begin }, { state: a }, { state: 'before' }], echo: true })))).value.got, wrapped = 'state' in got[0], logs = got.map(g => (wrapped ? g.state : g).log); assert.deepEqual(logs, [[], [{ n: 1 }], [{ n: 1 }, { n: 2 }]]); w.note(`{state} gives ${wrapped ? '{handle, state}' : 'the state itself'}`)
    await s.miss(run({ do: [leaf(1), { state: 0 }] }), {}, 'state of something that is not a version'); await s.close()
  })
  check('a refusal anywhere ends the whole act: it is lost, says why, and nothing the cores made on the way is kept', async w => {
    let s = await w.lab(); const a = await s.land(run({ value: { n: 0 } })), gone = []; let n = 100
    for (const depth of [0, 1, 3]) { let work = { do: [leaf(++n), { refuse: `no ${depth}` }], value: { after: n } }; gone.push(n); for (let d = 0; d < depth; d++) { work = { do: [leaf(++n), node(work), leaf(++n)], parts: [0, 1, 2] }; gone.push(n - 1, n) } const r = await s.lose(run(work), {}, `depth ${depth}`); assert.match(r.why, new RegExp(`no ${depth}`)) }
    const soup = await s.lose(run({ do: [{ core: 'menu', value: { name: 'soup' } }] })); assert.match(soup.why, /not on the menu/); assert.deepEqual((await s.lose(run({ do: [{ refuse: 'no', now: ['before'] }] }))).now, [a], '`now` follows the act in the lost handle')
    for (let round = 0; round < 2; round++) { for (const n of gone) { await s.unreadable(leafHandle(n), `leaf ${n}`); await s.unreadable(nodeRun({ value: { leaf: n } }, [], leafHandle(n)), `the run that made leaf ${n}`) } assert.deepEqual(await log(s), [{ n: 0 }]); await s.close(); s = await w.lab() } await s.close()
  })
  check('a core cannot catch another\'s refusal', async w => { const s = await w.lab(); await s.miss(run({ do: [leaf(1), { ...node({ do: [{ refuse: 'no' }] }), catch: true }] })); await s.unreadable(leafHandle(1), 'nothing is kept'); await s.close() })
  check('a throw, an unknown core, or an unknown handle does not land and keeps nothing, and the next act works', async w => {
    const s = await w.lab(); let n = 0; for (const end of [{ throw: 'oops' }, { core: 'nothing' }, { core: '../lab' }, { read: nowhere }, { state: nowhere }, node({}, [nowhere])]) for (const deep of [false, true]) { const steps = [leaf(++n), end], r = await s.miss(run(deep ? { do: [node({ do: steps })] } : { do: steps }), {}, short(end)); await s.unreadable(leafHandle(n), short(end)); if (!deep) w.note(`${short(end, 60)}: ${r.status}`) }
    for (const parts of [[nowhere], ['nonsense']]) await s.miss(run({ do: [leaf(++n)], parts: [0, ...parts] }), {}, short(parts)); await s.land(run({ value: { n: 1 } })); assert.deepEqual(await log(s), [{ n: 1 }]); await s.close()
  })
  check('the supervisor checks that the first part of a version is the one before it', async w => {
    let s = await w.lab(); const a = await s.land(run({ value: { n: 1 } })), b = await s.land(run({ value: { n: 2 } })); for (const first of [a, hash('lab'), actorHandle('human')]) await s.miss(run({ first, value: { n: 3 } }), {}, short(first)); await s.land(run({ value: { n: 4 } })); await s.close(); s = await w.lab(); assert.deepEqual(await log(s), [{ n: 1 }, { n: 2 }, { n: 4 }]); await s.close()
  })
  check('a core may not make a handle the supervisor makes', async w => { const s = await w.lab(); for (const value of [{ actor: 'boss' }, { core: 'lab', app: 'lab', version: 1 }, { frame: ['lab'] }, 'run', 'work', { lost: 'never' }]) for (const x of [run({ value }), run({ do: [node({ value })], parts: [0] })]) await s.miss(x, {}, short(value)); await s.unreadable(actorHandle('boss'), 'forged'); await s.close() })
  check('an application that ends its process halfway changes nothing, and the next act works', async w => {
    const s = await w.lab(); await s.mount('d', 'lab'); await s.land(run({ value: { n: 1 } })); await s.land(run({ value: { n: 9 } }), { target: 'd' }); const was = await s.state(), r = await s.act(run({ do: [leaf(1), node({ do: [{ exit: true }] })] }), { frame: await s.frame() }); w.note(`the process ending: ${short(r.value)}`); assert.notEqual(r.value.status, 'landed'); assert.deepEqual(await s.state(), was); await s.unreadable(leafHandle(1), 'made before the exit'); await s.land(run({ value: { n: 2 } })); assert.deepEqual(await log(s), [{ n: 1 }, { n: 2 }]); assert.deepEqual((await s.state(undefined, 'd')).state.log, [{ n: 9 }]); await s.close()
  })
  check('a process killed between requests is replaced, and state, frames and acts go on', async w => {
    const s = await w.canvas(), a = await s.land(word('hi')), frame = await s.frame(), was = await s.state(), pids = descendants(s.child.pid); assert.ok(pids.length, 'expected an application process'); for (const p of pids) try { process.kill(p, 'SIGKILL') } catch {} await until(async () => { assert.deepEqual(await s.state(), was); return true }, 'the same state'); await s.land(move(a, 1, 1), { frame }); await s.close()
  })
  check('files a core needs sit beside it', async w => { const s = await w.lab(), v = await s.read(await s.land(run({ do: [{ core: 'menu', value: { name: 'cake' } }], parts: [0] }))); assert.deepEqual((await s.read(v.parts[2])).value, { name: 'cake', price: 5 }); await s.close() })
  check('names are the hash of canonical JSON for awkward values, with -0 as 0', async w => {
    let s = await w.lab(); const values = [{ b: 1, a: { d: 1, c: [] } }, { n: [0.1, 1e21, 1e-7, 123456789012345680000, 5e-324, -1.5] }, { t: 'a\u2028b <&> "q" \\ \u0007 \u007f 日本 🎨' }, { '': 0, 'é': 1, Z: 2, a: 3, 10: 4, 9: 5 }, { list: [null, true, false, [], {}] }, null, 0, 'text', []], names = []
    for (const value of values) { const v = await s.read(await s.land(run({ do: [node({ value })], parts: [0], value: {} }, [run(value)]))); names.push(v.parts[2]); assert.equal(v.parts[2], hash(value)) }
    const zero = await s.read(await s.land(run({ do: [node({ strange: 'minus' }), node({ value: { v: 0 } })], parts: [0, 1] }))); assert.deepEqual(zero.parts.slice(2), [hash({ v: 0 }), hash({ v: 0 })]); await s.close(); s = await w.lab(); for (const [i, h] of names.entries()) assert.deepEqual((await s.read(h)).value, values[i]); await s.close()
  })
})

suite('a new kind of thing, and a new version', () => {
  const star = `module.exports = { *make({ value, parts }) {
    const { rays = 3, at } = value || {}
    if (parts.length) return { value: { bound: true, at: at || parts.map(() => ({ dx: 0, dy: 0 })) }, parts }
    if (!(rays > 1)) return { refuse: 'a star needs rays' }
    const chars = []; for (let i = 0; i < rays; i++) chars.push((yield { core: 'char', value: { letter: 'l' }, parts: [] }).handle)
    return { value: { rays, at: chars.map((_, i) => ({ dx: i, dy: 0 })) }, parts: chars }
  } }`
  check('a core dropped in as a new file works, with no other change', async w => {
    let s = await w.canvas(); const a = await s.land(word('hi', 3, 4)), was = await s.state(); await s.miss(type('star', {})); await s.close(); w.file(CANVAS, 'cores/star.js', star); s = await w.canvas(); assert.deepEqual(await s.state(), was)
    const b = await s.land(type('star', { rays: 5 }, 50, 60, a)); await s.lose(type('star', { rays: 1 })); const h = await s.read((await s.item(b)).thing); assert.deepEqual([h.value.rays, h.parts.length], [5, 5]); const m = await s.land(draw(arch, 1, 1, b)), seen = await strokes(s, await s.items())
    const c = await s.land(combine('star', {}, [m, b, a])); const bound = await s.read((await s.item(c)).thing); assert.equal(bound.value.bound, true); assert.equal(bound.parts.length, 3); unmoved(seen, await strokes(s, await s.items()), 'combined by the new core'); await s.land(undo(c)); await s.close()
  })
  check('a new version of an application keeps its state, and its runs are by the new core', async w => {
    let s = await w.lab(); const a = await s.land(run({ do: [leaf(1)], parts: [0], value: { n: 1 } })); await s.close(); w.install('lab', { ...require('./lib/apps.js').lab, version: 2 }); s = await w.lab(); assert.deepEqual(await log(s), [{ n: 1 }]); await s.unreadable(nodeRun({ value: { leaf: 1 } }, [], leafHandle(1), coreHandle('node', 'lab', 2)), 'not run yet')
    const r = await s.step(run({ do: [leaf(1)], parts: [0], value: { n: 2 } })); assert.equal(r.root, a); assert.deepEqual((await s.read(coreHandle('lab', 'lab', 2))).value, { core: 'lab', app: 'lab', version: 2 }); for (const v of [1, 2]) await s.read(nodeRun({ value: { leaf: 1 } }, [], leafHandle(1), coreHandle('node', 'lab', v))); await s.close()
  })
  check('an application that does not load is refused and takes nothing else down', async w => { const s = await w.canvas(); for (const app of ['broken', 'rootless']) { const r = await s.ask('mount', { name: app, app }); if (!refused(r)) fail(await s.ask('frame', { target: app }), app) } await s.land(word('hi')); await s.close() })
})
