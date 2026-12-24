'use strict'
// Cores of ours: situations 10, 11 and 20's rules of put, "A core", and the table of what may be asked.
const { check, assert, stroke, nameOf, places, content, hash, fs, path, isObject } = require('./lib/harness.js')
const script = (...s) => ({ value: { script: s } }), undone = { put: { '*': 0 }, parts: ['x'], done: 1 }
const end = (put, parts = []) => ({ done: 1, ...(put && { put }), parts })
const lab = (w, o) => w.use('lab').open(o)

check('own-core', '10. A core dropped into -cores works, and has its own state', async w => {
  let s = w.use('chain').open(); const a = await s.lands('human', stroke())
  const one = await s.done('human', { value: { say: 'one' } }, { core: 'chain' }), two = await s.done('ai', { value: { say: 'two' } }, { core: 'chain' }); assert.deepEqual([one.done, two.done], [0, 1])
  const l = await s.look('human', 'chain'), c = await s.look(); assert.deepEqual(l.places.map(p => p[0]), ['last']); assert.deepEqual(l.mine, [one.act]); assert.deepEqual(c.places, [['#' + a.act, nameOf(stroke())]])
  assert.deepEqual(content(l, 'last'), { value: { say: 'two' }, parts: [hash({ say: 'one' })] }); assert.equal(Object.keys(l.handles).length, 2)
  // Neither a frame nor a state of another core.
  await s.refuse({ op: 'act', by: 'human', core: 'chain', frame: c.state, made: { value: { say: 1 } } }); await s.refuse({ op: 'look', by: 'human', core: 'canvas', state: l.state }); await s.refuse({ op: 'look', by: 'human', core: 'no-such-core' })
  await s.close(); s = w.open(); assert.deepEqual((await s.look('human', 'chain')).places, l.places); assert.deepEqual((await s.look()).places, c.places); await s.close()
})
check('two-cores-apart', 'No core sees another\'s places, or another\'s acts', async w => {
  w.use('lab'); w.core('lab2', fs.readFileSync(path.join(w.cores, 'lab.star'), 'utf8')); const s = w.open()
  const a = await s.lands('human', script(end({ here: 0 }, ['one'])), { core: 'lab' })
  const r = await s.done('human', script({ ask: 'read', req: { read: ['here'] } }, { ask: 'change', req: { change: a.act } }, end()), { core: 'lab2' }); assert.deepEqual(r.done.seen, [{ here: [null, 0] }, null])
  const q = await s.done('human', script({ ask: 'read', req: { read: ['here'] } }, { ask: 'change', req: { change: a.act } }, end()), { core: 'lab' }); assert.deepEqual(q.done.seen[0], { here: [0, a.act] }); assert.equal(q.done.seen[1].act, a.act)
  await s.refused('human', { value: { undo: a.act } }); await s.close()
})
check('replaced-core', 'A core keeps its places whatever its source is, and -cores replaces a built-in core of the same name', async w => {
  let s = w.open(); const a = await s.lands('human', stroke(), { id: 'first' }), f = a.frame; await s.close()
  w.core('canvas', 'def run(input):\n    return {"value": {"done": "mine", "put": {"*": 0}}, "parts": ["' + 'x' + '"]}\n'); s = w.open()
  await s.fails('human', stroke(1), { frame: f }); assert.deepEqual(await s.act('human', stroke(), { frame: s.world.runs[0].looks[0].state, id: 'first' }), a, 'a retry runs nothing'); await s.close()
  w.core('canvas', 'def run(input):\n    return {"value": {"done": "mine", "put": {"*": 0}}, "parts": [input["parts"][3]["handle"]]}\n'); s = w.open()
  assert.equal((await s.done('human', { value: 'anything' }, { frame: f })).done, 'mine'); const l = await s.look(); assert.equal(l.places.length, 2); assert.equal(l.places[0][0], '#' + a.act); await s.close(); w.canvas = false
})
check('failing-cores', '11. A core that throws, loops, or puts a wrong index: nothing is put, and the log shows why', async w => {
  const s = w.use('odd', 'lab').open(), f = (await s.look('human', 'odd')).state, g = (await s.look('human', 'lab')).state, acts = []
  const none = ['throw', 'divide', 'loop'], some = ['nothing', 'function', 'cycle', 'infinite', 'nan', 'big', 'half']
  for (const k of [...none, ...some]) acts.push([k, await s.fails('human', { value: { odd: k } }, { core: 'odd', frame: f })])
  const N = { value: 1, parts: [] }, D = (put, parts = [N]) => ({ value: { done: 1, put }, parts })
  const wrong = [5, 'x', true, [], {}, { value: {} }, { value: null, parts: [] }, { value: 'done', parts: [] }, { value: { ask: 'read' }, parts: [] }, { value: { ask: 'read' }, parts: [N] }, { value: { ask: 'read' }, parts: [N, N, N] },
    D({ '*': 1 }), D({ '*': -1 }), D({ '*': 0.5 }), D({ '*': '0' }), D({ '*': 0 }, []), D({ '*': [0] }), D({ '*': [] }), D({ '*': [0, 1, 2] }), D({ '*': [1, 0] }), D({ '*': {} }), D([0]), D('x'), D({ a: 0, b: 9 }), D({ '*': 0 }, [7]), D({ '*': 0 }, ['nothing']), D({ '*': 0 }, 'x'), D({ '*': 0 }, [hash('nowhere')]), D({ '*': 0 }, [{ value: 1, parts: [hash('nowhere')] }])]
  for (const r of wrong) acts.push([r, await s.fails('human', script({ return: r }), { core: 'lab', frame: g })])
  assert.deepEqual([(await s.look('human', 'odd')).state, (await s.look('human', 'lab')).state], [f, g], 'nothing is put'); await s.close()
  const { byN, H } = w.audit()
  for (const [k, r] of acts) {
    const a = byN.get(r.act), z = H(a.crossings.at(-1).z).value; assert.equal(a.crossings.length, 2); assert.equal(z.failed, r.failed)
    if (none.includes(k)) assert.ok(!('returned' in z), `${k} returned nothing`); else if (some.includes(k)) assert.ok('returned' in z, `${k} returned something`); else assert.deepEqual(z.returned, k, 'what it returned')
    if (k === 'function' || k === 'cycle') assert.equal(typeof z.returned, 'string', 'Starlark\'s text for it')
  }
})
check('core-that-does-not-load', 'A core that uses load, or is not Starlark, publishes nothing', async w => {
  for (const [name, source] of [['loads', 'load("other.star", "x")\ndef run(input):\n    return {"value": {"done": 1}, "parts": []}\n'], ['broken', 'def run(input:\n'], ['norun', 'x = 1\n']]) {
    const v = w.child().core(name, source), s = v.open(), l = await s.send({ op: 'look', by: 'human', core: name })
    if (l?.state) { const r = await s.ask({ op: 'act', by: 'human', core: name, frame: l.state, made: { value: 1 } }); assert.ok('error' in r || 'failed' in r, JSON.stringify(r)); assert.equal((await s.look('human', name)).state, l.state) } else v.altered = !v.size()
    if (name === 'loads') w.keep = v.log
    await s.end()
  }
})
check('core-may', 'A core may run for a while; print does nothing; whole numbers arrive as integers and leave canonical', async w => {
  const s = w.use('odd').open(), o = { core: 'odd', frame: (await s.look('human', 'odd')).state }, d = async v => (await s.done('human', { value: v }, o)).done
  assert.equal(await d({ odd: 'long enough' }), 199990000); assert.equal(await d({ odd: 'print' }), 'printed'); assert.equal(s.orphans.length, 0)
  assert.deepEqual(await d({ odd: 'types', v: [1, 1.0, 1.5, 1e21, -0, '1', true, null, [], {}] }), ['int', 'int', 'float', 'int', 'int', 'string', 'bool', 'NoneType', 'list', 'dict'])
  assert.equal(await d({ odd: 'exact' }), 2 ** 70); assert.equal(await d({ odd: 'whole' }), 3); assert.equal(await d({ odd: 'minus zero' }), 0); await s.close()
})
check('step-input', 'run gets its input opened one level: handle, value and the names of parts. Nothing says which n or request it is', async w => {
  const s = w.use('echo').open(), l = await s.look('human', 'echo'), made = { value: { a: [1.5, null, 'é'] }, parts: [l.state] }
  const r = await s.done('human', made, { core: 'echo', frame: l.state, id: 'secret-request' }), first = { state: 'echo' }
  assert.deepEqual(r.done, { value: 'step', parts: [{ handle: hash(null), value: null, parts: [] }, { handle: hash({ actor: 'human' }), value: { actor: 'human' }, parts: [] }, { handle: l.state, value: first, parts: [] }, { handle: nameOf(made), ...made }] })
  assert.equal(r.state, null); assert.equal(r.frame, l.state); await s.close()
})
check('parts-by-name', 'A part is the name of something in its input, at either level, or a new handle; no name from elsewhere', async w => {
  const s = w.use('keep').open(), o = { core: 'keep' }, first = await s.look('human', 'keep'), at = r => '#' + r.act
  const a = await s.lands('human', { value: { keep: 'made' } }, { ...o, frame: first.state }), A = hash({ keep: 'made' })
  const b = await s.lands('human', { value: { keep: 'under' }, parts: [A] }, o), c = await s.lands('human', { value: { keep: 'actor' } }, o), d = await s.lands('human', { value: { keep: 'deep' }, parts: [A] }, o)
  await s.fails('human', { value: { keep: 'nowhere', name: A } }, o); await s.fails('human', { value: { keep: 'nowhere', name: hash('no') } }, o)
  let l = await s.look('human', 'keep'); assert.deepEqual([a, b, c].map(r => places(l).get(at(r))), [A, A, hash({ actor: 'human' })]); assert.equal(content(l, at(d)).value, 'outer')
  // A state may be held too, and what a look opens stops there. An old frame, so it is not also the state before.
  const e = await s.lands('human', { value: { keep: 'frame' } }, { ...o, frame: a.state }); l = await s.look('human', 'keep'); assert.equal(places(l).get(at(e)), a.state); await s.close()
})
check('asks', 'read gives index and act for each place, change the state an act made if it is this core\'s, and anything else goes to authority', async w => {
  const s = lab(w), o = { core: 'lab' }, ask = (a, req) => ({ ask: a, req })
  const a = await s.lands('human', script(end({ b: 0, a: 0, c: 1, none: null }, ['one', 'two'])), o)
  const r = await s.done('ai', script(ask('read', { read: ['c', 'never', 'b', 'a', 'none'] }), ask('change', { change: a.act }), ask('change', { change: 1 }), ask('change', { change: 100000 }), end()), o)
  assert.deepEqual(r.done.seen[0], { a: [0, a.act], b: [0, a.act], c: [1, a.act], never: [null, 0], none: [null, a.act] }); assert.equal(r.done.seen[1].by, 'human'); assert.deepEqual(r.done.seen.slice(2), [null, null])
  const odd = [ask('job', { x: 1 }), ask('look', {}), ask('put', {}), ask('authority', {}), ask('', {}), ask('read', { read: 5 }), ask('read', { read: [5] }), ask('read', null), ask('read', { change: 1 }), ask('change', { change: 'x' }), ask('change', { change: [1] }), ask('change', {})]
  const q = await s.done('ai', script(...odd, end()), o); assert.equal(q.done.seen.length, odd.length); q.done.seen.forEach((v, i) => assert.equal(typeof v?.denied, 'string', `${JSON.stringify(odd[i])} gave ${JSON.stringify(v)}`)); await s.close()
  const f = w.audit().fold(a.state); assert.deepEqual([...f.places.keys()], ['a', 'b', 'c', 'none'])
})
check('hundred-asks', 'The 101st ask of an action is answered by authority with failed', async w => {
  const s = lab(w), o = { core: 'lab' }, l = await s.look('human', 'lab'), many = n => ({ value: { quiet: true, script: [...Array.from({ length: n }, () => ({ ask: 'read', req: { read: ['p'] } })), end({ '*': 0 }, [n])] } })
  const a = await s.lands('human', many(100), { ...o, frame: l.state }), b = await s.fails('human', many(101), { ...o, frame: l.state }); assert.equal((await s.look('human', 'lab')).state, a.state); await s.close()
  const { byN, H } = w.audit(), c = byN.get(b.act).crossings; assert.equal(c.length, 1 + 101 + 101); assert.deepEqual(H(c.at(-1).f).value, { supervisor: 'authority' })
  assert.equal(H(byN.get(a.act).crossings.at(-1).x).parts.length, 102, 'a repeated answer is repeated')
})
check('put-names', 'put fails if a new place is badly named, two names come out the same, or it says an act that is not 0 to n', async w => {
  const s = lab(w), o = { core: 'lab' }, f = (await s.look('human', 'lab')).state, all = []; let n = 0
  const good = async (put, names, parts = [++n]) => { const r = await s.lands('human', script(end(put, parts)), o), l = await s.look('human', 'lab'); for (const p of names(r.act)) assert.ok(places(l).has(p), `${p} in ${JSON.stringify(l.places)}`); all.push(r.act); return r }
  const bad = async (put, why) => { const was = (await s.look('human', 'lab')).state; await s.fails('human', script(end(put, ['x'])), o); assert.equal((await s.look('human', 'lab')).state, was, why) }
  const a = await good({ '*': 0, 'lost/*': 0, plain: 0, 'a b\n"é😀': 0 }, n => ['#' + n, 'lost/#' + n, 'plain', 'a b\n"é😀'])
  await good({ ['😀'.repeat(100)]: 0 }, () => ['😀'.repeat(100)]); await good({ ['x'.repeat(99) + '*']: 0 }, n => ['x'.repeat(99) + '#' + n])
  await bad({ '': 0 }, 'no name'); await bad({ ['x'.repeat(101)]: 0 }, '101'); await bad({ ['😀'.repeat(101)]: 0 }, '101 of 2 units'); await bad({ '#5': 0 }, '#'); await bad({ 'x#': 0 }, '#'); await bad({ 'lost/#1': 0, ok: 0 }, '# with a good one')
  await good({ ['#' + a.act]: 0 }, () => ['#' + a.act]); await good({ ['lost/#' + a.act]: null }, () => [])
  await bad({ p: [0, -1] }, 'act -1'); await bad({ p: [0, 1e9] }, 'an act to come')
  const z = await good({ p: [0, 0], q: [0, a.act], r: [null, a.act] }, () => ['p', 'q']); assert.deepEqual((await s.done('ai', script({ ask: 'read', req: { read: ['p', 'q', 'r'] } }, end()), o)).done.seen, [{ p: [0, 0], q: [0, a.act], r: [null, a.act] }])
  // The act's own n is allowed, n + 1 is not. Two names that come out the same need to know n beforehand too.
  const st = await s.stats(), next = st.crossings + 2, mine = (await s.look('human', 'lab')).state
  const r = await s.act('human', script(end({ own: [0, next] }, ['own'])), { ...o, frame: mine }); assert.ok(r.act === next && r.state, JSON.stringify([r, next]))
  const n1 = (await s.stats()).crossings + 1; await s.fails('human', script(end({ own: [0, n1 + 1] }, ['own'])), { ...o, frame: mine }); await s.close(); void all; void f; void z
})
check('put-same-names', 'Two names that come out the same: put fails', async w => {
  const s = lab(w), o = { core: 'lab' }, f = (await s.look('human', 'lab')).state
  // "a*" of act n, and an existing place "a#n": only a place left by an act before can have that name, so both stars are needed.
  await s.fails('human', script(end({ 'a*': 0, ['a#' + ((await s.stats()).crossings + 1)]: 0 }, ['x'])), { ...o, frame: f }); assert.equal((await s.look('human', 'lab')).state, f); await s.close()
})
check('ends-without-put', 'A core that is done and puts nothing, or an empty put, changes nothing', async w => {
  const s = lab(w), o = { core: 'lab' }, f = (await s.look('human', 'lab')).state
  for (const e of [end(), end({}), end(undefined, ['unused']), { return: { value: { done: null }, parts: [] } }, { return: { value: { done: { failed: 'x' } }, parts: [] } }]) { const r = await s.done('human', script(e), { ...o, frame: f }); assert.deepEqual([r.state, r.frame], [null, f]) }
  assert.deepEqual((await s.look('human', 'lab')).mine, []); await s.close()
})
check('first-order', 'places is in the order the places were first ever filled; within one put, in canonical key order', async w => {
  const s = lab(w), o = { core: 'lab' }, put = (p, parts = ['v']) => s.lands('human', script(end(p, parts)), o)
  // Canonical order is by UTF-16 code units: U+1F600 before U+FF5E.
  await put({ z: 0, '\uFF5E': 0, '😀': 0, 10: 0, 9: 0, B: 0, a: 0 }); await put({ y: 0, a: null }); await put({ a: 0, m: 0 }, ['w'])
  assert.deepEqual((await s.look('ai', 'lab')).places.map(p => p[0]), ['10', '9', 'B', 'a', 'z', '😀', '\uFF5E', 'y', 'm'])
  // Left empty by an act is not filled.
  await put({ early: null }); await put({ later: 0 }); await put({ early: 0 }); assert.deepEqual((await s.look('ai', 'lab')).places.map(p => p[0]).slice(-2), ['later', 'early']); await s.close()
})
void undone; void isObject
