'use strict'
// A throwaway stand-in, to see that the suite passes on something and catches faults.
// SKAI_FAULT names one fault. SKAI_READING names other readings of the contract, with commas.
const F = f => process.env.SKAI_FAULT === f
const R = r => (process.env.SKAI_READING || '').split(',').includes(r)
const copy = v => JSON.parse(JSON.stringify(v))
const LIMIT = 4 * 1024 * 1024
const bytes = s => { let n = 0; for (const c of s) { const p = c.codePointAt(0); n += p < 128 ? 1 : p < 2048 ? 2 : p < 65536 ? 3 : 4 } return n }

module.exports = function Ink({ id }) {
  let session, actor, installed = null, live = null, over = false, looking = null
  let reqs = []                              // {id, entry, mark?, undo?: {req?, n?}, saved, sent, out, answer}
  const good = a => a && a.error === undefined && a.failed === undefined && a.unresolved === undefined && a.state !== null && a.state !== undefined
  const clean = a => good(a) && !(a.done && (a.done.lost !== undefined || a.done.refused !== undefined))
  const aside = r => !!(r.undo && r.undo.req && !r.answer && !r.entry.request.made && r.undo.req.answer && r.undo.req.answer.unresolved !== undefined)
  const pending = r => !r.gone && !(aside(r) && !F('aside-pending')) && (!r.answer || good(r.answer) && !installed.mine.includes(r.answer.act))
  const actOf = r => r.answer && good(r.answer) ? r.answer.act : null

  function marks(h) {
    const x = installed.handles[h]
    if (!x || !x.value) return []
    if (x.value.points) return [x.value]
    if (x.value.of && !R('group')) return x.parts.flatMap(marks)
    return []
  }
  function items() {
    if (!installed) return []
    const noPlace = new Set(), noReq = new Set(), out = []
    for (const u of reqs) {
      if (!u.undo || !pending(u) || F('undo-draws')) continue
      if (u.saved && !u.answer && !R('rec')) continue
      if (u.answer && !clean(u.answer) && !R('lost')) continue
      if (u.undo.req) noReq.add(u.undo.req)
      const n = u.undo.n !== undefined ? u.undo.n : actOf(u.undo.req)
      if (n !== null) { noPlace.add('#' + n); for (const r of reqs) if (actOf(r) === n) noReq.add(r) }
    }
    const placed = F('rank') ? installed.places.slice().sort((a, b) => a[0] < b[0] ? -1 : 1) : installed.places
    for (const [place, h] of placed) {
      if (noPlace.has(place)) continue
      const n = place[0] === '#' ? +place.slice(1) : null
      const own = !!installed.handles[h].value.points && (F('undo-anybody') || installed.mine.includes(n))
      for (const mark of marks(h)) out.push({ mark, n, own })
    }
    for (const r of reqs) if (r.mark && pending(r) && !noReq.has(r) && !(r.saved && !r.answer && !F('draws-saved')) && !(F('vanishes') && r.answer)) out.push({ mark: r.mark, req: r, own: true })
    return out
  }
  const drawn = () => copy([...items().map(i => i.mark), ...(live && !F('live-hidden') ? [live.mark] : [])]).map(m => ({ points: m.points, color: m.color, size: m.size }))
  const names = () => reqs.filter(r => (installed && pending(r) && (!R('no-saved-pending') || !r.saved || r.answer) && !(F('pending-answered') && r.answer) && !(F('pending-undos') && r.undo)) || (F('unresolved-pending') && r.answer && r.answer.unresolved !== undefined)).map(r => r.id)
  const scene = ev => ({ session, delivery: installed.delivery, state: installed.state, scene: F('scene-shared') ? { view: ev.view, brush: ev.brush } : copy({ view: ev.view, brush: ev.brush }), pending: names() })

  function on(ev) {
    const out = [], before = ev.move ? '' : JSON.stringify(drawn()), tell = t => { if (!F('silent')) out.push({ tell: t }) }
    const look = () => { looking = id(); out.push({ send: { id: looking, op: 'look', session, core: 'canvas', follow: true } }) }
    const keep = r => { if (!F('no-keep')) out.push({ keep: copy(r.entry) }) }
    const make = (shown, made, more) => {
      const s = F('scene-late') ? { ...shown, delivery: installed.delivery, state: installed.state } : F('pending-late') ? { ...shown, pending: names() } : shown
      const request = { id: id(), op: 'act', session: s.session, delivery: s.delivery, core: 'canvas', by: actor, scene: { value: { scene: s.scene, pending: s.pending }, parts: [s.state] }, ...(made ? { made } : {}) }
      if (made && made.value.points && (F('utf16') ? JSON.stringify(request).length : bytes(JSON.stringify(request))) + 1 > LIMIT && !F('no-limit')) { tell('This mark is too long to be saved.'); return }
      const r = { id: request.id, entry: { request }, ...more }
      if (r.undo && !made) r.entry = { undoes: r.undo.req.id, request }
      reqs.push(r); keep(r)
    }
    const number = u => { u.entry = { ...(R('undoes-stays') ? { undoes: u.entry.undoes } : {}), request: { ...u.entry.request, made: { value: { undo: actOf(u.undo.req) } } } } }
    const waiting = r => r.undo && !r.entry.request.made
    const pump = () => {
      if (!installed && !F('recover-early')) return
      let n = reqs.filter(r => r.out).length
      const list = F('new-first') ? [...reqs].sort((a, b) => !!a.saved - !!b.saved) : reqs
      for (const r of list) {
        if (r.sent || r.gone || r.answer) continue
        if (waiting(r)) {
          if (aside(r) && !F('aside-blocks')) continue
          if (F('overtakes')) continue
          break
        }
        if (n >= (F('33') ? 33 : 32)) break
        n++
        r.sent = r.out = true
        out.push({ send: copy(r.entry.request) })
        if (F('sends-twice')) out.push({ send: copy(r.entry.request) })
      }
    }
    const penUp = () => { if (!live) return; const l = live; live = null; make(l.shown, { value: l.mark, ...(R('parts') ? { parts: [] } : {}) }, { mark: l.mark }) }

    if (ev.line) {
      const l = ev.line
      if (l.ping !== undefined) { if (!F('no-pong')) out.push({ send: { op: 'pong', ping: l.ping } }) }
      else if (l.log !== undefined) { session = l.session; actor = l.actor; look() }
      else if (l.view !== undefined) {
        if (l.id === looking) looking = null
        if ((l.session === session || F('other-session')) && (!installed || l.view > installed.delivery || F('old-view'))) {
          const known = installed && !R('handles-anew') ? installed.handles : {}
          const there = l.places.every(p => p[1] === null || p[1] in l.handles || p[1] in known)
          if ((l.base === null || installed && l.base === installed.delivery || F('any-base')) && (there || F('any-handle') && l.places.every(p => p[1] in l.handles || (p[1] = null, true)))) {
            const places = new Map((l.base === null && !F('full-merges') || !installed ? [] : installed.places).map(p => [p[0], p]))
            for (const p of l.places) if (p[1] === null) places.delete(p[0]); else places.set(p[0], p)
            installed = { delivery: l.view, state: l.state, places: [...places.values()].sort((a, b) => F('appends') ? 0 : a[2] - b[2]), mine: F('mine-grows') && l.base !== null ? [...installed.mine, ...l.mine.filter(n => !installed.mine.some(m => m > n))] : l.base === null || F('mine-replaced') ? l.mine : [...installed ? installed.mine : [], ...l.mine], handles: { ...(installed ? installed.handles : {}), ...l.handles } }
            if (!F('no-installed')) out.push({ send: { op: 'installed', session, view: l.view } })
          } else if (F('says-installed')) { out.push({ send: { op: 'installed', session, view: l.view } }) } else if ((!looking || R('look-each')) && !F('no-relook')) look()
        }
      } else if (l.id === looking && l.error !== undefined) { looking = null; if (l.error === 'busy' && !F('look-busy')) look(); else tell(l.error) }
      else {
        const r = F('answers-in-order') ? reqs.find(r => r.out) : reqs.find(r => r.id === l.id && r.sent && (r.out || F('old-answer')))
        if (r) {
          r.out = false
          if (l.error === 'busy' && !F('busy-fails')) { r.sent = false; if (F('old-answer')) r.answer = undefined; if (F('busy-lost')) r.sent = true; if (F('busy-new-id')) { r.id = id(); r.entry.request.id = r.id; keep(r) } }
          else {
            r.answer = l
            if (!clean(l) && !(F('quiet-lost') && l.done) && !(F('quiet-unresolved') && l.unresolved !== undefined)) tell('Not saved: ' + (l.error || l.failed || (l.done && (l.done.refused || l.done.lost)) || 'nobody knows whether it was done'))
            if (F('failed-stays') && l.failed) r.answer = { ...l, act: -1, failed: undefined, state: 'x' }
            const over = []
            for (const u of reqs) if (u.undo && u.undo.req === r && waiting(u) && !u.gone) {
              if (good(l)) { number(u); if (!F('late-number')) keep(u) }
              else if (l.unresolved !== undefined) { if (F('aside-dropped')) { u.gone = true; over.push(u.id); tell('The undo was dropped.') } }
              else if (!F('undo-of-failed')) { u.gone = true; over.push(u.id); tell('What was to be undone was not saved.') } 
              else { u.entry.request.made = { value: { undo: l.act || 0 } }; keep(u) }
            }
            if (F('fail-takes-later') && !good(l)) for (const q of reqs.slice(reqs.indexOf(r) + 1)) if (q.mark) { q.gone = true }
            if (l.unresolved === undefined && !F('no-drop') || F('drops-unresolved')) out.push({ drop: r.id })
            for (const i of over) out.push({ drop: i })
          }
        }
      }
      if (installed) pump()
    } else if (ev.recover) {
      for (const e of ev.recover) {
        const q = copy(e.request), m = q.made && q.made.value
        const r = { id: q.id, entry: { ...(e.undoes && !m ? { undoes: e.undoes } : {}), request: q }, saved: true }
        if (m && m.points) r.mark = m
        else if (m) r.undo = { n: m.undo }
        else r.undo = { req: reqs.find(x => x.id === e.undoes) }
        if (F('recover-new-id')) { r.id = id(); q.id = r.id; keep(r); out.push({ drop: e.request.id }) }
        if (F('recover-session')) q.session = session
        reqs.push(r)
        if (R('keep-again')) keep(r)
      }
      if (F('recover-early')) pump()
    } else if (ev.down) {
      if (installed && !over && !live) live = { mark: { points: [[...ev.down], [ev.down[0] + (F('dot') ? .2 : .1), ev.down[1]]], color: ev.brush.color, size: ev.brush.size }, shown: scene(ev) }
    } else if (ev.move) { if (live) live.mark.points.push([...ev.move]) }
    else if (ev.up) { penUp(); pump() }
    else if (ev.cancel) { if (F('cancel-makes')) { penUp(); pump() } live = null }
    else if (ev.quit) { if (F('quit-drops')) live = null; penUp(); if (!F('draws-after-quit')) over = true; pump() }
    else if (ev.undo && installed && !over) {
      const t = items().filter(i => i.own).pop()
      if (t) {
        const s = scene(ev), r = F('undo-first') ? items().filter(i => i.own)[0].req || t.req : t.req
        if (r && actOf(r) === null) make(s, null, { undo: { req: r } })
        else make(s, { value: { undo: r ? actOf(r) : t.n } }, { undo: { n: r ? actOf(r) : t.n } })
        pump()
      }
    }
    if (F('keep-late')) out.sort((a, b) => !!a.keep - !!b.keep)
    if ((ev.move ? live : JSON.stringify(drawn()) !== before) && !(F('no-paint') && ev.line)) out.push({ paint: true })
    // what is finished and shown is forgotten
    if (installed) {
      const needed = new Set(reqs.filter(u => u.undo && u.undo.req && pending(u)).map(u => u.undo.req))
      reqs = reqs.filter(r => needed.has(r) || pending(r) || aside(r) || (r.answer && r.answer.unresolved !== undefined))
    }
    return out
  }
  const put = r => aside(r) || !!(r.answer && r.answer.unresolved !== undefined)
  const saved = () => F('saved-sent') ? reqs.every(r => r.gone || r.sent) : F('saved-waiting') ? reqs.every(r => r.gone || r.answer || waitingAny(r)) : reqs.every(r => r.gone || (F('saved-aside') ? !put(r) && r.answer : F('saved-aside-undo') ? r.answer : aside(r) || r.answer))
  const count = () => reqs.filter(r => put(r) && !(F('aside-no-undos') && aside(r)) && !(F('aside-new-only') && r.saved) && !(F('aside-shown') && r.answer && installed.mine.includes(r.answer.act))).length
  const waitingAny = r => r.undo && !r.entry.request.made
  const last = () => {
    if (!installed || (over && R('last-quits'))) return F('last-null') ? null : undefined
    if (live && F('last-live')) return copy(live.mark)
    const t = F('last-pending') ? items().filter(i => i.req).pop() : F('last-anybody') ? items().pop() : items().filter(i => i.own).pop()
    return t ? copy(t.mark) : F('last-null') ? null : undefined
  }
  return { on, drawn, saved, last, aside: count }
}
