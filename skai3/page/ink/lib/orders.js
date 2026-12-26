'use strict'
// Goes through all orders. `play(choose, use)` is run again and again; choose(n) gives each number below n in turn.
// Every run is made from the start, so an order that differs can be shown whole.
const { World, write, differs, FUNCTION } = require('./world')

function every(name, spec, input, play, most = 5e5) {
  const at = [], of = []
  let runs = 0, events = 0, world = null
  for (;;) {
    let i = 0
    const choose = n => { if (n <= 1) return 0; if (i === at.length) { at.push(0); of.push(n) } return at[i++] }
    world = null
    try { play(choose, w => (world = w)) } catch (e) {
      differs(name, spec, { ...input, order: at.slice(0, i) }, world, e)
      e.message += '\n  order ' + runs + ': ' + at.slice(0, i).join(' ')
      throw e
    }
    runs++; events += world.events
    at.length = of.length = i
    while (at.length && at[at.length - 1] + 1 === of[of.length - 1]) { at.pop(); of.pop() }
    if (!at.length) break
    at[at.length - 1]++
    if (runs > most) throw new Error('more orders than ' + most)
  }
  write({ case: name, function: FUNCTION, input, output: { orders: runs, events, differed: [] }, spec })
  return runs
}

// The words of a script. d down, m move, u up, c cancel, z undo, q quit
function gesture(w, g) {
  if (g === 'd') w.pen()
  else if (g === 'm') w.event({ move: [w.k + .25, w.k * 2] })
  else if (g === 'u') w.event({ up: true })
  else if (g === 'c') w.event({ cancel: true })
  else if (g === 'z') w.undo()
  else if (g === 'q') w.event({ quit: true })
  else throw new Error(g)
}
// What somebody else does. A draws, E erases the human's newest mark, B erases and takes that back, C combines the newest two,
// H is the human on another connection
function others(w, a) {
  const mine = w.placesOf()
  if (a === 'A') w.other('ai', { points: [[w.sup.n, 1], [2, 3]], color: '#0000ff', size: 2 })
  else if (a === 'H') w.other(w.sup.actor, { points: [[w.sup.n, 9], [9, 9]], color: '#00ff00', size: 3 })
  else if (!mine.length) return
  else if (a === 'E' || a === 'B') {
    const p = mine[mine.length - 1], r = w.other('ai', { erase: [p.place] }, [p.h])
    if (a === 'B') w.other('ai', { undo: r.act })
  } else if (a === 'C') { const l = mine.slice(-2); w.other('ai', { combine: l.map(p => p.place), as: 'word' }, l.map(p => p.h)) }
  else throw new Error(a)
}

// All orders of: the person's gestures, somebody else's acts, lines that arrive, and up to `kills` ends.
// The supervisor reads the page's lines in the order they were sent, so what it says follows from how many it has read
// when somebody else acts, when a command ends, and when it stops. Reading later is the same as arriving later. That is all there is to choose.
function orders({ name, spec, pen, ai = '', kills = 0, crash = false, plan, most }) {
  const input = { pen, others: ai, kills, crash, plan: plan ? plan.name : 'ok' }
  return every(name, spec, input, (choose, use) => {
    const w = use(new World({ plan: plan && plan() }))
    let p = 0, a = 0, k = 0
    for (;;) {
      const can = []
      const asked = a < ai.length || k < kills || !!plan && /slow/.test(plan.name)          // else nobody asks how much the supervisor has read
      const here = asked ? w.down.length + w.up.length > 0 : w.ready()
      if (here) can.push(() => w.next())
      for (const id of w.sup.running()) for (let j = 0; j <= w.up.length; j++) can.push(() => { while (j-- > 0) w.take(); w.end(id) })
      if (p < pen.length) can.push(() => gesture(w, pen[p++]))
      if (a < ai.length) for (let j = 0; j <= w.up.length; j++) can.push(() => { while (j-- > 0) w.take(); others(w, ai[a++]) })
      if (k < kills) for (let j = 0; j <= w.up.length; j++) for (const c of crash && w.page.live ? [false, true] : [crash]) can.push(() => {
        k++
        while (j-- > 0) w.take()
        w.restart(c)
      })
      if (!can.length) break
      can[choose(can.length)]()
    }
    w.page.quiet(); w.whole()
  }, most)
}
module.exports = { every, orders, gesture, others }
