'use strict'
// Sessions and views: situations 24, 25, 26, 33 and 37, "Following", and what a report does.
const { check, assert, stroke, erase, undo, nameOf, shown, places, sameView, shownBy, sleep, SCENE, hash, OP } = require('./lib/harness.js')
const A = i => nameOf(stroke(i)), both = w => w.editors('human', 'ai')
const views = (w, from = 0) => { const a = w.audit(); return [...a.views.values()].filter(v => v.n > from) }
const pages = w => { const a = w.audit(); return a.log.crossings.filter(c => c.f && 'page' in Object(a.H(c.f).value)) }
// What a page has, against a full look at that state on another session of its actor.
const checkPage = async (s, f) => { const l = await s.look(f.by, f.core, { state: f.page.state }); assert.deepEqual(f.page.shown(), shownBy(l), 'the page has what a full look at that state has') }

check('held-back', '24. A page follows, draws ten strokes and reports nothing: ten answers, ten syncs, one view. Then it reports: one view more, one sync more, with all ten strokes', async w => {
  const s = both(w).open(), f = await s.follow('human', 'canvas', { report: false }), one = f.last, st = await s.stats(), acts = []
  // The first act names the view, which is a report: that gives rise to the one view.
  for (let i = 0; i < 10; i++) acts.push(await s.lands('human', stroke(i), { on: one })); const e = await s.stats(); assert.deepEqual([e.syncs - st.syncs, e.entries - st.entries], [10, 10])
  await f.until(v => v !== one); assert.equal(f.views.length, 2); assert.equal(f.last.base, one.view); assert.equal(f.last.state, acts[0].state)
  s.installed(f.last); await f.upTo(acts[9].state); const g = await s.stats(); assert.deepEqual([g.syncs - e.syncs, g.entries - e.entries], [1, 1]); assert.equal(f.views.length, 3); assert.equal(f.page.shown().places.length, 10); await checkPage(s, f); await s.close(); assert.equal(views(w).filter(v => v.follow).length, 3); w.sound()
})
check('held-back-from-another', '24. The same, when what is drawn names a view that does not follow: the one view is the first', async w => {
  const s = both(w).open(), on = await s.look(), f = await s.follow('human', 'canvas', { report: false }), one = f.last, st = await s.stats(); let r; for (let i = 0; i < 10; i++) r = await s.lands('human', stroke(i), { on })
  const e = await s.stats(); assert.deepEqual([e.syncs - st.syncs, e.entries - st.entries], [10, 10]); assert.equal(f.views.length, 1); s.installed(one); await f.upTo(r.state); const g = await s.stats(); assert.deepEqual([g.syncs - e.syncs, g.entries - e.entries], [1, 1])
  assert.equal(f.views.length, 2); assert.equal(f.last.places.length, 10); assert.deepEqual([f.last.base, f.last.mine.length], [one.view, 10]); await checkPage(s, f); await s.close(); w.sound()
})
check('report-lost', '25. A view is installed and the report is lost. The next act names the view: accepted, and verify finds nothing', async w => {
  const s = both(w).open(), f = await s.follow('human', 'canvas', { report: false }), a = await s.lands('human', stroke(1), { on: f.last }); await f.upTo(a.state); const two = f.last, b = await s.lands('human', stroke(2), { on: two }); await f.upTo(b.state); assert.equal(f.last.base, two.view); await checkPage(s, f); await s.close(); assert.equal(pages(w).length, 0, 'no other report is written for it'); w.sound()
})
check('report-and-act', 'An act names its view, and this is the same report, so no other is written for it, also if one came and was still waiting to be written', async w => {
  const s = both(w).open(), f = await s.follow('human', 'canvas', { report: false }), one = f.last; s.installed(one); await s.stats(); assert.equal(pages(w).length, 0, 'it waits for the next entry'); const a = await s.lands('human', stroke(1), { on: one }); s.installed(one); await f.upTo(a.state); s.installed(f.last); s.installed(f.last)
  const b = await s.lands('ai', stroke(2)); await f.upTo(b.state); await s.stats(); assert.deepEqual(pages(w).map(c => c.delivery), [f.views[1].view], 'once, and not for the one an act named'); await s.close(); w.sound()
})
check('reports-go-first', 'Reports of pages that came in since the entry before go first in it, and the view that an entry gives rise to goes last', async w => {
  const s = both(w).open(), h = await s.follow('human'), g = await s.follow('ai'); await s.stats(); const r = await s.lands('human', stroke(), { on: await s.look() }); await h.upTo(r.state); await g.upTo(r.state); await s.lands('ai', stroke(1), { on: g.last }); await sleep(20); await s.close()
  const a = w.audit(), e = a.log.entries.find(e => e.crossings.some(c => c.n === r.act)); assert.equal(e.views, 2); assert.deepEqual(e.crossings.slice(-2).map(c => c.session), [h.session, g.session], 'in the order they were opened'); assert.ok(a.log.entries.some(e => e.reports > 0)); w.sound()
})
check('reports-at-the-end', 'When it ends, reports not yet written are written', async w => {
  const s = both(w).open(), f = await s.follow(); void f; const l = await s.look(); s.installed(l); await s.close(); assert.deepEqual(pages(w).map(c => c.delivery).sort((a, b) => a - b), [f.last.view, l.view]); w.sound()
})
check('one-sync-a-stroke', 'So a view held back costs one sync, at most one for each report. A page that follows and keeps up costs none', async w => {
  const s = both(w).open(), f = await s.follow(); await s.lands('human', stroke(0), { on: f.last }); await f.until(v => v.places.length === 1); const st = await s.stats(); let r
  for (let i = 1; i <= 20; i++) { r = await s.lands('human', stroke(i), { on: f.last }); await f.upTo(r.state) } const e = await s.stats(); assert.deepEqual([e.syncs - st.syncs, e.entries - st.entries], [20, 20]); assert.equal(f.views.length, 22); await checkPage(s, f); await s.close(); w.sound()
})
check('patch-says', 'A patch has every place that holds another handle in its state than in its base state, once, with what it holds in the end, null if nothing', async w => {
  const s = both(w).open(), p = []; for (let i = 0; i < 4; i++) p.push('#' + (await s.lands(i % 2 ? 'ai' : 'human', stroke(i))).act); const f = await s.follow('human', 'canvas', { report: false }), one = f.last
  const gone = await s.lands('ai', erase([p[0]], [A(0)])), back = await s.lands('ai', erase([p[1]], [A(1)])); await s.lands('ai', undo(back.act)); const x = await s.lands('ai', stroke(9)); await s.lands('ai', undo(x.act)); const y = await s.lands('human', stroke(0)); await s.lands('ai', erase([p[3]], [A(3)])); void gone
  s.installed(one); await f.until(v => v !== one); assert.deepEqual(f.last.places, [[p[0], null, 0], [p[3], null, 3], ['#' + y.act, A(0), 5]]); assert.deepEqual(f.last.mine, [y.act], 'only those after its base'); await checkPage(s, f); await s.close(); w.sound()
})
check('follow-again', 'A new look with follow takes the place of what was outstanding, and is full. A report about an earlier view is written down and changes nothing else', async w => {
  const s = both(w).open(), on = await s.look('ai'), f = await s.follow('human', 'canvas', { report: false }), one = f.last; await s.lands('ai', stroke(1), { on }); const two = await s.look('human', 'canvas', { follow: true }); assert.equal(two.base, null); assert.equal(two.places.length, 1); const r = await s.lands('ai', stroke(2), { on })
  const st = await s.stats(); s.installed(one); await s.stats(); await sleep(50); assert.equal((await s.stats()).syncs, st.syncs, 'nothing came of it'); assert.equal(f.views.length, 2); s.installed(two); await f.upTo(r.state); assert.equal(f.last.base, two.view); await checkPage(s, f); await s.close(); assert.deepEqual(pages(w).map(c => c.delivery), [one.view, two.view]); w.sound()
})
check('look-changes-nothing', 'A look without follow changes nothing of this', async w => {
  const s = both(w).open(), f = await s.follow('human'), l = await s.look(); s.installed(l); const a = await s.lands('ai', stroke(1)); await f.upTo(a.state); assert.equal(f.last.base, f.views[0].view); const m = await s.look('human', 'canvas', { state: l.state }); assert.equal(m.base, null); const b = await s.lands('human', stroke(2), { on: m }); await f.upTo(b.state); assert.equal(f.last.base, f.views[1].view); await checkPage(s, f); await s.close(); w.sound()
})
check('follow-two-cores', 'At most one outstanding view for each session and core', async w => {
  const s = both(w).use('chain').open(), c = await s.follow('human', 'canvas', { report: false }), k = await s.follow('human', 'chain', { report: false }), one = c.last, two = k.last
  const a = await s.lands('ai', stroke()), b = await s.lands('ai', { value: { say: 1 } }, { core: 'chain' }); s.installed(two); await k.upTo(b.state); assert.equal(c.views.length, 1); s.installed(one); await c.upTo(a.state); assert.equal(k.views.length, 2); await checkPage(s, c); await checkPage(s, k); await s.close(); w.sound()
})
check('follow-a-command', 'The view goes at the end of the entry that ends an action: with a command, that is its last', async w => {
  const j = w.job('human'); j.hold(); const s = both(w).open(), f = await s.follow('human', 'outbox'), p = s.act('human', { value: { send: 1, to: 'job' } }, { on: f.last }); await j.started(); await s.lands('ai', stroke()); assert.equal(f.views.length, 1); j.go(); const r = await p; await f.upTo(r.state); assert.equal(f.last.places.length, 1); await checkPage(s, f); await s.close(); w.sound()
})
check('command-as-report', 'An act that starts a command names the outstanding view, and the state had moved on: its view comes alone, or at the end of a later action', async w => {
  const j = w.job('human'); w.job('ai', 'quick'); j.hold(); const s = both(w).open(), f = await s.follow('human', 'outbox', { report: false }), one = f.last, t = await s.lands('ai', { value: { send: 0, to: 'quick' } }, { core: 'outbox' }), p = s.act('human', { value: { send: 1, to: 'job' } }, { on: one }); await j.started(); await sleep(100)
  const early = f.views.length > 1; w.readings('when a report arrives and the state had moved on meanwhile, in an entry of its own', { act: 'starts a command and names the outstanding view' }, { views: f.views.length }, { 'at once, alone': { views: 2 }, 'at the end of the entry that ends an action': { views: 1 } }); w.note(`the view came ${early ? 'at once' : 'later'}`); if (early) assert.equal(f.last.state, t.state)
  j.go(); const r = await p; if (early) s.installed(f.last); await f.upTo(r.state); await checkPage(s, f); await s.close(); w.sound()
})
check('answer-first', 'The answer to an act is always told before any view, on the same connection, whose state has the act in it, if the act was asked for on this connection and is not a retry', async w => {
  const j = w.job('human'); j.hold(); const s = both(w).open(), f = await s.follow(), g = await s.follow('ai', 'canvas', { report: false }), o = await s.follow('human', 'outbox'), on = f.last, one = g.last
  // At which place in what this connection was told a view first had the act, and the answer came.
  const order = r => { const a = w.audit(), has = s.told.findIndex(t => t.view && a.fold(t.view.state).acts.some(x => x.n === r.act)), at = s.told.findIndex(t => t.answer?.id === r.id && 'state' in t.answer); assert.ok(has >= 0 && at >= 0, 'both were told'); assert.ok(at < has, `act ${r.act} was answered as number ${at}, and a view had it as number ${has}`) }
  // By the actor of the page, and by another one of this connection.
  const all = [await s.lands('human', stroke(), { on }), await s.lands('ai', stroke(1), { on: await s.look('ai') })]; await f.upTo(all[1].state)
  // The act is the report of the outstanding view, and gives rise to the next: that has it.
  all.push(await s.lands('ai', stroke(2), { on: one })); await g.until(v => v.base)
  // A look and a report that were sent right behind it, without waiting.
  let l = await s.look(); const p = s.act('human', stroke(3), { on: l }), q = s.good({ op: 'look', session: l.session, core: 'canvas' }); s.installed(g.last); all.push(await p); l = await q; assert.equal(l.state, all[3].state); await g.upTo(l.state)
  // Ten at once, each with a view for the page that keeps up.
  all.push(...await Promise.all(Array.from({ length: 10 }, (_, i) => s.lands('human', stroke(10 + i), { on: l })))); await f.upTo(all.at(-1).state)
  // One that ends after a command. A retry meanwhile is told that it is not known yet, which is not its answer.
  const c = s.request('human', { value: { send: 1, to: 'job' } }, { on: o.last, id: 'slow' }), r = s.good(c); await j.started(); const again = s.good(c); assert.ok('unresolved' in await r, 'the first to come is that of the retry'); j.go(); const final = await again; await o.upTo(final.state); all.push(final)
  all.forEach(order); await s.close(); w.sound()
})
check('ignored-reports', 'A report is ignored if the session is not one of this connection, the view is not that session\'s, or it was made before', async w => {
  const s = both(w).open(), f = await s.follow('human', 'canvas', { report: false }), g = await s.follow('ai', 'canvas', { report: false }), st = await s.stats()
  for (const o of [{ session: g.session, view: f.last.view }, { session: 's1', view: f.last.view }, { session: 'nobody', view: f.last.view }, { session: f.session, view: 1 }, { session: f.session, view: 99999 }, { session: f.session, view: -1 }]) s.tell({ op: 'installed', ...o })
  await s.lands('human', stroke(), { on: await s.look() }); assert.equal(pages(w).length, 0); assert.deepEqual([f.views.length, g.views.length], [1, 1]); s.installed(f.last); s.installed(f.last); await f.until(v => v.base); assert.equal((await s.stats()).entries - st.entries, 3); await s.close(); assert.equal(pages(w).length, 1); assert.equal(s.orphans.length, 0, 'nothing answers a report'); w.sound()
})
check('wrong-delivery', '26. An act names a view of another session, of another actor, one that was never prepared, or a scene with another state than the view\'s: an error, nothing recorded', async w => {
  const s = both(w).open(), first = await s.look(), r = await s.lands('human', stroke()), on = await s.look(), ai = await s.look('ai'), again = await s.open('human'), other = await s.look('human', 'canvas', { session: again }), m = stroke(5), q = (o, more) => s.request('human', m, { on: { ...on, ...o }, ...more })
  const bad = { 'of another session': q({ session: again }), 'of the ai\'s session': q({ session: ai.session }), 'the ai\'s view': q({ view: ai.view }), 'the ai\'s view and session': q({ view: ai.view, session: ai.session }), 'never prepared': q({ view: 99999 }), 'an act and no view': q({ view: r.act }), boot: q({ view: 1 }), 'no view': q({ view: null }), 'as text': q({ view: String(on.view) }), 'another state': q({ state: first.state }), 'another view, this state': q({ view: first.view }), 'not a state': q({ state: nameOf(stroke()) }), 'no such session': q({ session: 's99999' }), 'no session': q({ session: undefined }),
    'two parts': { ...q({}), scene: { value: { scene: SCENE, pending: [] }, parts: [on.state, on.state] } }, 'no parts': { ...q({}), scene: { value: { scene: SCENE, pending: [] }, parts: [] } } }
  for (const [why, o] of Object.entries(bad)) await s.refuse(o, why); await s.refuse({ ...q({}), by: 'ai' }, 'as the ai, from the human\'s view')
  // Each of these is well, and so is an older view, and the other session's own.
  await s.lands('human', m, { on }); await s.lands('human', m, { on: other }); await s.lands('human', m, { on: first }); await s.close(); w.sound()
})
check('wrong-core', '37. An act for one core with a view of another: an error', async w => {
  const s = both(w).use('chain').open(), c = await s.look(), k = await s.look('human', 'chain'), made = { value: { say: 1 } }; await s.refuse(s.request('human', made, { on: { ...c, core: 'chain' } })); await s.refuse(s.request('human', stroke(), { on: { ...k, core: 'canvas' } })); await s.refuse(s.request('human', made, { on: { ...k, state: c.state } })); await s.lands('human', made, { on: k }); await s.close()
})
check('scene-form', 'The value of the scene has the form above. pending names requests, none twice, and not this one; one that is in the log has to be an act of the same actor and core', async w => {
  const s = both(w).use('chain').open(), on = await s.look(), k = await s.look('human', 'chain'), a = await s.lands('human', stroke(1), { on, id: 'mine' }); await s.lands('ai', stroke(2), { id: 'theirs' }); await s.lands('human', { value: { say: 1 } }, { on: k, id: 'chained' }); await s.refuse(s.request('ai', stroke(), { on, id: 'an error' })); await s.act('human', { value: 'no sense' }, { on, id: 'refused' })
  const scene = value => ({ ...s.request('human', stroke(3), { on }), scene: { value, parts: [on.state] } })
  for (const v of [null, 5, {}, { scene: SCENE }, { pending: [] }, { scene: { view: 1 }, pending: [] }, { scene: { brush: 1 }, pending: [] }, { scene: null, pending: [] }, { scene: SCENE, pending: null }, { scene: SCENE, pending: 'mine' }, { scene: SCENE, pending: [5] }]) await s.refuse(scene(v), JSON.stringify(v))
  for (const pending of [['theirs'], ['chained'], ['x', 'x'], ['mine', 'mine'], ['x', 'theirs']]) await s.refuse(s.request('human', stroke(3), { on, pending }), `pending ${pending}`); await s.refuse(s.request('human', stroke(3), { on, id: 'self', pending: ['self'] }), 'pending itself')
  const pending = ['mine', 'refused', 'an error', 'never arrived'], b = await s.lands('human', stroke(3), { on, pending, scene: { view: null, brush: [1, { x: null }] } }); await s.close(); const u = w.audit(); assert.deepEqual(u.H(u.byN.get(b.act).scene), { value: { scene: { view: null, brush: [1, { x: null }] }, pending }, parts: [on.state] }); void a; w.sound()
})
check('sent-again', '33. A request is sent, committed, and the answer is lost with the connection. The next session sends it again as it was: the same answer, and nothing twice. With another scene, session, delivery or payload: an error', async w => {
  let s = both(w).open(); const on = await s.look(), q = s.request('human', stroke(), { on, id: 'the-one', pending: ['before'] }), was = w.size(); s.send(q).catch(() => {}); while (w.size() === was) await sleep(2); await s.kill()
  s = w.open(); await s.session('human'); const l = await s.look(); assert.equal(l.places.length, 1); const st = await s.stats(), r = await s.good(q); assert.deepEqual(await s.good(q), r); assert.equal(r.state, l.state); assert.deepEqual(await s.stats().then(x => [x.syncs, x.entries, x.crossings]), [st.syncs, st.entries, st.crossings])
  const again = { ...q, scene: { ...q.scene, value: { scene: { ...SCENE, brush: 0 }, pending: ['before'] } } }, p2 = { ...q, scene: { ...q.scene, value: { scene: SCENE, pending: [] } } }
  for (const [why, o] of Object.entries({ scene: again, pending: p2, session: { ...q, session: l.session }, delivery: { ...q, delivery: l.view }, 'session and delivery': s.request('human', stroke(), { on: l, id: 'the-one', pending: ['before'] }), payload: { ...q, made: stroke(1) }, parts: { ...q, made: { ...stroke(), parts: [A(0)] } }, actor: { ...q, by: 'ai' }, core: { ...q, core: 'outbox' } })) await s.refuse(o, `another ${why}`)
  // A new act from the view of the session before is as good.
  await s.lands('human', stroke(2), { on }); await s.close(); w.sound()
})
check('connection-of-the-actor', 'First of all, the connection has to be one for that actor: one that opened a session for it', async w => {
  let s = both(w).open(); const on = await s.look('ai'), q = s.request('ai', stroke(), { on, id: 'x' }), r = await s.good(q); await s.close(); s = w.open(); await s.refuse(q, 'a retry without a session for the ai'); await s.refuse(s.request('ai', stroke(1), { on })); await s.session('human'); await s.refuse(q); await s.session('ai'); assert.deepEqual(await s.good(q), r); await s.lands('ai', stroke(1), { on }); await s.close()
})
check('sessions', 'A session is one connection of one actor. Its name is s and the n of the crossing that opened it. It ends when the supervisor does', async w => {
  let s = w.open(); const a = await s.open('human'), b = await s.open('human'), c = await s.open('😀'.repeat(100)); assert.equal(new Set([a, b, c]).size, 3); for (const o of [{ op: 'open' }, { op: 'open', by: '' }, { op: 'open', by: 5 }, { op: 'open', by: 'x'.repeat(101) }]) await s.refuse(o)
  await s.refuse({ op: 'look', core: 'canvas' }); await s.refuse({ op: 'look', session: 's1', core: 'canvas' }, 'the boot is no session'); await s.refuse({ op: 'look', session: 's' + (+a.slice(1) + 100), core: 'canvas' }); const v = await s.look('human', 'canvas', { session: b }); assert.equal(v.session, b); await s.refuse({ op: 'look', session: b, core: 'canvas', state: v.state, follow: true }, 'a state cannot be followed'); await s.close()
  s = w.open(); await s.refuse({ op: 'look', session: b, core: 'canvas' }, 'a session that ended'); await s.open('human'); await s.refuse({ op: 'look', session: b, core: 'canvas' }); await s.close(); const u = w.audit(); assert.deepEqual([...u.sessions.values()].map(x => x.actor), ['human', 'human', '😀'.repeat(100), 'human']); assert.equal(u.log.crossings[a.slice(1) - 1].f, OP.session)
})
check('identity', 'log is 32 hex digits, chosen at random when the file is made and the same at every boot', async w => {
  const ids = async v => { const s = v.open(), r = await s.good({ op: 'open', by: 'human' }); await s.close(); return r.log }, a = await ids(w), b = await ids(w), c = await ids(w.child('other')); assert.match(a, /^[0-9a-f]{32}$/); assert.equal(a, b); assert.notEqual(a, c)
})
check('look-at-old-states', 'The view is of the present state, or of state: its places, and mine up to that state', async w => {
  const s = both(w).open(), first = await s.look(), seen = [first]; assert.deepEqual([first.places, first.mine, first.handles, first.base], [[], [], {}, null]); assert.equal(first.state, hash({ state: 'canvas' }))
  for (let i = 0; i < 6; i++) { if (i === 3) await s.lands('human', erase([seen[1].places[0][0]], [seen[1].places[0][1]])); else await s.lands(i % 2 ? 'ai' : 'human', stroke(i)); seen.push(await s.look()) } for (const l of seen) sameView(await s.look('human', 'canvas', { state: l.state }), l); await s.close()
  const t = w.open(); for (const l of seen) sameView(await t.look('human', 'canvas', { state: l.state }), l); for (const state of [hash('no'), nameOf(stroke()), 'x', 5, hash({ state: 'outbox' })]) await t.refuse({ op: 'look', session: await t.session('human'), core: 'canvas', state }); await t.close()
})
void shown; void places
