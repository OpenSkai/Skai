'use strict'
// One world, killed at step k, and what must be true of the log after. Situation 13.
const { assert, stroke, hash, read, audit, fs, sleep, L } = { ...require('./harness.js'), L: require('./log.js') }
// f(world, first) makes a log to begin with.
async function base(w, f) { const s = w.open(); await f(s); await s.close(); return w.bytes() }

// o: seed a log to begin with, core, by, made(look), job, follow, studio, after(world, answer, open, facts).
// Resolves to whether this run was not killed. facts: what was there when it stopped.
async function killed(w, k, lose, o) {
  const { seed, core = 'canvas', by = 'human', made = () => stroke(), after } = o, v = w.child(`-crash-at ${k}${lose ? ' -lose-unsynced' : ''}`); v.granted = w.granted && structuredClone(w.granted); if (v.granted) v.grants_(v.granted)
  if (seed) fs.writeFileSync(v.log, seed); const j = o.job && v.job(by), was = seed ? read(seed).entries.length : 0
  const s = o.studio ? await v.openStudio({}, { crashAt: k, lose }) : v.open({ crashAt: k, lose }), c = o.studio ? await s.studio().catch(() => null) : s
  const session = o.studio ? c?.greeting.session : (await s.send({ op: 'open', by }))?.session, page = new L.Page(); let l = null, r = null, q = null
  if (session) {
    const f = o.follow && { views: [], take(x) { page.apply(x); this.views.push(x); c.installed(x) } }; if (f) c.followers.set(session + ' ' + core, f)
    l = await c.send({ op: 'look', session, core, ...(o.follow && { follow: true }) }); q = l && c.request(by, made(l), { on: l, id: 'the-act' }); r = q && await c.send(q)
    if (r && f) { const end = Date.now() + 3000; while (f.views.at(-1).state !== r.state && !c.over && Date.now() < end) await sleep(2); await c.send({ op: 'stats' }) }
  }
  let e; if (o.studio && c && !s.exit) { const x = await c.send({ op: 'close' }); if (x) c.order({ exit: 0 }); e = await s.exited } else e = await s.end(); if (e.code !== 0) assert.equal(e.signal, 'SIGKILL', JSON.stringify(e))
  const bytes = v.size() ? v.bytes() : Buffer.alloc(0), left = read(bytes), a = audit({ ...left, torn: null }), ran = j ? j.runs() : 0
  // Before its own first sync it may take the last entry it found for unsynced: see AMBIGUOUS.md.
  assert.ok(left.entries.length >= (lose && !session ? was - 1 : was), 'nothing that was there is gone'); if (lose) assert.equal(left.torn.length, 0, 'what was not synced was cut')
  if (l) assert.ok(a.views.has(l.view), 'an answered look is there'); for (const x of page.applied ? c.views : []) assert.ok(a.views.has(x.view), 'a view that was sent is there'); if (r) assert.deepEqual({ id: q.id, ...a.answers.get(q.id) }, r, 'an answered act is there')
  assert.ok(ran <= 1); if (ran) assert.equal(a.actions.at(-1).id, 'the-act', 'a command that ran had its request in the log, synced')
  // Open again: the same state, and a retry gives the same answer, or is the first.
  const t = v.open(), x = await t.look(by, core), open = (await t.stats()).open; assert.deepEqual(open, a.open); assert.equal(x.base, null, 'a new session gets a full look')
  if (left.torn.length) { assert.ok(fs.readFileSync(v.log + '.cut').includes(left.torn), 'the cut line was moved'); assert.ok(t.stderr, 'and reported') } else assert.ok(v.bytes().subarray(0, bytes.length).equals(bytes), 'what was there is untouched')
  const before = a.cores.get(core)?.now ?? hash({ state: core }), there = a.answers.has('the-act'); assert.equal(x.state, before, 'the state is what the log left')
  const again = q ?? t.request(by, made(x), { on: x, id: 'the-act' }), y = await t.good(again), z = await t.good(again); assert.deepEqual(z, y); if (r) assert.deepEqual(y, r); else if (there) assert.deepEqual(y, { id: 'the-act', ...a.answers.get('the-act') })
  const act = a.answers.get('the-act'), stuck = act && 'unresolved' in act; if (stuck) { assert.deepEqual(y, { id: 'the-act', act: y.act, unresolved: act.unresolved }); assert.equal((await t.look(by, core)).state, before, 'nothing is put for it') } else assert.ok(y.state, JSON.stringify(y))
  if (j) { await sleep(5); assert.equal(j.runs(), stuck ? ran : 1, 'once') }
  await t.close(); const got = c ? c.views.map(x => x.view) : []; await after?.(v, y, open, { there, answered: !!r, a, left, got, stuck, l, ran, reopened: v.audit() }); v.settle(); if (open.length || !w.keep) { w.keep = w.dir + '/kept'; fs.copyFileSync(v.log, w.keep) }
  if (k % 7 === 0) v.sound(); await v.destroy(); w.children.splice(w.children.indexOf(v), 1); return e.code === 0 && !!r
}
const filled = n => v => { const a = v.audit(); assert.equal([...a.cores.get('canvas').places.values()].filter(p => p[0] !== null).length, n) }
module.exports = { base, killed, filled }
