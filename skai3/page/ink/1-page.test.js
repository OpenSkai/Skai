'use strict'
// Each rule about the page, one script each. After every event the second version checks everything (lib/paper.js);
// what is asserted here besides makes sure that the script came to the place it is about.
const test = require('node:test'), assert = require('node:assert')
const { World, script, write, FUNCTION } = require('./lib/world')
const { clone, random, LIMIT } = require('./lib/base')
const { plan } = require('./lib/plans')
const check = (name, f, spec = name) => test(name, script(name, spec, f))
const mark = (k, by = '#0000ff') => ({ points: [[k, 1], [k + 1, 2]], color: by, size: 2 })
const acts = w => w.up.filter(o => o.op === 'act')
const open = (make, o) => { const w = make(o); w.settle(); return w }
const plans = what => ({ plan: plan('', what)() })

check('A page asks to follow `canvas` when it is greeted', make => {
  const w = make()
  assert.equal(w.up.filter(o => o.op === 'look').length, 1)
  w.settle(); assert.deepEqual(w.ink.drawn(), [])
})
check('A page without a view yet does not draw', make => {
  const w = make()
  w.pen(); w.event({ move: [4, 4] }); w.event({ up: true }); w.undo(); w.event({ cancel: true }); w.pen()
  assert.equal(acts(w).length, 0); assert.deepEqual(w.ink.drawn(), [])
  w.settle(); assert.deepEqual(w.ink.drawn(), [])
  w.event({ move: [5, 5] }); w.event({ up: true }); w.stroke(); w.settle()
  assert.equal(w.ink.drawn().length, 1)
})
check('A ping, which its page answers', make => {
  const w = make(); w.event({ line: { ping: 0 } }); w.settle(); w.event({ line: { ping: 71 } }); w.pen(); w.event({ line: { ping: 72 } })
})
check('At `down` the mark has two points: [x,y] and [x+.1,y]', make => {
  const w = open(make)
  for (const x of [0, .2, -3.3, 1e-9, 12345.678]) { w.pen(x, x / 3); w.event({ up: true }) }
  w.settle(); assert.equal(w.ink.drawn().length, 5)
})
check('Points are kept as sent, in the paper\'s own coordinates', make => {
  const w = open(make)
  w.pen(.1 + .2, -1 / 3)
  for (const p of [[1e21, 5e-324], [-1.7976931348623157e308, .1], [123456789.12345679, 0]]) w.event({ move: p })
  w.event({ up: true }); w.settle(); assert.equal(w.ink.drawn()[0].points.length, 5)
})
check('A canceled gesture leaves nothing', make => {
  const w = open(make)
  w.stroke(); w.pen(); w.event({ move: [1, 2] }); w.event({ cancel: true }); w.event({ move: [3, 4] }); w.event({ up: true })
  assert.equal(w.everMade.size, 1); w.stroke(); w.settle(); assert.equal(w.ink.drawn().length, 2)
})
check('Pen down freezes the scene. It is not touched again, whatever arrives', make => {
  const w = open(make), e = { down: [1, 1], ...w.look() }, was = clone(e)
  w.stroke(); w.stroke(); w.event(e)
  e.view.x = 999; e.view.scale = 0; e.brush.color = '#ffffff'; e.brush.size = 99; e.down[0] = 77
  w.other('ai', mark(1)); w.settle()
  w.event({ move: [2, 2] }); w.undo(); w.settle()
  w.event({ up: true })
  const o = acts(w).pop()
  assert.deepEqual(o.scene.value.scene, { view: was.view, brush: was.brush })
  assert.equal(o.scene.value.pending.length, 2)
  w.settle()
})
check('However often the act is sent', make => {
  const w = open(make, plans({ 1: ['busy', 'busy', 'busy', 'ok'], 3: ['busy', 'busy'] }))
  w.stroke(); w.next(); w.other('ai', mark(1)); w.next(); w.stroke(); w.next(); w.undo(); w.stroke(); w.settle()
  assert.equal(w.ink.drawn().length, 3)
})
check('The ids in `pending`: marks and undos, in the order they were made', make => {
  const w = open(make)
  w.stroke(); w.stroke(); w.undo(); w.stroke()
  assert.deepEqual([...w.page.kept.values()].pop().request.scene.value.pending.length, 3)
  w.next(); w.pen(); w.settle(); w.event({ up: true }); w.settle()
})
check('Undo is about the last mark on the paper that is this actor\'s: a pending one', make => {
  const w = open(make)
  w.stroke(); w.stroke(); w.settle(); w.stroke(); w.undo()
  assert.equal([...w.page.kept.values()].pop().undoes, [...w.page.kept.keys()][0])
  w.settle(); assert.equal(w.ink.drawn().length, 2)
})
check('Undo: or one whose place is of an act in `mine`', make => {
  const w = open(make)
  w.stroke(); w.other('ai', mark(1)); w.settle(); w.stroke(); w.settle(); w.other('ai', mark(2)); w.other('ai', mark(3)); w.settle()
  w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 4)
  w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 3)
  w.undo(); w.undo(); assert.equal(acts(w).length, 0, 'the rest is somebody else\'s')
})
check('Undo: a mark that was answered and whose view has not come has its number', make => {
  const w = open(make)
  w.other('ai', mark(1)); w.stroke(); w.stroke(); w.next(); w.next()
  while (w.page.reqs.some(r => !r.answer)) w.next()
  w.undo(); assert.ok(acts(w).pop().made.value.undo); w.settle(); assert.equal(w.ink.drawn().length, 2)
})
check('Undo: a place that somebody else emptied is not on the paper', make => {
  const w = open(make)
  w.stroke(); w.stroke(); w.settle()
  const p = w.placesOf().pop(); w.other('ai', { erase: [p.place] }, [p.h]); w.settle()
  w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 0)
})
check('Undo: a mark that somebody else erased and put back is the actor\'s still', make => {
  const w = open(make)
  w.stroke(); w.stroke(); w.settle()
  const p = w.placesOf()[0], r = w.other('ai', { erase: [p.place] }, [p.h]); w.settle(); w.other('ai', { undo: r.act }); w.settle()
  w.undo(); w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 0)
})
check('Undo with nothing to undo makes no request', make => {
  const w = open(make); w.undo(); w.other('ai', mark(1)); w.settle(); w.undo(); w.stroke(); w.undo(); w.undo(); w.settle()
  assert.equal(w.everMade.size, 2)
})
check('Undo while a mark is being drawn is about the last one before it', make => {
  const w = open(make); w.stroke(); w.pen(); w.undo(); w.event({ move: [9, 9] }); w.event({ up: true }); w.settle(); assert.equal(w.ink.drawn().length, 1)
})
check('If its act has no number yet, the undo waits for it, and says in `undoes` which request it waits for', make => {
  const w = open(make)
  w.stroke(); w.stroke(); w.undo(); w.undo(); w.stroke(); w.undo()
  assert.equal(acts(w).length, 2); w.settle(); assert.deepEqual(w.ink.drawn(), [])
})
for (const bad of ['error', 'failed', 'refused']) {
  check('If that one does not land, the person is told and the undo is dropped: ' + bad, make => {
    const w = open(make, plans({ 2: bad }))
    w.stroke(); w.stroke(); w.undo(); w.stroke(); w.settle()
    assert.equal(w.ink.drawn().length, 2); assert.equal(w.ink.saved(), true); assert.equal(w.page.kept.size, 0)
  }, 'If that one does not land, the person is told and the undo is dropped.')
  check('An answer other than success is told to the person, and what it was about leaves the paper: ' + bad, make => {
    const w = open(make, plans({ 2: bad, 4: bad }))
    w.stroke(); w.stroke(); w.stroke(); w.settle(); assert.equal(w.ink.drawn().length, 2)
    w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 2)
    w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 1)
  }, 'An answer other than success is told to the person, in the page, and what it was about leaves the paper.')
}
const ASIDE = 'The request is put aside, with every undo that waits for it: the person is told, it leaves the paper and `pending`, and it is not dropped, so Studio keeps it for the next start. Nothing waits behind it.'
check('`unresolved`: the person is told, it leaves the paper and `pending`, and it is not dropped', make => {
  const w = open(make, plans({ 1: 'unresolved', 3: 'unresolved' }))
  w.stroke(); w.settle(); assert.equal(w.page.kept.size, 1); assert.equal(w.ink.drawn().length, 0)
  w.stroke(); assert.deepEqual(acts(w)[0].scene.value.pending, []); w.settle()
  w.undo(); assert.equal(w.ink.drawn().length, 0); w.settle(); assert.equal(w.ink.drawn().length, 1); assert.equal(w.page.kept.size, 2)
}, ASIDE)
check('`unresolved`: every undo that waits for it is put aside too, and nothing waits behind it', make => {
  const w = open(make, plans({ 2: 'unresolved' }))
  w.stroke(); w.stroke(); w.undo(); w.stroke(); w.undo(); w.stroke(); w.settle()
  assert.equal(w.page.kept.size, 2); assert.equal(w.ink.drawn().length, 2); assert.equal(w.sup.acts.size, 5)
  const [r, u] = [...w.page.kept.values()]; assert.equal(u.undoes, r.request.id); assert.equal(u.request.made, undefined)
  w.pen(); w.event({ up: true }); assert.deepEqual(acts(w)[0].scene.value.pending, []); w.undo(); w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 1)
}, ASIDE)
check('`unresolved`: an undo that is waiting behind the one put aside goes on', make => {
  const w = open(make, plans({ 1: 'unresolved', 2: 'busy' }))
  w.stroke(); w.stroke(); w.undo(); w.undo(); w.stroke(); w.settle(); assert.equal(w.page.kept.size, 2); assert.equal(w.ink.drawn().length, 1)
}, ASIDE)
check('Answers may come in another order when a command is involved', make => {
  const w = open(make, plans({ 1: 'slow', 3: 'slow' }))
  w.stroke(); w.stroke(); w.stroke(); w.other('ai', mark(1)); w.settle(false); assert.equal(w.ink.drawn().length, 4); assert.equal(w.ink.saved(), false)
  w.end(w.sup.running()[1]); w.settle(false); assert.equal(w.ink.drawn().length, 4); w.end(); w.settle(); assert.equal(w.ink.drawn().length, 4); assert.equal(w.ink.saved(), true)
  w.undo(); w.undo(); w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 1)
})
check('An undo waits for a stroke that waits for a command, and what was made after it waits behind it', make => {
  const w = open(make, plans({ 1: 'slow' }))
  w.stroke(); w.undo(); w.stroke(); w.settle(false); assert.equal(w.sup.acts.size, 1); assert.equal(w.ink.drawn().length, 1); w.end(); w.settle(); assert.equal(w.ink.drawn().length, 1)
}, 'What was made after an undo that waits, waits behind it.')
check('"Saved" is shown only when every request has its answer and none was put aside', make => {
  const w = open(make, plans({ 2: 'unresolved', 5: 'unresolved' })); assert.equal(w.ink.aside(), 0)
  w.stroke(); w.stroke(); w.undo(); w.stroke(); assert.equal(w.ink.saved(), false); assert.equal(w.ink.aside(), 0)
  w.settle(); assert.equal(w.ink.saved(), true); assert.equal(w.ink.aside(), 2)
  w.stroke(); assert.equal(w.ink.saved(), false); w.settle(); assert.equal(w.ink.saved(), true); w.stroke(); w.settle(); assert.equal(w.ink.aside(), 3); w.stroke(); w.settle(); assert.equal(w.ink.aside(), 3)
})
check('aside(): an undo that is `unresolved` itself, and one that failed', make => {
  const w = open(make, plans({ 3: 'unresolved', 4: 'failed' })); w.stroke(); w.stroke(); w.undo(); w.settle(); assert.equal(w.ink.aside(), 1); w.stroke(); w.settle(); assert.equal(w.ink.aside(), 1); assert.equal(w.ink.saved(), true)
}, 'aside() → how many requests were put aside, the undos that waited for them included')
check('Quitting waits for saved(), and so not for what was put aside', make => {
  const w = open(make, plans({ 1: 'unresolved' })); w.stroke(); w.undo(); w.stroke(); w.event({ quit: true }); assert.equal(w.ink.saved(), false); w.settle(); assert.equal(w.ink.saved(), true); assert.equal(w.ink.aside(), 2); assert.equal(w.page.kept.size, 2)
})
const LAST = 'ink.last() → the mark that an undo would take away, or undefined'
check('last(): the mark that an undo would take away, at every step', make => {
  const w = make(); assert.equal(w.ink.last(), undefined); w.settle(); assert.equal(w.ink.last(), undefined)
  w.other('ai', mark(1)); w.settle(); assert.equal(w.ink.last(), undefined)
  const p = n => w.ink.last().points[0][0] === n
  w.stroke(100); w.stroke(200); assert.ok(p(200)); w.other('ai', mark(2)); w.settle(); assert.ok(p(200))
  w.pen(300); assert.ok(p(200), 'the live mark is no request yet'); w.undo(); assert.ok(p(100)); w.event({ up: true }); assert.ok(p(300))
  w.undo(); assert.ok(p(100)); w.settle(); assert.ok(p(100)); w.undo(); assert.equal(w.ink.last(), undefined); w.settle(); assert.equal(w.ink.last(), undefined)
}, LAST)
check('last(): it is what the next undo takes away', make => {
  const w = open(make, plans({ 2: 'failed', 4: 'busy' }))
  for (let i = 0; i < 5; i++) { w.stroke(); w.other('ai', mark(i)) }
  for (let i = 0; i < 6; i++) {
    const was = w.ink.drawn(), last = w.ink.last(); w.undo()
    const now = w.ink.drawn().map(m => JSON.stringify(m)), gone = was.filter(m => !now.includes(JSON.stringify(m)))
    if (last) { assert.equal(gone.length, 1); assert.deepEqual(clone(gone[0].points), clone(last.points)) } else assert.equal(gone.length, 0)
    w.next()
  }
  w.settle()
}, LAST)
check('last(): after a restart, and when somebody else took it away', make => {
  const w = open(make); w.stroke(1); w.stroke(2); w.stroke(3); w.settle(); w.restart(); assert.equal(w.ink.last(), undefined); w.settle(); assert.equal(w.ink.last().points[0][0], 3)
  const q = w.placesOf().pop(); w.other('ai', { erase: [q.place] }, [q.h]); w.settle(); assert.equal(w.ink.last().points[0][0], 2)
}, LAST)
check('An undo that lost is told to the person', make => {
  const w = open(make)
  w.stroke(); w.settle()
  const p = w.placesOf()[0]; w.other('ai', { erase: [p.place] }, [p.h]); w.undo(); w.stroke(); w.settle()
  assert.equal(w.ink.drawn().length, 1); assert.equal(w.ink.saved(), true)
}, 'An answer other than success is told to the person, in the page')
check('Requests are sent in the order they were made. What was made after an undo that waits, waits behind it', make => {
  const w = open(make)
  w.stroke(); w.undo(); w.stroke(); w.stroke(); w.undo(); w.stroke()
  assert.equal(acts(w).length, 1); w.next(); assert.equal(acts(w).length, 3); w.settle(); assert.equal(w.ink.drawn().length, 2)
})
check('At most 32 are sent and unanswered', make => {
  const w = open(make)
  for (let i = 0; i < 40; i++) w.stroke()
  assert.equal(w.ink.drawn().length, 40); assert.ok(acts(w).length <= 32)
  w.undo(); w.stroke(); w.settle(); assert.equal(w.ink.drawn().length, 40)
})
check('If an answer is `busy` the same request is sent again', make => {
  const w = open(make, plans({ 1: ['busy', 'busy'], 2: ['busy'], 4: ['busy', 'busy'] }))
  w.stroke(); w.stroke(); w.stroke(); w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 2); assert.equal(w.sup.acts.size, 4)
})
check('If an answer is `busy` the same request is sent again: the first look', make => {
  const w = make(plans({ look: 2 })); w.settle(); w.stroke(); w.settle(); assert.equal(w.ink.drawn().length, 1)
}, 'If an answer is `busy` the same request is sent again.')

