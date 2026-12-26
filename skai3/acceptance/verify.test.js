'use strict'
// Situations 17 and 34, and "Reading a log": verify, against logs altered with every checksum made right.
const { check, assert, stroke, erase, nameOf, hash, read, audit, Forge, OP, NOTHING, fs, short, actorHandle } = require('./lib/harness.js')
const S = (...l) => ({ value: { script: l } }), lab = { core: 'lab' }, box = { core: 'outbox' }

// A log with one of everything. id: the acts, by name.
async function everything(w) {
  w.use('lab').editors('human', 'ai').grant(['ai', 'echo', ['/bin/echo', '5']]); const s = w.open(), id = {}, on = await s.look(); id.lands = await s.lands('human', stroke(), { on }); await s.refused('ai', { value: 'other nonsense' }); id.refused = await s.refused('human', { value: 'nonsense' }); const p = await s.lands('human', S({ put: { p: 0 }, parts: ['v'], done: 1 }), lab)
  id.lab = await s.done('human', S({ ask: 'read', req: { read: ['p'] } }, { ask: 'seen', req: { seen: ['p'] } }, { ask: 'change', req: { change: p.act } }, { done: 1 }), lab); id.sent = await s.lands('ai', { value: { send: 1, to: 'echo' } }, box); id.denied = await s.refused('human', { value: { send: 1, to: 'echo' } }, box)
  const f = await s.follow('ai'), at = '#' + id.lands.act; id.edited = await s.lands('ai', erase([at], [nameOf(stroke())]), { on: f.last }); await f.until(v => v.base); id.noedit = await s.fails('ai', S({ put: { p: 0 }, parts: ['mine'], done: 1 }), lab); await s.look(); await s.look('ai'); id.last = await s.lands('ai', stroke(3), { on: f.last }); await f.until(v => v.places.length === 1); await s.stats(); await s.close(); return Object.fromEntries(Object.entries(id).map(([k, r]) => [k, r.act]))
}
// Each alters one thing in f, and gives the numbers verify should name (any of them), and whether as differ, broken or any.
// A: the actions by name, and a, the whole audit.
const crossingOf = (A, op, nth = 0) => A.crossings.filter(c => c.f === op)[nth]
const reStep = (f, A, i, g) => { const c = f.at(A.crossings[i].n), x = f.H(c.x); c.x = f.add('step', g([...x.parts])); return [[c.n], 'broken'] }
const config = (f, a, g) => { const old = a.lives[0].config, h = structuredClone(f.H(old)); g(h); return f.replace(old, h.value, h.parts) }
const altered = {
  '17. a core\'s recorded output': (f, A) => { const c = A.lands.crossings.at(-2), z = f.H(c.z), old = c.z, nz = f.add({ ...z.value, done: { landed: '*', really: true } }, z.parts), p = f.at(A.lands.crossings.at(-1).n); f.at(c.n).z = nz; const x = f.H(p.x); p.x = f.add(x.value, x.parts.map(q => q === old ? nz : q)); return [[c.n], 'differ'] },
  '17. a core\'s refusal': (f, A) => { const c = A.refused.crossings.at(-1), z = f.H(c.z); f.at(c.n).z = f.add({ done: { refused: z.value.done.refused + ' and more' } }, z.parts); return [[c.n], 'differ'] },
  '17. a step told of another act': (f, A) => reStep(f, A.refused, 1, p => [p[0], p[1], p[2], nameOf({ value: 'other nonsense' })]),
  'a step told of another actor': (f, A) => reStep(f, A.refused, 1, p => [p[0], actorHandle('ai'), p[2], p[3]]),
  'a step told of another scene': (f, A) => reStep(f, A.refused, 1, p => [p[0], p[1], A.lands.scene, p[3]]),
  'a step with a memory': (f, A) => reStep(f, A.refused, 1, p => [f.add('a memory'), ...p.slice(1)]),
  'a step told of another answer': (f, A) => { const i = A.lab.crossings.findIndex(c => c.f === OP.read) + 1; return reStep(f, A.lab, i, p => [p[0], p[1], p[2], f.add({ p: [null, 0] })]) },
  'what read answered': (f, A) => { const c = crossingOf(A.lab, OP.read), z = f.H(c.z); f.at(c.n).z = f.add({ ...z.value, p: [null, 0] }, z.parts); return [[c.n, c.n + 1], 'differ'] },
  'what seen answered': (f, A) => { const c = crossingOf(A.lab, OP.seen), z = f.H(c.z); f.at(c.n).z = f.add({ ...z.value, p: [null, 0] }, z.parts); return [[c.n, c.n + 1], 'differ'] },
  'what change answered': (f, A) => { const c = crossingOf(A.lab, OP.change); f.at(c.n).z = NOTHING; return [[c.n, c.n + 1], 'differ'] },
  'a read of another request': (f, A) => { const c = f.at(crossingOf(A.lab, OP.read).n), x = f.H(c.x); c.x = f.add('now', [x.parts[0], f.add({ read: ['q'] })]); return [[c.n, c.n + 1], 'any'] },
  'a read of another state': (f, A) => { const c = f.at(crossingOf(A.lab, OP.read).n), x = f.H(c.x); c.x = f.add('now', [hash({ state: 'lab' }), x.parts[1]]); return [[c.n, c.n + 1], 'any'] },
  'a seen of another scene': (f, A) => { const c = f.at(crossingOf(A.lab, OP.seen).n), x = f.H(c.x); c.x = f.add('then', [A.lands.scene, x.parts[1]]); return [[c.n, c.n + 1], 'any'] },
  'a look that gave another state': (f, A, a) => { const v = [...a.views.values()].find(v => v.core === 'canvas' && !v.base && v.state !== hash({ state: 'canvas' }) && !a.actions.some(x => x.view === v) && !v.reported); f.at(v.n).z = hash({ state: 'canvas' }); return [[v.n], 'any'] },
  'a command given another request': (f, A) => { const s = A.sent.crossings.find(c => 'f' in c && !('z' in c)); f.at(s.n).x = f.add('another request'); return [[s.n, s.n + 1, s.n + 2], 'broken'] },
  'a command never asked for': (f, A) => { const s = f.at(A.sent.crossings.find(c => 'f' in c && !('z' in c)).n); s.f = f.add({ command: ['/bin/rm'], name: 'rm' }); return [[s.n, s.n + 1, s.n + 2], 'broken'] },
  'a core told another output of a command': (f) => { const c = f.crossings.find(c => 'of' in c); c.z = f.add({ exit: 0, output: 'forged', stderr: '' }); return [[c.n, c.n + 1], 'broken'] },
  'a put as another actor': (f, A) => { const c = f.at(A.last.crossings.find(c => c.f === OP.put).n), x = f.H(c.x), z = f.H(c.z), old = c.z; c.x = f.add({ ...x.value, by: 'human' }, x.parts); f.replace(old, { ...z.value, by: 'human' }, z.parts); return [[c.n], 'any'] },
  'a put of more than was asked': (f, A) => { const c = f.at(A.last.crossings.find(c => c.f === OP.put).n), z = f.H(c.z); f.replace(c.z, { ...z.value, put: { ...z.value.put, more: [[null, 0], [null, z.value.act]] } }, z.parts); return [[c.n], 'any'] },
  'a step that follows another crossing': (f, A) => { const c = f.at(A.refused.crossings[1].n); c.after = A.lands.crossings.at(-1).n; return [[c.n], 'broken'] },
  '34. a denial made a grant': (f, A) => { const c = f.at(crossingOf(A.denied, OP.authority).n); c.z = f.add({ granted: 'echo' }, [A.sent.commands[0].f]); return [[c.n, c.n + 1], 'any'] },
  '34. a grant made a denial': (f, A) => { const c = f.at(crossingOf(A.sent, OP.authority).n); c.z = f.add({ denied: 'no' }); return [[c.n, c.n + 1], 'any'] },
  '34. a denied edit made a grant': (f, A) => { const c = f.at(crossingOf(A.noedit, OP.authority).n); c.z = f.add({ granted: ['p'] }); return [[c.n, c.n + 1], 'any'] },
  '34. a granted edit made a failure': (f, A) => { const c = f.at(crossingOf(A.edited, OP.authority).n); c.z = f.add({ failed: 'no' }); return [[c.n, c.n + 1], 'any'] },
  '34. a grant to edit other places': (f, A) => { const c = f.at(crossingOf(A.edited, OP.authority).n), z = f.H(c.z); c.z = f.add({ granted: [...z.value.granted, 'zz'] }); return [[c.n], 'any'] },
  '34. an edit taken out of the configuration': (f, A, a) => { config(f, a, h => { h.value.edits = h.value.edits.filter(e => e[0] !== 'ai') }); const n = crossingOf(A.edited, OP.authority).n; return [[n, n + 1], 'any'] },
  'a command taken out of the configuration': (f, A, a) => { config(f, a, h => { h.value.commands = []; const gone = h.parts.indexOf(A.sent.commands[0].f); h.parts.splice(gone, 1); for (const k in h.value.cores) if (h.value.cores[k] > gone) h.value.cores[k]-- }); const n = crossingOf(A.sent, OP.authority).n; return [[n, n + 1], 'any'] },
  '34. another core source in the configuration': (f, A, a) => { config(f, a, h => { const i = h.value.cores.canvas, c = f.H(h.parts[i]); h.parts[i] = f.add({ ...c.value, source: c.value.source + '\n# another\n' }) }); return [a.actions.filter(x => x.core === 'canvas').flatMap(x => x.crossings.map(c => c.n)), 'any'] },
  '34. another core source in a crossing': (f, A) => { const c = f.at(A.refused.crossings[1].n), k = f.H(c.f); c.f = f.add({ ...k.value, source: k.value.source + '\n# another\n' }); return [[c.n], 'broken'] },
  '34. a session bound to another actor': (f, A, a) => { const s = a.sessions.get(A.lands.session), c = f.at(s.n), x = f.H(c.x); c.x = f.add({ to: 'guest' }, x.parts); c.z = f.add({ actor: 'guest' }); return [[...a.views.values()].filter(v => v.session === s.name).map(v => v.n).concat(a.actions.filter(x => x.session === s.name).map(x => x.n)), 'broken'] },
  '34. an act that names a view of another state': (f, A, a) => { const v = [...a.views.values()].find(v => v.session === A.last.session && v.state !== A.last.sceneState && v.core === 'canvas'), c = f.at(A.last.n); c.delivery = v.n; return [[c.n], 'broken'] },
  'an act that names a view of another session': (f, A, a) => { const v = [...a.views.values()].find(v => v.session !== A.refused.session && v.core === 'canvas'), c = f.at(A.refused.n); c.delivery = v.n; return [[c.n], 'broken'] },
  'an act of a session of another actor': (f, A) => { const c = f.at(A.refused.n); c.session = A.last.session; return [[c.n], 'broken'] },
  'a report of a view of another session': (f, A, a) => { const c = f.crossings.find(c => 'delivery' in c && !('id' in c)); c.session = [...a.sessions.keys()].find(k => k !== c.session); return [[c.n], 'broken'] },
  'a view that continues one that was not installed': (f, A, a) => { const v = [...a.views.values()].find(v => v.base), c = f.crossings.find(c => 'delivery' in c && !('id' in c) && c.delivery === v.base) ?? null, u = [...a.views.values()].find(u => u.session === v.session && !u.reported && !u.follow); void c; const x = f.H(f.at(v.n).x); f.at(v.n).base = u.n; f.at(v.n).x = f.add(x.value, [x.parts[0], u.state]); return [[v.n], 'broken'] }
}
check('verify-sound', 'verify runs every crossing that can be run again, from what is in the log alone, and changes nothing', async w => {
  await everything(w); fs.rmSync(w.cores, { recursive: true }); fs.rmSync(w.grants); const v = w.sound(); assert.deepEqual(v.open, []); assert.equal(v.stopped, 0); const { log } = w.audit(), can = [OP.read, OP.seen, OP.change, OP.put, OP.look], again = log.crossings.filter(c => c.f && ('core' in Object(log.handles.get(c.f).value) || can.includes(c.f))).length
  assert.ok(typeof v.checked === 'number' && v.checked >= again && v.checked <= log.crossings.length, `checked ${v.checked}, ${again} can be run again, of ${log.crossings.length}`); const p = w.dir + '/ours'; fs.writeFileSync(p, new Forge(w.bytes()).bytes()); audit(fs.readFileSync(p)); w.sound(p)
})
check('verify-altered', '17, 34. A log whose recorded core output was altered, or whose step was told of another act, or a decision, a configuration, a session or a view changed, with checksums made right: verify reports each', async w => {
  const id = await everything(w), bytes = w.bytes(), a = audit(bytes); w.sound(); const wrong = []
  for (const [why, change] of Object.entries(altered)) {
    const f = new Forge(bytes), A = Object.fromEntries(Object.entries(id).map(([k, n]) => [k, a.byN.get(n)])), [ns, kind] = change(f, A, a), out = f.bytes(), v0 = w.child(why), file = v0.log; v0.altered = true; read(out); assert.ok(!out.equals(bytes), why); fs.writeFileSync(file, out)
    const v = v0.verify(file), all = [...v.differ, ...v.broken], got = kind === 'differ' ? v.differ : kind === 'broken' ? v.broken : all
    if (v.code !== 1) wrong.push(`${why}: verify saw nothing`); else if (!got.some(x => ns.includes(x.n))) wrong.push(`${why}: ${kind} at one of ${ns}, received ${short(all)}`); for (const d of v.differ) if (d.recorded !== f.at(d.n).z) wrong.push(`${why}: recorded is what the log says`)
    // Our own reader sees it too, but for how a core words why.
    if (why !== '17. a core\'s refusal') try { audit(out); wrong.push(`${why}: our own reader saw nothing`) } catch {}
    if (why.startsWith('17.')) { const s = v0.open(), r = await s.send({ op: 'open', by: 'human' }); await s.end(); assert.ok(fs.readFileSync(file).subarray(0, out.length).equals(out), 'opening does not change it'); w.note(`${why}: opening ${r ? 'accepts' : 'refuses'} it`) }
    await v0.destroy(); w.children.splice(w.children.indexOf(v0), 1)
  }
  assert.deepEqual(wrong, [])
}, { ms: 55000 })
check('verify-inconclusive', 'If a core that came out before is now stopped by a limit, verify prints inconclusive, and exits 2. A stopped output is not expected again', async w => {
  const s = w.use('heavy').open(), r = await s.fails('human', { value: { heavy: 'spin' } }, { core: 'heavy' }), q = await s.refused('human', { value: 'nonsense' }); await s.close(); const n = r.act + 1, make = (g, name) => { const f = new Forge(w.bytes()); g(f); const p = w.dir + '/' + name; fs.writeFileSync(p, f.bytes()); return w.verify(p) }; assert.equal(w.sound().stopped, 1)
  const v = make(f => { f.at(n).z = f.add({ done: 'spun' }) }, 'came-out'); assert.equal(v.code, 2); assert.deepEqual(v.inconclusive, [{ n, inconclusive: 'time' }]); assert.equal(v.stopped, 0)
  const u = make(f => { f.at(q.act + 1).z = f.add({ failed: 'why', stopped: 'memory' }) }, 'not-stopped'); assert.equal(u.code, 0, 'it cannot tell if a step was really stopped'); assert.equal(u.stopped, 2)
})
