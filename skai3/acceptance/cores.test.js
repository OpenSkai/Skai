'use strict'
// Cores of ours: situations 10, 11 and 36, "A core", the table of what may be asked, and what put refuses.
const { check, assert, stroke, erase, undo, nameOf, places, shown, content, hash, fs, path, isObject, SCENE } = require('./lib/harness.js')
const script = (...s) => ({ value: { script: s } }), end = (put, parts = []) => ({ done: 1, ...(put && { put }), parts }), ask = (a, req) => ({ ask: a, req }), o = { core: 'lab' }

check('own-core', '10. A core dropped into -cores works, and has its own state', async w => {
  let s = w.use('chain').editors(['ai', 'chain'], ['human', 'chain']).open(); const a = await s.lands('human', stroke()), one = await s.done('human', { value: { say: 'one' } }, { core: 'chain' }), two = await s.done('ai', { value: { say: 'two' } }, { core: 'chain' }); assert.deepEqual([one.done, two.done], [0, 1])
  const l = await s.look('human', 'chain'), c = await s.look(); assert.deepEqual(l.places.map(p => p[0]), ['last']); assert.deepEqual(l.mine, [one.act]); assert.deepEqual(shown(c), [['#' + a.act, nameOf(stroke())]])
  assert.deepEqual(content(l, 'last'), { value: { say: 'two' }, parts: [hash({ say: 'one' })] }); assert.equal(Object.keys(l.handles).length, 2)
  await s.refuse({ op: 'look', session: l.session, core: 'canvas', state: l.state }, 'a state of another core'); await s.refuse({ op: 'look', session: l.session, core: 'no-such-core' })
  await s.close(); s = w.open(); assert.deepEqual((await s.look('human', 'chain')).places, l.places); assert.deepEqual((await s.look()).places, c.places); await s.close(); w.sound()
})
check('supervisor-knows-no-stroke', 'Wrong if a new core needs a change to the supervisor, or the supervisor knows what a stroke is', async w => {
  // The canvas replaced by a core for which a mark is nothing special, and marks given to a core that keeps anything.
  w.core('canvas', 'def run(input):\n    z = input["parts"][3]["value"]\n    if type(z) == "dict":\n        return {"value": {"done": "not a word"}, "parts": []}\n    return {"value": {"done": z, "put": {z: 0}}, "parts": [input["parts"][3]["handle"]]}\n').use('keep'); w.canvas = false
  const s = w.open(); assert.equal((await s.done('human', stroke())).done, 'not a word'); assert.equal((await s.done('human', { value: 'a place' })).done, 'a place'); assert.deepEqual(shown(await s.look()), [['a place', hash('a place')]])
  await s.lands('human', { value: { keep: 'made', points: 'x' } }, { core: 'keep' }); await s.close(); w.sound()
})
check('two-cores-apart', 'A core has its own places, and no core sees another\'s', async w => {
  w.use('lab'); w.core('lab2', fs.readFileSync(path.join(w.cores, 'lab.star'), 'utf8')); const s = w.open(), a = await s.lands('human', script(end({ here: 0 }, ['one'])), o)
  const q = [ask('read', { read: ['here'] }), ask('seen', { seen: ['here'] }), ask('change', { change: a.act }), end()], r = await s.done('human', script(...q), { core: 'lab2' }); assert.deepEqual(r.done.seen, [{ here: [null, 0] }, { here: [null, 0] }, null])
  const p = await s.done('human', script(...q), o); assert.deepEqual(p.done.seen.slice(0, 2), [{ here: [0, a.act] }, { here: [0, a.act] }]); assert.equal(p.done.seen[2].act, a.act); await s.refused('human', undo(a.act)); await s.close(); w.sound()
})
check('replaced-core', 'A core\'s places are kept under its name whatever its source is, and -cores replaces a built-in core of the same name', async w => {
  let s = w.open(); const on = await s.look(), a = await s.lands('human', stroke(), { on, id: 'first' }); await s.close()
  w.core('canvas', 'def run(input):\n    return {"value": {"done": "mine", "put": {"*": 0}}, "parts": ["x"]}\n'); s = w.open(); await s.fails('human', stroke(1)); assert.deepEqual(await s.act('human', stroke(), { on, id: 'first' }), a, 'a retry runs nothing'); await s.close()
  w.core('canvas', 'def run(input):\n    return {"value": {"done": "mine", "put": {"*": 0}}, "parts": [input["parts"][3]["handle"]]}\n'); s = w.open()
  assert.equal((await s.done('human', { value: 'anything' })).done, 'mine'); const l = await s.look(); assert.equal(l.places.length, 2); assert.equal(l.places[0][0], '#' + a.act); await s.close(); w.canvas = false; w.sound()
})
check('core-gone', 'A core that is in the log and no longer in the configuration can be looked at. An act for it is an error, unless it is a retry', async w => {
  let s = w.use('chain').open(); const on = await s.look('human', 'chain'), a = await s.lands('human', { value: { say: 1 } }, { on, id: 'r' }), l = await s.look('human', 'chain'); await s.close(); fs.unlinkSync(path.join(w.cores, 'chain.star')); s = w.open(); const m = await s.look('human', 'chain'); assert.deepEqual(m.places, l.places); assert.equal(m.state, l.state)
  await s.refuse(s.request('human', { value: { say: 2 } }, { on: m })); assert.deepEqual(await s.act('human', { value: { say: 1 } }, { on, id: 'r' }), a); await s.refuse({ op: 'look', session: m.session, core: 'never-was' }); await s.close(); w.sound()
})
check('failing-cores', '11. A core that throws, loops, or puts a wrong index: nothing is put, and the log shows why', async w => {
  const s = w.use('odd', 'lab').open(), f = await s.look('human', 'odd'), g = await s.look('human', 'lab'), acts = [], none = ['throw', 'divide', 'loop'], some = ['nothing', 'function', 'cycle', 'infinite', 'nan', 'big', 'half', 'deep']
  for (const k of [...none, ...some]) acts.push([k, await s.fails('human', { value: { odd: k } }, { on: f })])
  const N = { value: 1, parts: [] }, D = (put, parts = [N]) => ({ value: { done: 1, put }, parts })
  const wrong = [5, 'x', true, [], {}, { value: {} }, { value: null, parts: [] }, { value: 'done', parts: [] }, { value: { ask: 'read' }, parts: [] }, { value: { ask: 'read' }, parts: [N] }, { value: { ask: 'read' }, parts: [N, N, N] }, { value: { failed: 'x', stopped: 'time' }, parts: [] },
    D({ '*': 1 }), D({ '*': -1 }), D({ '*': 0.5 }), D({ '*': '0' }), D({ '*': 0 }, []), D({ '*': [0] }), D({ '*': [] }), D({ '*': [0, 1, 2] }), D({ '*': [1, 0] }), D({ '*': {} }), D([0]), D('x'), D({ a: 0, b: 9 }), D({ '*': 0 }, [7]), D({ '*': 0 }, ['nothing']), D({ '*': 0 }, 'x'), D({ '*': 0 }, [hash('nowhere')]), D({ '*': 0 }, [{ value: 1, parts: [hash('nowhere')] }])]
  for (const r of wrong) acts.push([r, await s.fails('human', script({ return: r }), { on: g })])
  assert.deepEqual([(await s.look('human', 'odd')).state, (await s.look('human', 'lab')).state], [f.state, g.state], 'nothing is put'); await s.lands('human', stroke()); await s.close(); const { byN, H } = w.audit()
  for (const [k, r] of acts) {
    const a = byN.get(r.act), z = H(a.crossings.at(-1).z).value; assert.equal(a.crossings.length, 2); assert.equal(z.failed, r.failed); assert.ok(!('stopped' in z), 'a core cannot make a handle with stopped')
    if (none.includes(k)) assert.ok(!('returned' in z), `${k} did not get to return`); else if (some.includes(k)) assert.ok('returned' in z, `${k} returned something`); else assert.deepEqual(z.returned, k, 'what it returned')
    if (k === 'function' || k === 'cycle') assert.equal(typeof z.returned, 'string', 'Starlark\'s text for it')
  }
  w.sound()
})
check('core-that-does-not-load', 'A core that uses load, or is not Starlark, publishes nothing', async w => {
  for (const [name, source] of [['loads', 'load("other.star", "x")\ndef run(input):\n    return {"value": {"done": 1}, "parts": []}\n'], ['broken', 'def run(input:\n'], ['norun', 'x = 1\n']]) {
    const v = w.child(name).core(name, source), s = v.open(), session = await s.send({ op: 'open', by: 'human' }), l = session?.session && await s.send({ op: 'look', session: session.session, core: name })
    if (l?.state) { const r = await s.ask(s.request('human', { value: 1 }, { on: l })); assert.ok('error' in r || 'failed' in r, JSON.stringify(r)); assert.equal((await s.look('human', name, { session: l.session })).state, l.state) } else v.altered = !v.size()
    await s.end()
  }
})
check('core-may', 'A core may run for a while; print does nothing; whole numbers arrive as integers and leave canonical', async w => {
  const s = w.use('odd').open(), on = await s.look('human', 'odd'), d = async v => (await s.done('human', { value: v }, { on })).done
  assert.equal(await d({ odd: 'long enough' }), 199990000); assert.equal(await d({ odd: 'print' }), 'printed'); assert.equal(s.orphans.length, 0)
  assert.deepEqual(await d({ odd: 'types', v: [1, 1.0, 1.5, 1e21, -0, '1', true, null, [], {}] }), ['int', 'int', 'float', 'int', 'int', 'string', 'bool', 'NoneType', 'list', 'dict'])
  assert.equal(await d({ odd: 'exact' }), 2 ** 70); assert.equal(await d({ odd: 'whole' }), 3); assert.equal(await d({ odd: 'minus zero' }), 0); await s.close(); w.sound()
})
check('step-input', 'run gets its input opened one level: handle, value and the names of parts. Nothing in it says which n, request or session this is', async w => {
  const s = w.use('echo').open(), l = await s.look('human', 'echo'), made = { value: { a: [1.5, null, 'é'] }, parts: [l.state] }, r = await s.done('human', made, { on: l, id: 'secret-request' }), scene = { scene: SCENE, pending: [] }
  assert.deepEqual(r.done, { value: 'step', parts: [{ handle: hash(null), value: null, parts: [] }, { handle: hash({ actor: 'human' }), value: { actor: 'human' }, parts: [] }, { handle: hash(scene, [l.state]), value: scene, parts: [l.state] }, { handle: nameOf(made), ...made }] }); assert.equal(r.state, null); await s.close()
})
check('parts-by-name', 'A part is the name of something in its input, at either level, or a new handle; no name from elsewhere', async w => {
  const s = w.use('keep').open(), first = await s.look('human', 'keep'), at = r => '#' + r.act, k = { core: 'keep' }, A = hash({ keep: 'made' }), a = await s.lands('human', { value: { keep: 'made' } }, k)
  const b = await s.lands('human', { value: { keep: 'under' }, parts: [A] }, k), c = await s.lands('human', { value: { keep: 'actor' } }, k), d = await s.lands('human', { value: { keep: 'deep' }, parts: [A] }, k)
  await s.fails('human', { value: { keep: 'nowhere', name: A } }, k); await s.fails('human', { value: { keep: 'nowhere', name: hash('no') } }, k)
  let l = await s.look('human', 'keep'); assert.deepEqual([a, b, c].map(r => places(l).get(at(r))), [A, A, hash({ actor: 'human' })]); assert.equal(content(l, at(d)).value, 'outer')
  // A state may be held too, and what a look opens stops there. An old one, so that it is not also the state before.
  const e = await s.lands('human', { value: { keep: 'under' }, parts: [a.state] }, { on: first }); l = await s.look('human', 'keep'); assert.equal(places(l).get(at(e)), a.state); const f = await s.lands('human', { value: { keep: 'frame' } }, k); assert.equal(typeof content(await s.look('human', 'keep'), at(f)).value.scene, 'object'); await s.close(); w.sound()
})
check('asks', 'read, seen and change answer as the table says; anything else, or a request that makes no sense, goes to authority', async w => {
  const s = w.use('lab').open(), on = await s.look('ai', 'lab'), a = await s.lands('human', script(end({ b: 0, a: 0, c: 1, none: null }, ['one', 'two'])), o), all = ['c', 'never', 'b', 'a', 'none']
  const r = await s.done('ai', script(ask('read', { read: all }), ask('seen', { seen: all }), ask('change', { change: a.act }), ask('change', { change: 1 }), ask('change', { change: 100000 }), end()), { on })
  assert.deepEqual(r.done.seen[0], { a: [0, a.act], b: [0, a.act], c: [1, a.act], never: [null, 0], none: [null, a.act] }); assert.deepEqual(r.done.seen[1], Object.fromEntries(all.map(p => [p, [null, 0]])), 'the state of the scene, which was before'); assert.equal(r.done.seen[2].by, 'human'); assert.deepEqual(r.done.seen.slice(3), [null, null])
  const odd = [ask('job', { x: 1 }), ask('look', {}), ask('put', {}), ask('authority', {}), ask('', {}), ask('read', { read: 5 }), ask('read', { read: [5] }), ask('read', null), ask('read', { change: 1 }), ask('read', { seen: ['a'] }), ask('seen', { read: ['a'] }), ask('seen', { seen: null }), ask('change', { change: 'x' }), ask('change', { change: [1] }), ask('change', {})]
  const q = await s.done('ai', script(...odd, end()), o); assert.equal(q.done.seen.length, odd.length); q.done.seen.forEach((v, i) => assert.equal(typeof v?.denied, 'string', `${JSON.stringify(odd[i])} gave ${JSON.stringify(v)}`)); await s.close()
  const au = w.audit(), ks = au.byN.get(q.act).crossings.map(c => au.H(c.x).value?.ask).filter(Boolean); assert.deepEqual(ks, odd.map((_, i) => i + 1), 'the action\'s kth ask'); w.sound()
})
check('hundred-asks', 'The 101st ask of an action, whatever it asks, goes to authority, which answers failed', async w => {
  const s = w.use('lab').open(), on = await s.look('human', 'lab'), many = n => ({ value: { quiet: true, script: [...Array.from({ length: n }, (_, i) => i % 3 ? ask('read', { read: ['p'] }) : ask('seen', { seen: ['p'] })), end({ '*': 0 }, [n])] } })
  const a = await s.lands('human', many(100), { on }), b = await s.fails('human', many(101), { on }); assert.equal((await s.look('human', 'lab')).state, a.state); await s.close()
  const { byN, H } = w.audit(), c = byN.get(b.act).crossings; assert.equal(c.length, 1 + 101 + 101); assert.deepEqual(H(c.at(-1).f).value, { supervisor: 'authority' }); assert.equal(H(c.at(-1).x).value.ask, 101); assert.equal(H(byN.get(a.act).crossings.at(-1).x).parts.length, 2 + 66, 'a repeated answer is repeated, and what seen answered is not among them')
})
check('put-names', 'put fails if a new place is badly named: a name is 1 to 100 characters, and no other new place may have # in it', async w => {
  const s = w.use('lab').open(); let n = 0
  const good = async (put, names, parts = [++n]) => { const r = await s.lands('human', script(end(put, parts)), o), l = await s.look('human', 'lab'); for (const p of names(r.act)) assert.ok(places(l).has(p), `${p} in ${JSON.stringify(l.places)}`); return r }
  const bad = async (put, why) => { const was = (await s.look('human', 'lab')).state; await s.fails('human', script(end(put, ['x'])), o); assert.equal((await s.look('human', 'lab')).state, was, why) }
  const a = await good({ '*': 0, 'lost/*': 0, plain: 0, 'a b\n"é😀': 0 }, n => ['#' + n, 'lost/#' + n, 'plain', 'a b\n"é😀']); await good({ ['😀'.repeat(100)]: 0 }, () => ['😀'.repeat(100)]); await good({ ['x'.repeat(99) + '*']: 0 }, n => ['x'.repeat(99) + '#' + n])
  await bad({ '': 0 }, 'no name'); await bad({ ['x'.repeat(101)]: 0 }, '101'); await bad({ ['😀'.repeat(101)]: 0 }, '101 of 2 units'); await bad({ '#5': 0 }, '#'); await bad({ 'x#': 0 }, '#'); await bad({ 'lost/#1': 0, ok: 0 }, '# with a good one')
  await good({ ['#' + a.act]: 0 }, () => ['#' + a.act]); await good({ ['lost/#' + a.act]: null }, () => []); await s.close(); w.sound()
})
check('put-same-names', 'Two names that come out the same: put fails', async w => {
  const s = w.use('lab').open(), on = await s.look('human', 'lab'); await s.fails('human', script(end({ 'a*': 0, ['a#' + ((await s.stats()).crossings + 1)]: 0 }, ['x'])), { on }); assert.equal((await s.look('human', 'lab')).state, on.state); await s.close()
})
check('put-never-held', '36. A core puts [0, 0], or says that an act left a place so that did not: its put has failed', async w => {
  const s = w.use('lab').open(), go = (put, parts) => s.act('human', script(end(put, parts)), o), a = (await go({ p: 0, q: 1 }, ['one', 'two'])).act, b = (await go({ p: 0 }, ['three'])).act, c = (await go({ p: null, empty: null }, [])).act, now = (await s.look('human', 'lab')).state
  const bad = { 'act 0 with something': [{ p: [0, 0] }, ['one']], 'a new place, act 0': [{ fresh: [0, 0] }, ['one']], 'another handle of that act': [{ p: [0, a] }, ['two']], 'another act': [{ p: [0, b] }, ['one']], 'empty by an act that filled it': [{ p: [null, a] }, []], 'an act that did not touch it': [{ q: [0, b] }, ['two']], 'an act to come': [{ p: [0, 1e6] }, ['one']], 'act -1': [{ p: [0, -1] }, ['one']], 'one that is no act': [{ p: [0, 1] }, ['one']], 'a new place, of another act': [{ fresh: [0, a] }, ['one']], 'what another place held': [{ q: [0, a] }, ['one']], 'the next act': [{ p: [0, null] }, ['one']] }
  for (const [why, [put, parts]] of Object.entries(bad)) { if (why === 'the next act') put.p = [0, (await s.stats()).crossings + 3]; const r = await go(put, parts); assert.equal(typeof r.failed, 'string', `${why}: ${JSON.stringify(r)}`); assert.equal((await s.look('human', 'lab')).state, now) }
  // Exactly what this place held before, or before it was ever filled, or this act.
  assert.ok((await go({ p: [0, a], q: [null, 0], fresh: [null, 0] }, ['one'])).state); assert.ok((await go({ p: [0, b] }, ['three'])).state); assert.ok((await go({ p: [null, c], q: [0, a] }, ['two'])).state)
  const on = await s.look('human', 'lab'), next = (await s.stats()).crossings + 1, r = await s.act('human', script(end({ own: [0, next] }, ['own'])), { on }); assert.ok(r.act === next && r.state, 'the act itself may be said'); await s.close(); w.sound()
})
check('ends-without-put', 'An action ends with a core that is done and puts nothing ({} is nothing). Then nothing changes', async w => {
  const s = w.use('lab').open(), on = await s.look('human', 'lab'); for (const e of [end(), end({}), end(undefined, ['unused']), { return: { value: { done: null }, parts: [] } }, { return: { value: { done: { failed: 'x' } }, parts: [] } }]) assert.equal((await s.done('human', script(e), { on })).state, null)
  assert.deepEqual((await s.look('human', 'lab')).mine, []); await s.close(); w.sound()
})
check('first-order', 'rank counts the places in the order they were first ever filled; within one put, in canonical key order. It never changes', async w => {
  const s = w.use('lab').open(), put = (p, parts = ['v']) => s.lands('human', script(end(p, parts)), o), seen = async () => (await s.look('ai', 'lab')).places.map(p => [p[0], p[2]])
  // Canonical order is by UTF-16 code units: U+1F600 before U+FF5E.
  await put({ z: 0, '\uFF5E': 0, '😀': 0, 10: 0, 9: 0, B: 0, a: 0 }); await put({ y: 0, a: null }); assert.deepEqual((await seen()).map(p => p[1]), [0, 1, 2, 4, 5, 6, 7], 'the rank of an empty place is not given away'); await put({ a: 0, m: 0 }, ['w']); assert.deepEqual(await seen(), ['10', '9', 'B', 'a', 'z', '😀', '\uFF5E', 'y', 'm'].map((p, i) => [p, i]))
  // Left empty by an act is not filled.
  await put({ early: null }); await put({ later: 0 }); await put({ early: 0 }); assert.deepEqual((await seen()).slice(-2), [['later', 9], ['early', 10]]); await s.close()
})
void isObject; void erase
