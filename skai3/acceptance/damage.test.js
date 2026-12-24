'use strict'
// Situations 14 and 17: damage, one supervisor, and verify against altered logs whose checksums are right.
const { check, assert, stroke, nameOf, hash, read, audit, verify, Forge, line, OP, NOTHING, HEADER, fs, tool, canonical, sha, count } = require('./lib/harness.js')
const erase = (l, parts) => ({ value: { erase: l }, parts })
async function seeded(w) {
  const s = w.open(), a = (await s.lands('human', stroke(1))).act, b = (await s.lands('ai', stroke(2))).act; await s.lands('human', erase(['#' + a], [nameOf(stroke(1))])); const l = await s.loses('ai', erase(['#' + a], [nameOf(stroke(1))])); await s.lands('ai', { value: { undo: b } }); await s.look('ai')
  await s.close(); return { bytes: w.bytes(), a, b, l: l.act }
}
// Opening these bytes. Resolves to whether it opened; the file must be left as it is, if nothing is asked.
async function opens(w, bytes, { ask = true } = {}) {
  const v = w.child(); v.altered = true; fs.writeFileSync(v.log, bytes)
  const quiet = v.open(), e = await quiet.end(), ok = e.code === 0; assert.equal(e.signal, null); assert.ok(v.bytes().equals(bytes), 'opening leaves the file as it is')
  if (!ok) { assert.ok(quiet.stderr, 'an error is reported'); assert.ok(!fs.existsSync(v.log + '.cut')); if (ask) { const s = v.open(); assert.equal(await s.send({ op: 'look', by: 'human', core: 'canvas' }), null); await s.exited; assert.ok(v.bytes().equals(bytes)) } }
  await v.destroy(); return ok
}
const damaged = async (w, bytes, why) => assert.equal(await opens(w, bytes), false, `${why}: must not open`)

