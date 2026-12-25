// The situations that were kept back from the builders of version 1, for version 2. The intent of each is as it was.
//   SKAI3_BIN=/path/to/skai3 node --test acceptance/reserved.test.mjs
import { createRequire } from 'node:module'
import fs from 'node:fs'
const { check, assert, erase, combine, undo, places, hash, sleep, until, short } = createRequire(import.meta.url)('./lib/harness.js')
const mark = (x, color = '#2159b3') => ({ value: { points: [[x, 1.1], [x + .1, 1.1], [x + 7.3000000000000007, 20 / 3]], color, size: 4 } })
const at = (l, p) => places(l).get(p), names = l => l.places.map(p => p[0]), drawn = l => names(l).filter(n => !n.startsWith('lost/')), P = r => '#' + r.act, box = { core: 'outbox' }

check('reserved-combine-across-actors-then-undo', 'Undo puts back exactly what each place held, and as whose: the AI combines a mark of the human with its own and undoes that, and the human can undo its mark again', async w => {
  const s = w.editors('ai').open(), h = await s.look(), A = await s.lands('human', mark(1), { on: h }), B = await s.lands('ai', mark(2)), a = await s.look('ai'), [pa, pb] = [P(A), P(B)]
  const C = await s.lands('ai', combine([pa, pb], [at(a, pa), at(a, pb)], { letter: 'x' }), { on: a }), D = await s.lands('human', mark(3), { on: h }); assert.deepEqual(C.done, { landed: '*' })
  await s.loses('human', undo(A.act), { on: h }); await s.refused('human', undo(C.act), { on: h }); assert.deepEqual((await s.lands('ai', undo(C.act), { on: a })).done, { undone: C.act })
  let l = await s.look(); assert.deepEqual(drawn(l), [pa, pb, P(D)]); assert.deepEqual((await s.lands('human', undo(A.act), { on: l })).done, { undone: A.act }); l = await s.look(); assert.deepEqual(drawn(l), [pb, P(D)]); await s.close(); w.sound()
})
check('reserved-two-commands-overlap', 'Two commands of one actor and core at once: each answer goes to its own act, an id used for something else is an error, and each runs once', async w => {
  const sh = w.dir + '/c.sh', go = w.dir + '/go', count = w.dir + '/count', order = []; fs.writeFileSync(sh, `x=$(cat)\necho x >> "${count}"\ni=0\ncase "$x" in *slow*) while [ ! -e "${go}" ] && [ $i -lt 200 ]; do sleep 0.05; i=$((i+1)); done;; esac\nprintf %s "$x"\n`); w.grant(['ai', 'say', ['/bin/sh', sh]])
  const s = w.open(), o = await s.look('ai', 'outbox'), q = (v, id) => s.request('ai', { value: { send: v, to: 'say' } }, { on: o, id }), one = s.good(q('slow', 'one')).then(r => (order.push('slow'), r)), two = await s.good(q('fast', 'two')).then(r => (order.push('fast'), r))
  assert.equal((await s.stats()).open.length, 1); await s.refuse(q('slow', 'two'), 'the id of one that ended, with something else'); assert.equal((await s.stats()).open.length, 1); fs.writeFileSync(go, ''); const r = await one; assert.deepEqual(order, ['fast', 'slow']); assert.deepEqual([r.done, two.done], [{ sent: '*' }, { sent: '*' }])
  const l = await s.look('ai', 'outbox'); assert.deepEqual(names(l), [P(two), P(r)]); assert.deepEqual([two, r].map(x => l.handles[at(l, P(x))].value.sent), ['fast', 'slow']); assert.equal(fs.readFileSync(count, 'utf8'), 'x\nx\n'); assert.deepEqual((await s.look()).places, []); await s.close(); w.sound()
})
check('reserved-killed-in-a-command', 'Killed while a command runs: the act stays unresolved and is in open, nothing runs it again and nothing is put for it', async w => {
  const sh = w.dir + '/c.sh', count = w.dir + '/count'; fs.writeFileSync(sh, `echo x >> "${count}"\nsleep 1\n`); w.keepCommands = true; let s = w.grant(['ai', 'say', ['/bin/sh', sh]]).open(); const o = await s.look('ai', 'outbox'), q = s.request('ai', { value: { send: 1, to: 'say' } }, { on: o, id: 'X' })
  s.send(q); await until(() => fs.existsSync(count), 'the command to start'); await s.kill(); s = w.open(); await s.session('ai'); const r = await s.good(q); assert.ok(r.unresolved > 0, short(r)); assert.deepEqual((await s.stats()).open, [r.unresolved])
  await sleep(1300); assert.equal(fs.readFileSync(count, 'utf8'), 'x\n'); assert.deepEqual(await s.good(q), r); assert.deepEqual((await s.look('ai', 'outbox')).places, []); await s.close(); w.sound()
})
check('reserved-two-losses-are-told-apart', 'Each lost act has a place of its own, after a restart too. Only who lost can take it away, by undoing the losing act', async w => {
  let s = w.editors('human', 'ai').open(), h = await s.look(); const A = await s.lands('human', mark(1), { on: h }), B = await s.lands('human', mark(2), { on: h }); let a = await s.look('ai'); const [pa, pb] = [P(A), P(B)], ha = at(a, pa), hb = at(a, pb)
  await s.lands('human', erase([pa, pb], [ha, hb]), { on: await s.look() }); const l1 = await s.loses('ai', erase([pa], [ha]), { on: a }), l2 = await s.loses('ai', erase([pb], [hb]), { on: a }), [x1, x2] = [l1, l2].map(l => 'lost/#' + l.act)
  await s.close(); s = w.open(); a = await s.look('ai'); assert.deepEqual(names(a), [x1, x2]); assert.ok(['ai', 'actor'].includes(typeof a.handles[at(a, x1)].value.by === 'string' ? a.handles[at(a, x1)].value.by : Object.keys(a.handles[at(a, x1)].value.by)[0])); assert.deepEqual(a.mine, [l1.act, l2.act])
  h = await s.look(); await s.refused('human', undo(l1.act), { on: h }); await s.refused('human', erase([x1], [at(h, x1)]), { on: h }); assert.deepEqual((await s.lands('ai', undo(l1.act), { on: a })).done, { undone: l1.act }); assert.deepEqual(names(await s.look('ai')), [x2]); await s.close(); w.sound()
})
check('reserved-toggle-across-restarts', 'An undo of an undo, six times with a restart before each: what is there and what there is to undo are as they were left', async w => {
  let s = w.open(), h; const A = await s.lands('human', mark(1)), p = P(A); h = await s.look(); let last = await s.lands('human', erase([p], [at(h, p)]), { on: h }), there = false
  for (let i = 0; i < 6; i++) { await s.close(); s = w.open(); h = await s.look(); assert.equal(!!at(h, p), there); assert.equal(h.mine.at(-1), last.act); const next = await s.lands('human', undo(last.act), { on: h }); assert.deepEqual(next.done, { undone: last.act }); last = next; there = !there } await s.close(); w.sound()
})
check('reserved-odd-numbers-and-text', 'Handles are named by canonical JSON, whatever numbers and text are in them, and each is written once', async w => {
  const s = w.open(), v = { '😀': 1, '\uFFFD': 2, 'é': 3, 'a\u2028<&>\u007f\b\u0001"\\': [1e21, 1e20, 0.1, 1e-7, 1e-6, 5e-324, -0, 1.7976931348623157e308, 9007199254740991, 123456789012345680000, -1.5, true, null, ''] }
  await s.refused('ai', { value: { send: v, to: 'nobody' } }, box); await s.close(); const all = w.bytes().toString().trimEnd().split('\n').slice(1).flatMap(l => JSON.parse(l.slice(65)).handles).map(h => hash(h.value, h.parts)); assert.ok(all.includes(hash({ send: v, to: 'nobody' }))); assert.equal(new Set(all).size, all.length); w.sound()
})
check('reserved-core-replaced-between-runs', 'Another source under the same name finds the places that the one before left, and verify still runs each with its own', async w => {
  const c = n => `def run(input):\n    return {"value": {"done": ${n}, "put": {"n": 0}}, "parts": [{"value": ${n}, "parts": []}]}\n`, tick = { core: 'tick' }, there = l => l.handles[at(l, 'n')].value; w.core('tick', c(1)); let s = w.open(); assert.equal((await s.lands('ai', { value: 0 }, tick)).done, 1); await s.close()
  w.core('tick', c(2)); s = w.open(); const l = await s.look('ai', 'tick'); assert.equal(there(l), 1); assert.equal((await s.lands('ai', { value: 0 }, { on: l })).done, 2); assert.equal(there(await s.look('ai', 'tick')), 2); await s.close(); w.sound()
})
// In version 1 a frame. What it answered about the frame has no counterpart: an act names a view, and an answer names none.
check('reserved-a-state-never-shown-is-no-scene', 'An act is made from a view that was prepared for its actor. The state that its own answer names, or that another actor was shown, is none until it is shown', async w => {
  const s = w.open(), h = await s.look(), a = await s.look('ai'); assert.equal(h.state, a.state); await s.lands('ai', mark(1), { on: a }); const r = await s.lands('human', mark(2), { on: h }); assert.notEqual(r.state, h.state)
  await s.refuse(s.request('human', mark(3), { on: { ...h, state: r.state } }), 'a state that no view showed'); const b = await s.look('ai'); assert.equal(b.state, r.state); await s.refuse(s.request('human', mark(3), { on: b }), 'the view of the AI'); await s.refuse(s.request('human', mark(3), { on: { ...h, view: b.view, state: b.state } }), 'the view of the AI, as of this session')
  await s.lands('human', mark(3), { on: h }); await s.lands('human', mark(4), { on: await s.look() }); await s.close(); w.sound()
})
check('reserved-one-writer', 'A log can have one supervisor: a second one ends with an error, and the first goes on', async w => {
  const s = w.open(), l = await s.look(), t = w.open(); assert.notEqual((await t.exited).code, 0); await s.lands('human', mark(1), { on: l }); await s.close(); w.sound()
})
check('reserved-a-very-long-gesture', 'A gesture of 20,000 points is there after a restart, number for number', async w => {
  let s = w.open(); const v = { points: Array.from({ length: 20000 }, (_, i) => [i * Math.PI / 7, Math.sin(i) * 1e3]), color: '#354152', size: 2.5 }; await s.lands('human', { value: v }); await s.close(); s = w.open(); const l = await s.look(); assert.deepEqual(l.handles[l.places[0][1]].value, v); await s.close(); w.sound()
})
check('reserved-a-counter-reads-a-stored-value', 'A core reads what it stored: first the place, then, by its name as memory, what is in it', async w => {
  w.core('count', `
READ = {"value": {"read": ["k"]}, "parts": []}
def run(input):
    memory, f, x, z = input["parts"]
    if "actor" in f["value"]:
        return {"value": {"ask": "read"}, "parts": [{"value": None, "parts": []}, READ]}
    at = z["value"]["k"][0]
    if at == None:
        return put(1)
    if memory["value"] == None:
        return {"value": {"ask": "read"}, "parts": [z["parts"][at], READ]}
    return put(memory["value"]["total"] + 1)
def put(n):
    return {"value": {"done": n, "put": {"k": 0}}, "parts": [{"value": {"total": n}, "parts": []}]}
`); const s = w.open(), on = await s.look('ai', 'count'); for (let i = 1; i <= 3; i++) assert.equal((await s.lands('ai', { value: null }, { on })).done, i); await s.close(); w.sound()
})
