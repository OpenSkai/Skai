'use strict'
// Situations 2 to 8 and 12 to 15, as far as ink.js decides them, and what it adds to 1, 9 and 16.
const test = require('node:test'), assert = require('node:assert')
const { script } = require('./lib/world')
const { clone } = require('./lib/base')
const { plan } = require('./lib/plans')
const check = (name, spec, f) => test(name, script(name, spec, f))
const ai = { points: [[1, 1], [2, 2]], color: '#0000ff', size: 2 }
const acts = w => w.up.filter(o => o.op === 'act')
const open = (make, o) => { const w = make(o); w.settle(); return w }

check('Situation 1: the same marks', 'Draw, quit, open: the same marks, byte for byte, and the same pixels.', make => {
  const w = open(make)
  for (let i = 0; i < 6; i++) w.stroke(i / 7, 1e-7 * i)
  w.event({ quit: true }); w.settle()
  const was = JSON.stringify(w.ink.drawn().map(m => [m.points, m.color, m.size]))
  assert.equal(w.page.kept.size, 0); w.restart(); w.settle()
  assert.equal(JSON.stringify(w.ink.drawn().map(m => [m.points, m.color, m.size])), was)
})
check('Situation 2: draw and undo at once', 'the undo\'s scene has the stroke as pending. Both arrive in order, and nothing is left on the paper.', make => {
  const w = open(make); w.stroke(); w.undo()
  const [a, u] = [...w.page.kept.values()]
  assert.deepEqual(u.request.scene.value.pending, [a.request.id]); assert.equal(u.undoes, a.request.id)
  assert.deepEqual(w.ink.drawn(), []); w.settle(); assert.deepEqual(w.ink.drawn(), []); assert.deepEqual([...w.sup.acts.values()].map(x => x.id), [a.request.id, u.request.id])
})
check('Situation 3: a view arrives while a mark is being drawn', 'The mark goes on, the view is applied under it, and the act names the older view.', make => {
  const w = open(make), was = w.page.inst.delivery
  w.pen(); w.event({ move: [1, 2] }); w.other('ai', ai); w.next(); assert.equal(w.ink.drawn().length, 2)
  w.event({ move: [3, 4] }); w.event({ up: true }); assert.equal(acts(w)[0].delivery, was); assert.ok(w.page.inst.delivery > was); w.settle()
})
check('Situation 4: ten strokes faster than they are answered', 'each is on the paper all the time, once.', make => {
  const w = open(make)
  for (let i = 0; i < 10; i++) w.stroke()
  assert.equal(w.ink.drawn().length, 10)
  while (w.ready()) { w.deliver(); assert.equal(w.ink.drawn().length, 10) }
})
for (const committed of [false, true]) for (const crash of [false, true]) {
  const how = (committed ? 'after' : 'before') + ' it was committed, ' + (crash ? 'the page\'s process dies' : 'the supervisor is killed')
  check((crash ? 'Situation 14: ' : 'Situation 5: ') + how, 'The next start draws it once, whether it had been committed or not.', make => {
    const w = open(make); w.stroke(); w.settle(); w.stroke()
    if (committed) w.take()
    w.restart(crash); assert.equal(w.page.kept.size, 1); w.settle(); assert.equal(w.ink.drawn().length, 2); assert.equal(w.page.kept.size, 0); w.whole()
  })
  check('Situation 6: ' + how, 'The same, with an undo waiting for that stroke.', make => {
    const w = open(make); w.stroke(); w.settle(); w.stroke(); w.undo()
    if (committed) w.take()
    w.restart(crash); assert.equal(w.page.kept.size, 2); w.settle(); assert.equal(w.ink.drawn().length, 1); assert.equal(w.page.kept.size, 0); w.whole()
  })
}
check('Situation 7: another actor draws while the page does nothing', 'it appears.', make => {
  const w = open(make); w.other('ai', ai); w.next(); assert.equal(w.ink.drawn().length, 1); w.settle(); w.other('ai', ai); w.settle(); assert.equal(w.ink.drawn().length, 2)
})
for (const what of ['base', 'handle']) check('Situation 8: a patch without its ' + what, 'A patch arrives with a base that is not installed, or without a handle it needs: a full look, and the right paper.', make => {
  const w = open(make); w.stroke(); w.settle(); w.stroke(); w.other('ai', ai)
  for (let i = 0; w.ready(); i++) {
    const l = w.down.shift()
    if (l.base && !w.bent) { w.bent = true; if (what === 'base') l.base = 1; else l.handles = {} }
    w.event({ line: l })
  }
  assert.ok(w.bent); w.page.quiet(); assert.equal(w.ink.drawn().length, 3)
})
check('Situation 9: quitting while a stroke is on its way', 'it is in the log, or in the recovery file.', make => {
  const w = open(make); w.stroke(); w.pen(); w.event({ quit: true }); assert.equal(w.page.kept.size, 2); w.next(); w.restart(); assert.equal(w.page.kept.size, 1); w.settle(); assert.equal(w.ink.drawn().length, 2)
})
check('Situation 12: draw, draw, undo, undo, without waiting', 'nothing is left on the paper or in the state, and nothing was an error.', make => {
  const w = open(make); w.stroke(); w.stroke(); w.undo(); w.undo(); assert.deepEqual(w.ink.drawn(), []); w.settle()
  assert.deepEqual(w.ink.drawn(), []); assert.deepEqual(w.sup.paper(w.sup.now), []); assert.ok(!w.history.some(h => h.output.effects.some(e => e.tell)))
})
for (const bad of ['error', 'failed', 'refused', 'unresolved']) check('Situation 13: a stroke fails while three made after it are on their way: ' + bad, 'it leaves the paper and the person is told, the three stay and are saved.', make => {
  const w = open(make, { plan: plan('', { 1: bad })() })
  for (let i = 0; i < 4; i++) w.stroke()
  assert.equal(w.ink.drawn().length, 4); w.next(); assert.equal(w.ink.drawn().length, 3)
  while (w.ready()) { w.deliver(); assert.equal(w.ink.drawn().length, 3) }
  assert.equal(w.placesOf().length, 3)
})
check('Situation 15: pen down after a stroke was answered and before its view came', 'the scene names the stroke as pending.', make => {
  const w = open(make); w.stroke(); const id = acts(w)[0].id
  w.next(); assert.ok(w.page.reqs[0].answer && !w.page.inst.mine.size)
  w.pen(); w.settle(); w.event({ up: true }); assert.deepEqual(acts(w).pop().scene.value.pending, [id]); w.settle()
})
check('Situation 16: quitting while a command runs', 'the request is in the recovery file.', make => {
  const w = open(make, { plan: plan('', { 1: 'slow' })() }); w.stroke(); w.stroke(); w.event({ quit: true }); w.settle(false)
  assert.equal(w.page.kept.size, 1); w.end(); w.restart(); w.settle(); assert.equal(w.page.kept.size, 0); assert.equal(w.ink.drawn().length, 2); w.whole()
})
check('Recovery: the command runs still, and ends while the next page is there', 'Once the command ends, the answer is the final one.', make => {
  const w = open(make, { plan: plan('', { 1: 'slow' })() }); w.stroke(); w.stroke(); w.take(); w.restart(true); w.settle(); assert.equal(w.page.kept.size, 1); assert.equal(w.ink.drawn().length, 1); assert.equal(w.ink.aside(), 1); assert.equal(w.ink.saved(), true)
  w.end(); w.settle(); assert.equal(w.ink.drawn().length, 2); assert.equal(w.page.kept.size, 1); assert.equal(w.ink.aside(), 1, 'for as long as it is open')
  w.restart(true); assert.equal(w.ink.aside(), 0); w.settle(); assert.equal(w.page.kept.size, 0); assert.equal(w.ink.aside(), 0); assert.equal(w.ink.drawn().length, 2); w.whole()
})