// views
check('A view of another session is ignored', make => {
  const w = open(make); w.stroke(); w.settle()
  const v = clone(w.lines.filter(l => l.view).pop())
  w.event({ line: { ...v, session: 's1', view: v.view + 1000, base: null, places: [], mine: [] } })
  w.event({ line: { ...v, session: 's1', view: v.view + 1000, base: v.view, places: [['#5', null, 0]] } })
  assert.equal(w.ink.drawn().length, 1); w.undo(); w.settle()
}, 'A view of another session, or whose delivery id is not above the installed one\'s, is ignored.')
check('A view whose delivery id is not above the installed one\'s is ignored', make => {
  const w = open(make); w.stroke(); w.settle(); w.stroke(); w.settle(); w.undo(); w.settle()
  for (const l of w.lines.filter(l => l.view)) w.event({ line: clone(l) })
  assert.equal(w.ink.drawn().length, 1); w.stroke(); w.settle(); assert.equal(w.ink.drawn().length, 2)
}, 'A view of another session, or whose delivery id is not above the installed one\'s, is ignored.')
const patch = (w, change) => { assert.ok(w.ready()); const l = w.down.shift(); assert.ok(l.view && l.base); change(l); return w.event({ line: l }) }
check('If its `base` is not the installed delivery it is not applied, and the page asks for a full look', make => {
  const w = open(make); w.stroke(); w.stroke(); w.settle(); w.other('ai', mark(1))
  patch(w, l => { l.base-- }); assert.equal(w.ink.drawn().length, 2); w.settle(); assert.equal(w.ink.drawn().length, 3)
})
check('A handle that its places need is not there: a full look', make => {
  const w = open(make); w.stroke(); w.settle(); w.other('ai', mark(1))
  patch(w, l => { l.handles = {} }); w.stroke(); w.settle(); assert.equal(w.ink.drawn().length, 3)
})
check('Two patches that cannot be applied, then the full look', make => {
  const w = open(make); w.stroke(); w.settle(); w.other('ai', mark(1))
  patch(w, l => { l.base += 1; w.event({ line: { ...clone(l), handles: {}, view: l.view } }) }); w.settle(); assert.equal(w.ink.drawn().length, 2)
}, 'If not, it is not applied, and the page asks for a full look.')
check('A first view that is a patch: a full look', make => {
  const w = make(); assert.ok(w.ready()); const l = w.down.shift(); l.base = l.view - 1
  w.event({ line: l }); w.pen(); assert.deepEqual(w.ink.drawn(), []); w.settle(); w.stroke(); w.settle()
}, 'Otherwise it is applied if it is full, or its `base` is the installed delivery')
check('A full look has the places that hold something, and nothing of before stays', make => {
  const w = open(make); w.stroke(); w.stroke(); w.other('ai', mark(1)); w.settle()
  const p = w.placesOf()[0]; w.other('ai', { erase: [p.place] }, [p.h])
  patch(w, l => { l.base -= 1 }); w.settle(); assert.equal(w.ink.drawn().length, 2); w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 1)
})
check('`places` is in order of rank, and a page draws in that order', make => {
  const w = open(make)
  for (let i = 0; i < 12; i++) { w.other('ai', mark(i)); if (i % 5 === 0) w.stroke(); w.settle() }
  for (const i of [0, 3, 8]) { const p = w.sup.paper(w.sup.now)[i], r = w.other('ai', { erase: [p.place] }, [p.h]); w.settle(); w.other('ai', { undo: r.act }); w.settle() }
  assert.equal(w.ink.drawn().length, 15)
})
check('One handle in two places is drawn in both', make => {
  const w = open(make), e = { view: {}, brush: { color: '#101010', size: 1 } }
  for (let i = 0; i < 3; i++) { w.event({ down: [1, 1], ...clone(e) }); w.event({ up: true }); if (i) w.settle() }
  w.other('ai', { points: [[1, 1], [1.1, 1]], color: '#101010', size: 1 }); w.settle(); assert.equal(w.ink.drawn().length, 4)
  w.undo(); w.settle(); assert.equal(w.ink.drawn().length, 3)
}, 'equal handles are the same handle, whoever made them')
check('"Saved" is shown only when every request has its answer', make => {
  const w = open(make)
  assert.equal(w.ink.saved(), true); w.stroke(); assert.equal(w.ink.saved(), false); w.undo(); w.next(); assert.equal(w.ink.saved(), false); w.settle(); assert.equal(w.ink.saved(), true)
})