check('changed-bytes', '14. A log with a changed byte in any line does not open, and is left as it is', async w => {
  const { bytes } = await seeded(w), ends = []; for (let i = 0; i < bytes.length; i++) if (bytes[i] === 10) ends.push(i)
  const jobs = ends.flatMap((e, i) => { const st = i ? ends[i - 1] + 1 : 0; return [st, Math.min(st + 70, e - 1), (st + e) >> 1, e - 1].map(at => [i + 1, at]) })
  for (let i = 0; i < jobs.length; i += 4) await Promise.all(jobs.slice(i, i + 4).map(([l, at]) => { const b = Buffer.from(bytes); b[at] ^= 1; return damaged(w, b, `line ${l}, byte ${at}`) }))
  assert.equal(tool('verify', (() => { const b = Buffer.from(bytes); b[bytes.length - 5] ^= 1; const p = w.dir + '/bad'; fs.writeFileSync(p, b); return p })()).code === 0, false, 'nor does verify say it is well')
})
check('changed-lines', 'Any other damage: a line missing, twice, out of order or empty, or an entry that does not count up', async w => {
  const { bytes } = await seeded(w), l = bytes.toString().split('\n').slice(0, -1), put = x => Buffer.from(x.join('\n') + '\n'), n = l.length
  assert.equal(await opens(w, bytes), true, 'the log itself opens')
  const redo = (i, f) => { const e = JSON.parse(l[i].slice(65)); f(e); return put([...l.slice(0, i), line(e).trimEnd(), ...l.slice(i + 1)]) }
  const cases = { 'a line missing': put(l.filter((_, i) => i !== 3)), 'the second missing': put(l.filter((_, i) => i !== 1)), 'a line twice': put([...l.slice(0, 4), l[3], ...l.slice(4)]), swapped: put([...l.slice(0, 3), l[4], l[3], ...l.slice(5)]), 'an empty line': put([...l.slice(0, 3), '', ...l.slice(3)]), 'no header': put(l.slice(1)), 'another version': put(['skai3-log-v2', ...l.slice(1)]), 'an empty last line': put([...l, '']),
    seq: redo(n - 1, e => { e.seq++ }), n: redo(n - 1, e => { for (const c of e.crossings) c.n++ }), 'a crossing of nothing recorded': redo(n - 1, e => { e.crossings[0].z = hash('no') }), 'a part not recorded': redo(1, e => { e.handles.unshift({ value: 'x', parts: [hash('no')] }) }), 'not JSON': put([...l.slice(0, -1), `${sha('{')} {`]) }
  for (const [why, b] of Object.entries(cases)) await damaged(w, b, why)
})
check('torn-last-line', 'A last line without its newline is moved to FILE.cut and reported; everything before it is there', async w => {
  const { bytes } = await seeded(w), starts = []; for (let i = bytes.indexOf(10) + 1; i < bytes.length; i = bytes.indexOf(10, i) + 1) starts.push(i)
  const last = starts.at(-1), cuts = [...[1, 30, 64, 65, 66, 200].map(n => [last, last + n]), [last, bytes.length - 1], [starts[3], starts[3] + 100], [0, 0], [0, 5], [0, HEADER.length - 1]]
  for (const [from, to] of cuts) {
    const v = w.child(), b = bytes.subarray(0, to); fs.writeFileSync(v.log, b); const s = v.open(), l = await s.look()
    const want = audit(bytes.subarray(0, from)); assert.equal(l.state, want.cores.get('canvas')?.now ?? hash({ state: 'canvas' }), `cut at ${to}`); await s.lands('human', stroke(9)); await s.close()
    assert.ok(v.bytes().subarray(0, from).equals(bytes.subarray(0, from))); if (to > from) { assert.ok(fs.readFileSync(v.log + '.cut').includes(bytes.subarray(from, to))); assert.ok(s.stderr) } else assert.ok(!fs.existsSync(v.log + '.cut'))
    const t = v.open(); assert.equal((await t.look()).places.length, l.places.length + 1); await t.close(); v.settle()
  }
  assert.equal(await opens(w, bytes.subarray(0, starts[3])), true, 'a whole log that is shorter')
})
check('put-off-the-state', 'A put that does not follow the state it should is an error, though every checksum is right', async w => {
  const { bytes, a } = await seeded(w), f = new Forge(bytes), acts = audit(bytes).actions.filter(x => x.changes && Object.keys(x.changes).length)
  const first = hash({ state: 'canvas' }), put = f.at(acts[1].crossings.at(-1).n), x = f.H(put.x), z = f.H(put.z), now = z.parts[0]; void a
  const nx = f.add(x.value, [first, ...x.parts.slice(1)]), map = f.replace(put.z, z.value, [first, ...z.parts.slice(1)]); void map; void now; put.x = nx; await damaged(w, f.bytes(), 'a put on an older state')
  // One entry with a put taken out of the middle, all numbers made right: the next put does not follow.
  const g = new Forge(bytes), gone = g.entries.findIndex(e => e[0].n === acts[2].n), k = g.entries[gone].length; g.entries.splice(gone, 1); for (const c of g.crossings) for (const q of ['n', 'after', 'of']) if (c[q] > acts[2].n) c[q] -= k
  await damaged(w, g.bytes(), 'an entry taken out')
})
check('one-supervisor', 'A log can have one supervisor', async w => {
  const s = w.open(), a = await s.lands('human', stroke()), was = w.bytes(), t = w.open(), r = await t.send({ op: 'look', by: 'human', core: 'canvas' }); assert.equal(r, null, 'a second one answers nothing'); assert.notEqual((await t.exited).code, 0); assert.ok(w.bytes().equals(was))
  await s.lands('human', stroke(1), { frame: a.frame }); await s.close(); const u = w.open(); assert.equal((await u.look()).places.length, 2); await u.close()
})
check('verify-sound', 'verify runs every core, read, change, put and look again, from the log alone, and changes nothing', async w => {
  w.use('chain', 'lab').grant(['human', 'echo', ['/bin/echo', '5']]); let s = w.open(); for (const x of ['a', 'b']) await s.lands('human', { value: { say: x } }, { core: 'chain' }); await s.lands('human', { value: { send: 1, to: 'echo' } }, { core: 'outbox' }); await s.refused('ai', { value: { send: 1, to: 'echo' } }, { core: 'outbox' })
  const n = (await s.lands('human', stroke())).act; await s.lands('human', { value: { undo: n } }); await s.loses('human', { value: { undo: n } }); await s.fails('human', { value: 5 }, { core: 'lab' }); await s.close(); fs.rmSync(w.cores, { recursive: true }); fs.rmSync(w.grants)
  const v = verify(w.log); assert.deepEqual([v.code, v.open, v.differ.length, v.broken.length], [0, [], 0, 0]); const { log } = w.audit(), again = log.crossings.filter(c => c.f && ('core' in log.handles.get(c.f).value || [OP.read, OP.change, OP.put, OP.look].includes(c.f))).length
  assert.ok(typeof v.checked === 'number' && v.checked >= again && v.checked <= log.crossings.length, `checked ${v.checked}, ${again} can be run again, of ${log.crossings.length}`)
  // A log put together by us from the same crossings is as good.
  const p = w.dir + '/ours'; fs.writeFileSync(p, new Forge(w.bytes()).bytes()); audit(fs.readFileSync(p)); assert.equal(verify(p).code, 0)
})
// Each alters one thing in f and gives the numbers verify should name (any of them), and whether as differ or broken.
const alter = {
  'core output': (f, A) => { const c = A.lands.crossings.at(-2), z = f.H(c.z), old = c.z, nz = f.add({ ...z.value, done: { landed: '*', really: true } }, z.parts), p = f.at(A.lands.crossings.at(-1).n); f.at(c.n).z = nz; const x = f.H(p.x); p.x = f.add(x.value, x.parts.map(q => q === old ? nz : q)); return [[c.n], 'differ'] },
  'core refusal': (f, A) => { const c = A.refused.crossings.at(-1), z = f.H(c.z); f.at(c.n).z = f.add({ done: { refused: z.value.done.refused + ' and more' } }, z.parts); return [[c.n], 'differ'] },
  'step of another act': (f, A) => { const c = f.at(A.refused.crossings[1].n), x = f.H(c.x); c.x = f.add('step', [x.parts[0], x.parts[1], x.parts[2], nameOf({ value: 'other nonsense' })]); return [[c.n], 'broken'] },
  'step of another actor': (f, A) => { const c = f.at(A.refused.crossings[1].n), x = f.H(c.x); c.x = f.add('step', [x.parts[0], hash({ actor: 'ai' }), x.parts[2], x.parts[3]]); return [[c.n], 'broken'] },
  'step of another frame': (f, A) => { const c = f.at(A.refused.crossings[1].n), x = f.H(c.x); c.x = f.add('step', [x.parts[0], x.parts[1], hash({ state: 'canvas' }), x.parts[3]]); return [[c.n], 'broken'] },
  'step with a memory': (f, A) => { const c = f.at(A.refused.crossings[1].n), x = f.H(c.x); c.x = f.add('step', [f.add('a memory'), ...x.parts.slice(1)]); return [[c.n], 'any'] },
  'read answer': (f, A) => { const c = A.lab.crossings.find(c => c.f === OP.read), z = f.H(c.z), nz = f.add({ ...z.value, p: [null, 0] }, z.parts); f.at(c.n).z = nz; return [[c.n, c.n + 1], 'differ'] },
  'change answer': (f, A) => { const c = A.lab.crossings.find(c => c.f === OP.change); f.at(c.n).z = NOTHING; return [[c.n, c.n + 1], 'differ'] },
  'read of another request': (f, A) => { const c = f.at(A.lab.crossings.find(c => c.f === OP.read).n), x = f.H(c.x); c.x = f.add('now', [x.parts[0], f.add({ read: ['q'] })]); return [[c.n, c.n + 1], 'any'] },
  'read of another state': (f, A) => { const c = f.at(A.lab.crossings.find(c => c.f === OP.read).n), x = f.H(c.x); c.x = f.add('now', [hash({ state: 'lab' }), x.parts[1]]); return [[c.n, c.n + 1], 'any'] },
  'look shown another state': (f, A) => { const c = f.at(A.look); c.z = hash({ state: 'canvas' }); return [[c.n], 'differ'] },
  'command of another request': (f, A) => { const s = A.sent.crossings.find(c => !('z' in c)); f.at(s.n).x = f.add('another request'); return [[s.n, s.n + 1, s.n + 2], 'broken'] },
  'command never asked for': (f, A) => { const s = f.at(A.sent.crossings.find(c => !('z' in c)).n); s.f = f.add({ command: ['/bin/rm'], name: 'rm' }); return [[s.n, s.n + 1, s.n + 2], 'broken'] },
  'command told another output': (f, A) => { const c = f.crossings.find(c => 'of' in c); c.z = f.add({ exit: 0, output: 'forged', stderr: '' }); return [[c.n, c.n + 1], 'broken'] },
  'denial of another ask': (f, A) => { const c = f.at(A.denied.crossings.find(c => c.f === OP.authority).n), x = f.H(c.x); c.x = f.add({ ...x.value, asked: 'nothing' }, x.parts); return [[c.n, c.n + 1], 'broken'] },
  'put as another actor': (f, A) => { const c = f.at(A.last.crossings.at(-1).n), x = f.H(c.x), z = f.H(c.z); c.x = f.add({ ...x.value, by: 'human' }, x.parts); c.z = f.add({ ...z.value, by: 'human' }, z.parts); return [[c.n], 'broken'] },
  'put of more than was asked': (f, A) => { const c = f.at(A.last.crossings.at(-1).n), z = f.H(c.z), n = z.value.act; c.z = f.add({ ...z.value, put: { ...z.value.put, more: [[null, 0], [null, n]] } }, z.parts); return [[c.n], 'differ'] },
  'step after another crossing': (f, A) => { const c = f.at(A.refused.crossings[1].n); c.after = A.lands.crossings.at(-1).n; return [[c.n], 'broken'] }
}
check('verify-altered', '17. A log whose core output was altered, or whose step was told of another act, with checksums made right: verify reports it', async w => {
  w.use('lab').grant(['ai', 'echo', ['/bin/echo', '5']]); const s = w.open(), S = (...l) => ({ value: { script: l } }), id = {}
  id.lands = (await s.lands('human', stroke())).act; await s.refused('ai', { value: 'other nonsense' }); id.refused = (await s.refused('human', { value: 'nonsense' })).act; const p = (await s.lands('human', S({ put: { p: 0 }, parts: ['v'], done: 1 }), { core: 'lab' })).act
  id.lab = (await s.done('human', S({ ask: 'read', req: { read: ['p'] } }, { ask: 'change', req: { change: p } }, { done: 1 }), { core: 'lab' })).act; id.sent = (await s.lands('ai', { value: { send: 1, to: 'echo' } }, { core: 'outbox' })).act; id.denied = (await s.refused('human', { value: { send: 1, to: 'echo' } }, { core: 'outbox' })).act
  await s.look('ai'); const look = (await s.stats()).crossings; id.last = (await s.lands('ai', stroke(3), { frame: s.looks.at(-1).state })).act; await s.close()
  const bytes = w.bytes(), a = audit(bytes); assert.equal(verify(w.log).code, 0)
  for (const [why, change] of Object.entries(alter)) {
    const f = new Forge(bytes), A = { look, ...Object.fromEntries(Object.entries(id).map(([k, n]) => [k, a.byN.get(n)])) }, [ns, kind] = change(f, A), out = f.bytes(), file = `${w.dir}/altered`; read(out); assert.ok(!out.equals(bytes)); fs.writeFileSync(file, out)
    const v = verify(file), all = [...v.differ, ...v.broken], got = kind === 'differ' ? v.differ : kind === 'broken' ? v.broken : all
    assert.equal(v.code, 1, `${why}: verify saw nothing`); assert.ok(got.some(x => ns.includes(x.n)), `${why}: ${kind} at one of ${ns}, received ${canonical(all)}`); w.note(`${why}: ${v.differ.length} differ, ${v.broken.length} broken`)
    for (const d of v.differ) assert.equal(d.recorded, f.at(d.n).z, 'recorded is what the log says')
    if (['core output', 'step of another act'].includes(why)) { w.note(`${why}: opening ${await opens(w, out) ? 'accepts' : 'refuses'} it`) }
  }
}); void count