// what is said about recovery
check('Recovery: the requests in the file are sent in order, exactly as they are', 'On start, after the first view, the requests in the file are sent in order, exactly as they are.', make => {
  const w = open(make)
  for (let i = 0; i < 5; i++) w.stroke()
  const was = [...w.page.kept.values()].map(e => clone(e.request))
  w.restart(); w.pen(); w.event({ up: true }); assert.equal(acts(w).length, 0)
  while (acts(w).length < 5) w.next()
  assert.deepEqual(acts(w).map(o => JSON.stringify(o)), was.map(o => JSON.stringify(o))); w.settle(); assert.equal(w.ink.drawn().length, 5)
})
check('Recovery: a request from the file is not drawn while it has no answer', 'A request from the recovery file is not drawn while it has no answer, since the log may have it already.', make => {
  const w = open(make); w.stroke(); w.stroke(); w.take(); w.restart(); w.next()
  assert.equal(w.ink.drawn().length, 1); w.settle(); assert.equal(w.ink.drawn().length, 2)
})
check('Recovery: new gestures wait until all were sent', 'New gestures wait until all were sent.', make => {
  const w = open(make); w.stroke(); w.undo(); w.stroke(); w.restart(); w.next(); w.stroke(); w.undo(); w.stroke(); w.settle(); assert.equal(w.ink.drawn().length, 2)
})
check('Recovery: more than 32 in the file', 'At most 32 are sent and unanswered.', make => {
  const w = open(make)
  for (let i = 0; i < 45; i++) w.stroke()
  w.undo(); w.restart(); w.next(); w.stroke(); w.settle(); assert.equal(w.ink.drawn().length, 45)
})
for (const bad of ['error', 'failed', 'refused', 'busy']) check('Recovery: an undo that waited, for one that is ' + bad, 'An undo that waited gets `{"value": {"undo": n}}` from the answer to what it undoes, and is dropped if that did not land.', make => {
  const w = open(make, { plan: plan('', { 1: bad })() }); w.stroke(); w.undo(); w.stroke(); w.restart(); w.settle(); assert.equal(w.page.kept.size, 0); assert.equal(w.ink.drawn().length, 1)
})
check('Recovery: an undo that waits for one that is `unresolved` stays too, as it is', 'An undo that waits for one that is `unresolved` stays too, as it is.', make => {
  const w = open(make, { plan: plan('', { 1: 'slow' })() }); w.stroke(); w.undo(); w.stroke(); w.take(); w.restart(true); w.settle(); assert.equal(w.page.kept.size, 2); assert.equal(w.ink.drawn().length, 1)
  w.stroke(); w.restart(true); w.settle(); assert.equal(w.page.kept.size, 2); assert.equal(w.ink.drawn().length, 2)
  w.end(); w.settle(); w.restart(); w.settle(); assert.equal(w.page.kept.size, 0); assert.equal(w.ink.drawn().length, 2); w.whole()
})
check('Recovery: the supervisor ended while the command ran', 'Whether a command ran is unknown, and nobody can say later.', make => {
  const w = open(make, { plan: plan('', { 2: 'slow' })() }); w.stroke(); w.stroke(); w.undo(); w.stroke(); w.take(); w.take()
  for (let i = 0; i < 3; i++) { w.restart(); w.settle(); assert.equal(w.page.kept.size, 2); assert.equal(w.ink.drawn().length, 2) }
  w.whole()
})
check('Recovery: what is in the file and what the page makes anew are written together', 'What is in the file and what the page makes anew are written together if things end again.', make => {
  const w = open(make); w.stroke(); w.stroke(); w.restart(); w.next(); w.stroke(); w.pen(); w.restart(); assert.equal(w.page.kept.size, 4); w.settle(); assert.equal(w.ink.drawn().length, 4); w.whole()
})
check('Recovery: an undo waits while the request before it is finished with', 'So the page can die and nothing is lost', make => {
  const w = open(make); w.stroke(); w.stroke(); w.undo(); w.undo(); w.next(); w.restart(true); w.settle(); assert.deepEqual(w.ink.drawn(), []); assert.equal(w.page.kept.size, 0); w.whole()
})
