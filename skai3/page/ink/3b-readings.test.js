'use strict'
// Sentences that can be read in several ways (AMBIGUOUS.md). Each script goes to where the readings differ. Any of them
// passes; the runs have one line for each, with the same input, what the page gave, and what that reading gives.
const test = require('node:test'), assert = require('node:assert')
const { World, write, differs } = require('./lib/world')
const { clone } = require('./lib/base')
const { plan } = require('./lib/plans')
const ai = { points: [[1, 1], [2, 2]], color: '#0000ff', size: 2 }

function reading(name, spec, options, play, what, all) {
  test(name, () => {
    let w = null
    try {
      w = new World(options)
      play(w)
      const input = w.history.map(h => ({ life: h.life, event: h.event, ids: h.ids })), output = clone(what(w))
      const given = all(w)
      for (const [how, second] of Object.entries(given)) write({ case: name, function: 'read as: ' + how, input, output: { page: output, second: clone(second) }, spec })
      assert.ok(new Set(Object.values(given).map(x => JSON.stringify(x))).size > 1, 'the readings differ here')
      w.settle(); w.whole()
    } catch (e) { differs(name, spec, {}, w, e); throw e }
  })
}
const drawn = w => w.ink.drawn()
const paper = (w, v) => w.page.scene({ group: 0, rec: 0, lost: 0, ...v }).map(i => i.mark)
const unresolved = { plan: plan('', { 1: 'unresolved' })() }

reading('A combination on the paper', 'What is drawn is `installed`', {}, w => {
  w.settle(); w.stroke(); w.other('ai', ai); w.stroke(); w.settle()
  const l = w.placesOf(); w.other('ai', { combine: l.map(p => p.place), as: 'h' }, l.map(p => p.h)); w.settle(); w.undo(); w.settle()
}, drawn, w => ({ 'the marks in it, in its place': paper(w, {}), 'nothing': paper(w, { group: 1 }) }))

reading('An undo from the recovery file that has no answer', 'A request from the recovery file is not drawn while it has no answer', {}, w => {
  w.settle(); w.stroke(); w.settle(); w.undo(); w.restart(); w.next()
}, drawn, w => ({ 'it takes nothing away yet': paper(w, {}), 'it takes away the act it names': paper(w, { rec: 1 }) }))

reading('An undo from the recovery file whose stroke is in the log', 'A request from the recovery file is not drawn while it has no answer', {}, w => {
  w.settle(); w.stroke(); w.undo(); w.take(); w.restart(); w.next()
}, drawn, w => ({ 'it takes nothing away yet': paper(w, { rec: 1 }), 'it takes away the stroke it waits for, if that is known': paper(w, { rec: 2 }) }))

reading('An undo that lost, before the view that has it', 'what it was about leaves the paper', {}, w => {
  w.settle(); w.stroke(); w.settle(); w.stroke(); w.settle(false)
  const p = w.placesOf()[1]; w.undo(); w.other('ai', { erase: [p.place] }, [p.h]); w.take()
  while (w.down[0].id === undefined) w.down.push(w.down.shift())           // its answer comes first
  w.deliver()
}, drawn, w => ({ 'it takes nothing away from its answer on': paper(w, {}), 'it does until `installed.mine` has its act': paper(w, { lost: 1 }) }))

const scene = w => [...w.page.kept.values()].pop().request.scene.value.pending
reading('`pending` in a scene after a restart', 'the ids in `pending`', {}, w => {
  w.settle(); w.stroke(); w.stroke(); w.restart(); w.next(); w.names = [{ rec: 1 }, { rec: 0 }].map(p => w.page.pendingIds(p)); w.stroke()
}, scene, w => ({ 'with the requests from the file that have no answer': w.names[0], 'without them, since they are not drawn': w.names[1] }))

reading('last() after a quit', 'the mark that an undo would take away, or undefined', {}, w => { w.settle(); w.stroke(); w.settle(); w.event({ quit: true }) },
  w => ({ last: w.ink.last() || null }), w => ({ 'the last mark on the paper that is this actor\'s': { last: w.ink.drawn()[0] }, 'an undo does nothing any more: undefined': { last: null } }))

const count = (w, f) => w.history[w.history.length - 1].output.effects.filter(f).length
reading('A patch without a handle that an earlier view had', 'every handle that its places need is there', {}, w => {
  w.settle(); w.other('ai', ai); w.settle(); w.other('ai', ai); assert.ok(w.ready()); const l = w.down.shift(); l.handles = {}; w.event({ line: l })
}, w => ({ installed: count(w, e => e.send && e.send.op === 'installed') }), () => ({ 'it is there: applied': { installed: 1 }, 'the view does not have it: a full look': { installed: 0 } }))

reading('A second patch that cannot be applied, while a look is on its way', 'If not, it is not applied, and the page asks for a full look.', {}, w => {
  w.settle(); w.other('ai', ai); assert.ok(w.ready()); const l = w.down.shift(); l.base--; w.event({ line: clone(l) }); l.view++; w.event({ line: l })
}, w => ({ looks: count(w, e => e.send && e.send.op === 'look') }), () => ({ 'it has asked': { looks: 0 }, 'it asks each time': { looks: 1 } }))

reading('The entry of an undo that got its number', 'says in `undoes` which request it waits for', {}, w => { w.settle(); w.stroke(); w.undo(); w.next() },
  w => ({ undoes: [...w.page.kept.values()].pop().undoes === undefined ? 0 : 1 }), () => ({ 'it waits no more: without `undoes`': { undoes: 0 }, 'with `undoes`, and `made`': { undoes: 1 } }))

reading('A request from the file, when it is sent', 'It comes before the `send` of it', {}, w => { w.settle(); w.stroke(); w.restart(); w.next() },
  w => ({ keeps: w.history.filter(h => h.life === 2).flatMap(h => h.output.effects).filter(e => e.keep).length }), () => ({ 'Studio has it already': { keeps: 0 }, 'it is kept again, as it is': { keeps: 1 } }))