// ending
check('On quit a mark being drawn ends as if the pen went up, and the page takes no more gestures', make => {
  const w = open(make); w.stroke(); w.pen(); w.event({ move: [8, 8] }); w.event({ quit: true })
  assert.equal(w.everMade.size, 2); w.pen(); w.event({ move: [1, 1] }); w.event({ up: true }); w.undo(); w.settle(); w.pen(); w.undo()
  assert.equal(w.everMade.size, 2); assert.equal(w.ink.drawn().length, 2)
})
check('After a quit an undo that waited is sent, and `busy` ones again', make => {
  const w = open(make, plans({ 1: 'busy', 2: 'busy' })); w.stroke(); w.undo(); w.stroke(); w.event({ quit: true }); w.settle(); assert.equal(w.ink.saved(), true); assert.equal(w.ink.drawn().length, 1)
}, 'Studio waits up to five seconds for every request to be answered.')
check('A quit without a live mark makes nothing', make => { const w = open(make); w.event({ quit: true }); assert.equal(w.everMade.size, 0); const v = make(); v.pen(); v.event({ quit: true }); v.settle(); v.pen(); assert.equal(v.everMade.size, 0) })

// the limit of a line. The many points are not written to the runs: the seed and the sizes are
const long = (name, over, wide, how, spec = 'A mark that would make a line longer than the limit is not sent: the page says so, and it never becomes pending.') => test(name, () => {
  const seed = 5, r = random(seed), out = { by: over }
  let moves = 0
  try {
    let k = 0
    const w = new World(wide ? { id: () => '𝄞'.repeat(190) + String(1000 + k++) } : { id: () => 'r' + (1000 + k++) })
    w.settle(); w.pen(1, 1)
    const m = w.page.live, size = () => 1 + Buffer.byteLength(JSON.stringify(w.page.expected(m, w.sample, w.page.open.pending[0], { value: m.mark })))
    let left = LIMIT + over - size()
    const move = p => { left -= JSON.stringify(p).length + 1; moves++; w.event({ move: p }, true) }
    while (left > 200) move([-r() * 1e-100, -r() * 1e-100])
    while (left > 20) move([1, moves % 9])
    out.moves = moves; out.bytes = size()
    const effects = w.event(how)
    out.effects = effects.map(e => Object.keys(e)[0]); out.sent = effects.filter(e => e.send).map(e => Buffer.byteLength(JSON.stringify(e.send)))
    assert.equal(w.everMade.size, over > 0 ? 0 : 1)
    assert.equal(w.ink.saved(), over > 0)
    if (!how.quit) w.stroke()
    w.settle(); assert.equal(w.ink.drawn().length, (over > 0 ? 0 : 1) + (how.quit ? 0 : 1))
    write({ case: name, function: FUNCTION, input: { seed, steps: moves, bytes: out.bytes, last: how }, output: { ...out, differed: [] }, spec })
  } catch (e) {
    write({ case: name, function: FUNCTION, input: { seed, steps: moves, bytes: out.bytes, last: how }, output: { ...out, differed: [String(e.message).slice(0, 600)] }, spec })
    throw e.rule ? new Error(e.message.slice(0, 600)) : e
  }
})
long('A mark that would make a line longer than the limit is not sent', 200, false, { up: true })
long('A mark that makes a line just within the limit is sent', -200, false, { up: true })
long('The limit is in bytes, and an id may have characters of four', 200, true, { up: true })
long('A mark that is too long when the page quits is told too', 200, false, { quit: true })
