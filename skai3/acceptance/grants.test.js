'use strict'
// Editing what somebody else left, and the configuration: situations 21 and 22, and "Wrong if an undo changes something another actor did since".
const { check, assert, stroke, erase, combine, undo, nameOf, places, shown, OP, fs } = require('./lib/harness.js')
const A = i => nameOf(stroke(i)), asked = (w, r) => { const a = w.audit(); return a.byN.get(r.act).crossings.filter(c => c.f === OP.authority).map(c => a.H(c.z).value) }

check('no-grant-to-edit', '21. The AI has no grant and erases the human\'s stroke: the action fails, nothing is put, and the log has the decision. It draws, erases and undoes its own without any authority crossing', async w => {
  const s = w.editors('human').open(), p = '#' + (await s.lands('human', stroke(1))).act, on = await s.look('ai'), r = await s.fails('ai', erase([p], [A(1)]), { on }); assert.equal((await s.look()).state, on.state)
  const own = [], q = await s.lands('ai', stroke(2)), at = '#' + q.act; own.push(q); own.push(await s.lands('ai', erase([at], [A(2)]))); own.push(await s.lands('ai', undo(own[1].act))); own.push(await s.lands('ai', undo(own[2].act))); own.push(await s.lands('ai', undo(own[3].act)))
  const c = await s.fails('ai', combine([at, p], [A(2), A(1)], 'both')), x = await s.lands('ai', combine([at], [A(2)], 'one')); own.push(x); assert.ok(places(await s.look()).has(p)); await s.close(); assert.equal(typeof asked(w, r)[0].failed, 'string'); assert.equal(typeof asked(w, c)[0].failed, 'string')
  for (const o of own) assert.deepEqual(asked(w, o), [], 'nobody is asked about its own'); w.sound()
})
check('granted-edits', 'authority is asked before a put over what others left, and answers the places others left, in key order', async w => {
  const s = w.editors('human', 'ai').open(), n = []; for (let i = 0; i < 12; i++) n.push('#' + (await s.lands(i % 3 ? 'human' : 'ai', stroke(i))).act); const r = await s.lands('ai', erase(n, n.map((_, i) => A(i)))); const u = await s.lands('ai', undo(r.act)); assert.equal(places(await s.look()).size, 12); const again = await s.lands('ai', undo(u.act)); await s.close()
  assert.deepEqual(asked(w, r), [{ granted: n.filter((_, i) => i % 3).sort() }]); assert.deepEqual(asked(w, u), [], 'what it left itself'); assert.deepEqual(asked(w, again), [{ granted: n.filter((_, i) => i % 3).sort() }], 'only whose act left it there'); w.sound()
})
check('grant-gone', '22. The AI erases A with a grant. After a restart without it, the AI undoes that: A is back. Undoing the undo fails', async w => {
  let s = w.editors('human', 'ai').open(); const p = '#' + (await s.lands('human', stroke())).act, e = await s.lands('ai', erase([p], [A(0)])); await s.close(); w.grants_([]); s = w.open()
  const u = await s.lands('ai', undo(e.act)); assert.deepEqual(shown(await s.look()), [[p, A(0)]]); const f = await s.fails('ai', undo(u.act)); assert.deepEqual(shown(await s.look()), [[p, A(0)]]); await s.close(); assert.deepEqual(asked(w, u), []); assert.equal(typeof asked(w, f)[0].failed, 'string'); w.sound()
})
check('edits-of-another-core', 'A grant to edit is of one actor and one core. A lost act and a new place need none', async w => {
  const s = w.use('lab').editors(['ai', 'lab'], ['guest', 'outbox']).open(), put = (p, v) => ({ value: { script: [{ put: p, parts: [v], done: 1 }] } }), lab = { core: 'lab' }, p = '#' + (await s.lands('human', stroke())).act, on = await s.look('ai')
  await s.lands('human', put({ a: 0, b: 0 }, 1), lab); await s.fails('guest', put({ a: 0 }, 2), lab); await s.lands('guest', put({ c: 0 }, 2), lab); await s.lands('ai', put({ a: 0, c: 0, d: 0 }, 3), lab); await s.fails('human', put({ a: 0, b: 0 }, 4), lab); await s.fails('human', put({ a: null }, 4), lab); await s.lands('human', put({ b: 0 }, 4), lab)
  // The same handle, by another act, is a change too.
  await s.fails('human', put({ a: 0 }, 3), lab); await s.fails('ai', erase([p], [A(0)]), { on }); await s.lands('human', erase([p], [A(0)])); const l = await s.loses('ai', erase([p], [A(0)]), { on }); await s.close(); assert.deepEqual(asked(w, l), []); w.sound()
})
check('undo-leaves-others', 'Wrong if an undo changes something another actor did since', async w => {
  const s = w.editors('human', 'ai').open(), p = [1, 2].map(() => 0); for (const i of [0, 1]) p[i] = '#' + (await s.lands('human', stroke(i))).act; const e = await s.lands('ai', erase(p, [A(0), A(1)])), u = await s.lands('ai', undo(e.act)); await s.lands('human', erase([p[0]], [A(0)])); const before = (await s.look()).places
  await s.loses('ai', undo(u.act)); await s.loses('ai', undo(e.act)); assert.deepEqual((await s.look()).places.filter(x => !x[0].startsWith('lost/')), before); await s.close(); w.sound()
})
check('configuration', 'Every start writes boot first: the configuration that was read at this start. Every decision follows from the latest', async w => {
  let s = w.use('chain').editors('ai').grant(['ai', 'say', ['/bin/echo', '1']]).open({ actor: 'someone' }); await s.stats(); await s.close(); w.grants_([{ actor: 'human', edit: 'canvas' }, { actor: 'human', edit: 'outbox' }]); fs.rmSync(w.cores, { recursive: true }); w.hasCores = false; s = w.open(); await s.stats(); await s.close()
  const a = w.audit(), [x, y] = a.lives; assert.equal(a.log.entries.length, 2); assert.deepEqual([x.actor, y.actor], ['someone', 'human']); assert.deepEqual([[...x.edits], [...y.edits]], [['ai\ncanvas'], ['human\ncanvas', 'human\noutbox']]); assert.deepEqual([x.cores.has('chain'), y.cores.has('chain')], [true, false]); assert.deepEqual([...x.commands.keys()], ['ai\nsay']); assert.equal(x.log, y.log); assert.equal(a.H(x.config).value.studio, null); w.sound()
})
