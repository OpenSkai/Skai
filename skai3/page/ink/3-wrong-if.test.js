'use strict'
// "It is wrong if" 1 to 4.
const test = require('node:test'), assert = require('node:assert')
const { script } = require('./lib/world')
const { clone } = require('./lib/base')
const { plan } = require('./lib/plans')
const check = (name, spec, f) => test(name, script(name, spec, f))
const ONE = 'A stroke is said to be saved that is not in the log, or a person is not told that one was not saved.'
const TWO = 'Something is drawn twice, vanishes for a moment while it is being saved, or is there twice after a retry.'
const THREE = 'What an act says its actor was looking at is not what the page showed when the gesture began.'
const FOUR = 'An old answer or an old view takes the page back.'
const ai = k => ({ points: [[k, 1], [2, 2]], color: '#0000ff', size: 2 })
const open = (make, o) => { const w = make(o); w.settle(); return w }
const told = w => w.history.filter(h => h.output.effects.some(e => e.tell)).length

check('Wrong if 1: said to be saved and not in the log', ONE, make => {
  const w = open(make, { plan: plan('', { 2: ['busy', 'busy'], 5: ['busy'] })() })
  const all = () => { if (w.ink.saved()) for (const id of w.everMade.keys()) assert.ok(w.sup.byId.has(id), id) }
  for (let i = 0; i < 7; i++) { w.stroke(); all(); if (i % 3 === 2) { w.undo(); all() } if (i % 2) { w.next(); all() } }
  while (w.ready()) { w.deliver(); all() }
  assert.equal(w.ink.saved(), true)
})
for (const bad of ['error', 'failed', 'refused', 'unresolved']) {
  check('Wrong if 1: not saved and not told: ' + bad, ONE, make => { const w = open(make, { plan: plan('', { 1: bad, 3: bad })() }); w.stroke(); w.stroke(); w.stroke(); w.settle(); assert.ok(told(w) >= 2) })
  check('Wrong if 1: not saved and not told, from the recovery file: ' + bad, ONE, make => { const w = open(make, { plan: plan('', { 1: bad, 3: bad })() }); w.stroke(); w.stroke(); w.stroke(); w.restart(); w.settle(); assert.ok(told(w) >= 2) })
}
check('Wrong if 2: the answer first, then the view', TWO, make => {
  const w = open(make)
  for (let i = 1; i < 5; i++) { w.stroke(); while (w.ready()) { w.deliver(); assert.equal(w.ink.drawn().length, i) } }
})
check('Wrong if 2: later strokes are answered first', TWO, make => {
  const w = open(make, { plan: plan('', { 1: 'slow', 2: 'slow' })() })
  for (let i = 1; i < 5; i++) { w.stroke(); assert.equal(w.ink.drawn().length, i); while (w.ready()) { w.deliver(); assert.equal(w.ink.drawn().length, i) } }
  while (w.sup.running().length) { w.end(w.sup.running().pop()); while (w.ready()) { w.deliver(); assert.equal(w.ink.drawn().length, 4) } }
  w.settle()
})
check('Wrong if 2: twice after a retry', TWO, make => {
  const w = open(make, { plan: plan('', { 1: ['busy', 'busy', 'busy'] })() }); w.stroke(); while (w.ready()) { w.deliver(); assert.equal(w.ink.drawn().length, 1) }
  w.stroke(); w.take(); w.restart(); w.settle(); assert.equal(w.ink.drawn().length, 2); w.restart(); w.settle(); assert.equal(w.ink.drawn().length, 2); assert.equal(w.sup.acts.size, 2)
})
check('Wrong if 3: everything changes between pen down and pen up', THREE, make => {
  const w = open(make, { plan: plan('', { 2: 'error' })() })
  w.stroke(); w.stroke(); w.other('ai', ai(1)); w.pen()
  const shown = { delivery: w.page.inst.delivery, pending: [...w.page.kept.keys()] }
  w.settle(); w.undo(); w.other('ai', ai(2)); w.settle(); w.event({ up: true })
  const o = [...w.page.kept.values()].pop().request
  assert.equal(o.delivery, shown.delivery); assert.deepEqual(o.scene.value.pending, shown.pending); w.settle()
})
check('Wrong if 3: an undo that waited names what was there when it was asked for', THREE, make => {
  const w = open(make), was = w.page.inst.delivery
  w.stroke(); w.other('ai', ai(1)); w.undo(); w.stroke(); w.settle()
  const u = [...w.sup.byId.values()].find(e => e.request.made.value.undo).request
  assert.equal(u.delivery, was); assert.equal(u.scene.value.pending.length, 1)
})
check('Wrong if 3: after a restart', THREE, make => {
  const w = open(make); w.stroke(); w.undo(); w.restart(); w.settle(); w.stroke(); w.settle()
  assert.equal(new Set([...w.sup.byId.values()].map(e => e.request.session)).size, 2)
})
check('Wrong if 4: every old answer and view again, after every line', FOUR, make => {
  const w = open(make); w.stroke(); w.undo(); w.stroke(); w.other('ai', ai(1))
  while (w.ready()) { w.deliver(); for (const l of w.lines.slice()) w.event({ line: clone(l) }) }
  w.page.quiet(); assert.equal(w.ink.drawn().length, 2)
})
check('Wrong if 4: an old `busy` after the answer, before the view', FOUR, make => {
  const w = open(make, { plan: plan('', { 1: ['busy'] })() }); w.stroke(); w.next(); const busy = clone(w.lines[w.lines.length - 1]); assert.equal(busy.error, 'busy')
  w.next(); assert.ok(w.page.reqs[0].answer && !w.page.inst.mine.size); w.event({ line: busy }); assert.equal(w.ink.drawn().length, 1); w.settle(); assert.equal(w.ink.drawn().length, 1)
})
check('Wrong if 4: views of the session before', FOUR, make => {
  const w = open(make); w.stroke(); w.settle(); w.undo(); w.settle(); const old = w.lines.filter(l => l.view).map(clone)
  w.restart(); for (const l of old) w.event({ line: l }); w.settle(); for (const l of old) { w.event({ line: l }); w.event({ line: { ...l, view: l.view + 1e6 } }) }
  assert.equal(w.ink.drawn().length, 0)
})
