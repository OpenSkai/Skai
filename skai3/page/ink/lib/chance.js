'use strict'
// Long random runs. The seed says everything; the paper is compared after every event.
const { World, write, differs, FUNCTION } = require('./world')
const { random, clone } = require('./base')

// slow: how often an act waits for a command, so that later ones are answered first.  people, wrong, bent, ends: how often
// somebody else acts, an answer is no success,
// a line is old, foreign or bent on its way, and the supervisor or the page's process ends.
function chance({ name, spec, seed, steps, slow = 0, people = 0, wrong = 0, bent = 0, ends = 0 }) {
  const input = { seed, steps, slow, people, wrong, bent, ends }
  let w = null, step = 0
  try {
    const r = random(seed), say = random(seed ^ 0x5bd1e995)
    const plan = (o, seen) => {
      if (o.op === 'act' && say() < slow) return say.of(['slow', 'slow', 'slow', 'slow failed', 'slow refused'])
      if (say() >= wrong || seen > 5) return 'ok'
      return o.op === 'look' ? 'busy' : say.of(['busy', 'busy', 'error', 'failed', 'refused', 'unresolved'])
    }
    w = new World({ plan, actor: seed % 3 ? 'human' : 'Zoë 𝄞' })
    const human = w.sup.actor
    let speed = .5, before = null
    const all = () => { while (w.sup.running().length) w.end(r.of(w.sup.running())); w.takeAll(); if (w.sup.running().length) all() }
    const quiet = () => { do { all(); w.settle(false) } while (w.sup.running().length); w.page.quiet(); w.whole() }
    const somebody = () => {
      const x = r(), marks = w.sup.paper(w.sup.now).filter(p => p.place[0] === '#')
      const by = r() < .15 ? human : 'ai'
      const two = () => [...new Set([r.of(marks), r.of(marks)])]
      if (x < .4 || !marks.length) {
        const equal = r() < .3, who = r() < .3 ? human : 'ai'
        w.other(who, { points: equal ? [[1, 1], [1.1, 1]] : [[r() * 1e3, r()], [r(), -r() * 1e-7]], color: equal ? '#123456' : '#00ff7f', size: equal ? 2 : r() * 9 + .1 })
      } else if (x < .65) { const l = two(), stale = r() < .1; w.other(by, { erase: l.map(p => p.place) }, l.map(p => stale ? w.sup.states[0].name : p.h)) }
      else if (x < .75) { const l = two(); w.other('ai', { combine: l.map(p => p.place), as: { letter: 'h' } }, l.map(p => p.h)) }
      else {
        const acts = [...w.sup.acts].filter(([, a]) => a.by === by).slice(-6)
        if (acts.length) w.other(by, { undo: r.of(acts)[0] })
      }
    }
    const arrive = () => {
      if (!w.ready()) return
      const l = w.down[0]
      if (l.view === undefined || l.base === null || r() >= bent) return w.deliver()
      const t = clone(l), own = t.places.filter(p => p[1])
      w.down.shift()
      if (own.length && r() < .6) delete t.handles[r.of(own)[1]]
      else t.base += r() < .5 ? 1 : -1
      w.event({ line: t })
    }
    const nuisance = () => {
      const x = r(), old = w.lines.filter(l => l.error !== 'busy')
      if (x < .3) return w.event({ line: { ping: r.int(1e6) } })
      if (x < .8) { if (old.length) w.event({ line: clone(r.of(old)) }); return }
      const v = old.filter(l => l.view !== undefined).pop()
      if (v) w.event({ line: { ...clone(v), session: before || 's0', view: v.view + 1e6, base: r() < .5 ? null : v.view, places: [], mine: [] } })
    }
    const end = () => {
      for (let j = r.int(w.up.length + 1); j > 0; j--) w.take()
      if (r() < .3) { w.event({ quit: true }); if (r() < .5) w.pen(); if (r() < .5) w.undo(); if (r() < .5) arrive() }
      before = w.page.session
      w.restart(r() < .5)
    }
    const person = () => {
      const y = r()
      if (w.page.live) {
        if (y < .4) w.event({ move: [r() * 500, r() * 500] })
        else if (y < .85) w.event({ up: true })
        else if (y < .92) w.event({ cancel: true })
        else w.undo()
      } else if (y < .62) {
        if (r() < .15) w.event({ down: [1, 1], view: { x: 0, y: 0, scale: 1, width: 1, height: 1 }, brush: { color: '#123456', size: 2 } })
        else w.pen(r() * 1e3, r())
      } else if (y < .97) w.undo()
      else w.event(r() < .5 ? { up: true } : { move: [1, 2] })
    }
    for (step = 0; step < steps; step++) {
      if (step % 40 === 0) speed = r.of([.08, .3, .5, .8])
      if (r() < slow / 2 && w.sup.running().length) w.end(r.of(w.sup.running()))
      else if (r() < speed) arrive()
      else if (r() < people) somebody()
      else if (r() < bent) nuisance()
      else if (r() < ends) end()
      else person()
      if (step % 90 === 89) quiet()
    }
    if (w.page.live) w.event({ up: true })
    quiet()
    for (let i = 0; i < 3; i++) { w.restart(i % 2 === 0); quiet() }      // what is still unresolved is asked for again
    write({ case: name, function: FUNCTION, input, output: { steps, events: w.events, lives: w.lives, requests: w.everMade.size, mostUnanswered: w.page.mostFlying, differed: [] }, spec })
    return w
  } catch (e) {
    differs(name, spec, { ...input, step }, w, e)
    e.message += '\n  seed ' + seed + ', step ' + step
    throw e
  }
}
module.exports = { chance }
