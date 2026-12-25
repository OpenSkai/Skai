'use strict'
// Situation 14 and "Interruption": damage, a cut last line, one supervisor.
const { check, assert, stroke, erase, undo, nameOf, hash, read, audit, Forge, line, HEADER, OP, fs, sha } = require('./lib/harness.js')
const A = i => nameOf(stroke(i))
async function seeded(w) {
  const s = w.editors('human', 'ai').open(), a = (await s.lands('human', stroke(1))).act, on = await s.look('ai'), b = (await s.lands('ai', stroke(2), { on })).act; await s.lands('human', erase(['#' + a], [A(1)])); await s.loses('ai', erase(['#' + a], [A(1)]), { on }); await s.lands('ai', undo(b)); const f = await s.follow('ai'); await s.lands('human', stroke(3)); await f.until(v => v.base); await s.close(); return w.bytes()
}
// Opening these bytes. Resolves to whether it opened. What was there must be left as it is.
async function opens(w, bytes, why) {
  const v = w.child(why); v.altered = true; fs.writeFileSync(v.log, bytes); const s = v.open(), r = await s.send({ op: 'open', by: 'human' }), e = await s.end(), ok = r !== null; assert.equal(e.signal, null)
  if (ok) assert.ok(v.bytes().subarray(0, bytes.length).equals(bytes), 'opening leaves what was there as it is'); else { assert.notEqual(e.code, 0); assert.ok(s.stderr, 'an error is reported'); assert.ok(v.bytes().equals(bytes), 'and the file is left as it is'); assert.ok(!fs.existsSync(v.log + '.cut')) }
  await v.destroy(); w.children.splice(w.children.indexOf(v), 1); return ok
}
const damaged = async (w, bytes, why) => assert.equal(await opens(w, bytes, why), false, `${why}: must not open`)

check('changed-bytes', '14. A log with a changed byte in any line but a torn last one does not open', async w => {
  const bytes = await seeded(w), ends = []; for (let i = 0; i < bytes.length; i++) if (bytes[i] === 10) ends.push(i)
  const jobs = ends.flatMap((e, i) => { const st = i ? ends[i - 1] + 1 : 0; return [st, Math.min(st + 70, e - 1), (st + e) >> 1, e - 1].map(at => [i + 1, at]) }), flip = at => { const b = Buffer.from(bytes); b[at] ^= 1; return b }
  for (let i = 0; i < jobs.length; i += 2) await Promise.all(jobs.slice(i, i + 2).map(([l, at]) => damaged(w, flip(at), `line ${l} byte ${at}`))); const p = w.dir + '/bad'; fs.writeFileSync(p, flip(bytes.length - 5)); assert.notEqual(w.tool('verify', p).code, 0, 'nor does verify say it is well')
})
check('changed-lines', 'Any other damage is an error, and the file is left as it is: a line missing, twice, out of order or empty, an entry that does not count up, another version', async w => {
  const bytes = await seeded(w), l = bytes.toString().split('\n').slice(0, -1), put = x => Buffer.from(x.join('\n') + '\n'), n = l.length; assert.equal(await opens(w, bytes, 'the log itself'), true)
  const redo = (i, f) => { const e = JSON.parse(l[i].slice(65)); f(e); return put([...l.slice(0, i), line(e).trimEnd(), ...l.slice(i + 1)]) }
  const cases = { 'a line missing': put(l.filter((_, i) => i !== 3)), 'the second missing': put(l.filter((_, i) => i !== 1)), 'a line twice': put([...l.slice(0, 4), l[3], ...l.slice(4)]), swapped: put([...l.slice(0, 3), l[4], l[3], ...l.slice(5)]), 'an empty line': put([...l.slice(0, 3), '', ...l.slice(3)]), 'no header': put(l.slice(1)), 'version 1': put(['skai3-log-v1', ...l.slice(1)]), 'version 3': put(['skai3-log-v3', ...l.slice(1)]), 'an empty last line': put([...l, '']),
    seq: redo(n - 1, e => { e.seq++ }), n: redo(n - 1, e => { for (const c of e.crossings) c.n++ }), 'a crossing of nothing recorded': redo(n - 1, e => { e.crossings[0].z = hash('no') }), 'a part not recorded': redo(1, e => { e.handles.unshift({ value: 'x', parts: [hash('no')] }) }), 'not JSON': put([...l.slice(0, -1), `${sha('{')} {`]) }
  for (const [why, b] of Object.entries(cases)) await damaged(w, b, why)
})
check('torn-last-line', 'A last line without its newline was being written: it is moved to FILE.cut and reported on stderr; everything before it is there', async w => {
  const bytes = await seeded(w), starts = []; for (let i = bytes.indexOf(10) + 1; i < bytes.length; i = bytes.indexOf(10, i) + 1) starts.push(i)
  const last = starts.at(-1), cuts = [...[1, 30, 64, 65, 66, 200].map(n => [last, last + n]), [last, bytes.length - 1], [starts[3], starts[3] + 100], [0, 0], [0, 5], [0, HEADER.length - 1], [starts[0], starts[0]], [starts[0], starts[0] + 9]]
  for (const [from, to] of cuts) {
    const v = w.child(`cut at ${to}`); v.editors('human', 'ai'); const b = bytes.subarray(0, to); fs.writeFileSync(v.log, b); const s = v.open(), l = await s.look(), want = audit(bytes.subarray(0, from)); assert.equal(l.state, want.cores.get('canvas')?.now ?? hash({ state: 'canvas' }), `cut at ${to}`); await s.lands('human', stroke(9), { on: l }); await s.close()
    assert.ok(v.bytes().subarray(0, from).equals(bytes.subarray(0, from))); if (to > from) { assert.ok(fs.readFileSync(v.log + '.cut').includes(bytes.subarray(from, to))); assert.ok(s.stderr) } else assert.ok(!fs.existsSync(v.log + '.cut')); const t = v.open(); assert.equal((await t.look()).places.length, l.places.length + 1); await t.close(); v.sound(); v.settle()
  }
  assert.equal(await opens(w, bytes.subarray(0, starts[3]), 'shorter'), true, 'a whole log that is shorter')
})
check('put-off-the-state', 'A put that does not follow the state it should is an error, and the file is left as it is, though every checksum is right', async w => {
  const bytes = await seeded(w), acts = audit(bytes).actions.filter(x => x.result.state), f = new Forge(bytes), put = f.at(acts[1].crossings.at(-1).n), x = f.H(put.x), z = f.H(put.z), first = hash({ state: 'canvas' }), nx = f.add(x.value, [first, ...x.parts.slice(1)]); f.replace(put.z, z.value, [first, ...z.parts.slice(1)]); put.x = nx; await damaged(w, f.bytes(), 'a put on an older state')
  // The state that a put begins from is another one, though what it makes is as it was.
  const g = new Forge(bytes), q = g.at(acts[2].crossings.find(c => c.f === OP.put).n), y = g.H(q.x); q.x = g.add(y.value, [first, ...y.parts.slice(1)]); await damaged(w, g.bytes(), 'an input of another state')
})
check('one-supervisor', 'A log can have one supervisor', async w => {
  const s = w.open(), on = await s.look(); await s.lands('human', stroke(), { on }); const was = w.bytes(), t = w.open(), r = await t.send({ op: 'open', by: 'human' }); assert.equal(r, null, 'a second one answers nothing'); assert.notEqual((await t.exited).code, 0); assert.ok(w.bytes().equals(was)); await s.lands('human', stroke(1), { on }); await s.close(); const u = w.open(); assert.equal((await u.look()).places.length, 2); await u.close(); w.sound()
})
