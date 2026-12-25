'use strict'
// The second, slow version of what a page has to show, keep and send. It works everything out again after every
// event, from what was made, what was answered, and the states in the supervisor's log (never from a patch).
// Where STUDIO.md can be read two ways it follows every reading, and drops one when the page contradicts it.
const { Differs, same, clone, LIMIT } = require('./base')
const need = (ok, rule, expected, got) => { if (!ok) throw new Differs(rule, expected, got) }

// group  0 a combination is drawn as the marks in it, 1 as nothing
// rec    0 a recovered undo takes nothing away while unanswered, 1 it does by the number it knows, 2 also by the one the log knows
// lost   0 an undo that lost takes nothing away from its answer on, 1 from the view that has its act on
const PAPER = []
for (const group of [0, 1]) for (const rec of [0, 1, 2]) for (const lost of [0, 1]) PAPER.push({ group, rec, lost })
// in a scene's `pending`:  rec 1 names recovered requests without an answer
const PENDING = [{ rec: 1 }, { rec: 0 }]
// last: after a quit, 0 the mark that an undo took away before, 1 undefined
const readings = () => ({ paper: PAPER.slice(), pending: PENDING.slice(), last: [0, 1] })

const landed = a => !!a && a.error === undefined && a.failed === undefined && a.unresolved === undefined && a.state !== null
const won = a => landed(a) && !(a.done && (a.done.lost !== undefined || a.done.refused !== undefined))

class Paper {
  constructor(sup, open = readings()) {
    this.sup = sup; this.open = open
    this.session = null; this.actor = null
    this.inst = null                       // {delivery, state (index), mine: Set}
    this.reqs = []; this.byId = new Map(); this.kept = new Map()
    this.live = null; this.over = false
    this.looks = new Set(); this.known = new Set(); this.ids = new Set()
    this.flying = 0; this.mostFlying = 0; this.was = []
  }

  // ---- what is so, by the rules
  pend(r) { return !r.dropped && !this.aside(r) && (!r.answer || (landed(r.answer) && !(this.inst && this.inst.mine.has(r.answer.act)))) }
  number(r) { return r.answer && r.answer.act !== undefined ? r.answer.act : null }
  truth(r) { const e = this.sup.byId.get(r.id); return e && this.inst && this.inst.mine.has(e.n) ? e.n : null }
  marksIn(h, v) {
    const x = this.sup.handles.get(h)
    if (x.value && x.value.points) return [x.value]
    if (x.value && x.value.of && !v.group) return x.parts.flatMap(p => this.marksIn(p, v))
    return []
  }
  scene(v) {                                // the paper without the live mark: [{mark, mine, place?, req?}]
    if (!this.inst) return []
    const hidePlace = new Set(), hideReq = new Set(), out = []
    const shown = this.sup.paper(this.inst.state)
    for (const u of this.reqs) {
      if (!u.undo || !this.pend(u)) continue
      if (!u.answer && u.recovered && !v.rec) continue
      if (u.answer && !won(u.answer) && !v.lost) continue
      const r = u.waitsFor && this.byId.get(u.waitsFor)
      if (r) {
        hideReq.add(r)
        if (this.number(r) !== null) hidePlace.add('#' + this.number(r))
        else if (this.truth(r) !== null && v.rec === 2) hidePlace.add('#' + this.truth(r))
      }
      if (u.n !== null) {
        hidePlace.add('#' + u.n)
        for (const q of this.reqs) if (this.number(q) === u.n) hideReq.add(q)
      }
    }
    for (const p of shown) {
      if (hidePlace.has(p.place)) continue
      const n = /^#\d+$/.test(p.place) ? +p.place.slice(1) : null
      const plain = !!this.sup.handles.get(p.h).value.points
      for (const mark of this.marksIn(p.h, v)) out.push({ mark, place: n, mine: plain && n !== null && this.inst.mine.has(n) })
    }
    for (const r of this.reqs) {
      if (r.undo || !this.pend(r) || hideReq.has(r) || (r.recovered && !r.answer)) continue
      out.push({ mark: r.mark, req: r, mine: true })
    }
    return out
  }
  papers() {                                // each reading that makes a difference now, once → {items, all it stands for}
    const group = !!this.inst && this.sup.paper(this.inst.state).some(p => this.sup.handles.get(p.h).value.of)
    const rec = this.reqs.some(r => r.undo && r.recovered && !r.answer && this.pend(r))
    const lost = this.reqs.some(r => r.undo && landed(r.answer) && !won(r.answer) && this.pend(r))
    const m = new Map()
    for (const v of this.open.paper) {
      const w = { group: group ? v.group : 0, rec: rec ? v.rec : 0, lost: lost ? v.lost : 0 }
      const k = [w.group, w.rec, w.lost].join('')
      if (!m.has(k)) m.set(k, { v: w, items: this.scene(w), all: [] })
      m.get(k).all.push(v)
    }
    return [...m.values()]
  }
  paper(p) { return [...p.items.map(i => i.mark), ...(this.live ? [this.live.mark] : [])] }
  pendingIds(p) {
    return this.reqs.filter(r => this.pend(r) && (p.rec || !r.recovered || r.answer)).map(r => r.id)
  }
  aside(r) {                                // an undo that is put aside with the `unresolved` one it waits for
    if (!r.undo || !r.waitsFor || r.dropped || r.answer || r.n !== null) return false
    const t = this.byId.get(r.waitsFor)
    return !!(t && t.answer && t.answer.unresolved !== undefined)
  }
  current(r) {                              // the entry as it has to be now
    if (!r.waitsFor) return { request: r.request }
    return r.n === null ? { undoes: r.waitsFor, request: r.request } : { request: { ...r.request, made: { value: { undo: r.n } } } }
  }
  isCurrent(r, e) {
    const c = this.current(r)
    if (Object.keys(e).some(x => x !== 'request' && x !== 'undoes')) return false
    if (c.undoes ? e.undoes !== c.undoes : e.undoes !== undefined && e.undoes !== (r.waitsFor || r.waited)) return false
    return this.sameRequest(c.request, e.request)
  }
  sameRequest(a, b) {                       // `parts` of what was made may be left out if there are none
    const f = o => o && o.made && Array.isArray(o.made.parts) && !o.made.parts.length ? { ...o, made: { value: o.made.value } } : o
    return same(f(a), f(b))
  }

  // ---- one event, and all that came of it
  step(ev, effects, ids, drawn, saved, last, aside) {
    need(Array.isArray(effects), 'on(event) → [effects]', 'a list', effects)
    ids.forEach(i => this.ids.add(i))
    const x = { sends: [], tells: 0, paint: false, made: null, makes: null, undo: null, wantInstalled: null, mayInstall: null, wantLook: false, wantPong: null, mustTell: null, noTell: false }
    this.happen(ev, x)
    x.last = last
    for (const e of effects) this.effect(e, x)
    this.after(ev, x)
    this.compare(x, drawn, saved, aside)
  }
  happen(ev, x) {
    if (ev.line) this.line(ev.line, x)
    else if (ev.recover) {
      for (const e of ev.recover) {
        const q = e.request, made = q.made && q.made.value, undo = !made || made.undo !== undefined
        this.add({ id: q.id, undo, waitsFor: made ? null : e.undoes, waited: e.undoes, n: made && undo ? made.undo : null, mark: undo ? null : made, request: clone(q), recovered: true })
        this.kept.set(q.id, clone(e))
      }
    } else if (ev.down) {
      if (this.inst && !this.over && !this.live) this.live = {
        mark: { points: [[ev.down[0], ev.down[1]], [ev.down[0] + .1, ev.down[1]]], color: ev.brush.color, size: ev.brush.size },
        shown: this.shot(ev) }
    } else if (ev.move) {
      if (this.live) this.live.mark.points.push([...ev.move])
    } else if (ev.cancel) this.live = null
    else if (ev.up || ev.quit) {
      if (this.live) {
        const m = { ...this.live, undo: false }, id = this.sample || [...this.ids].pop() || 'r1'
        const size = 1 + Buffer.byteLength(JSON.stringify(this.expected(m, id, this.open.pending[0], { value: m.mark })))
        if (size > LIMIT) x.mustTell = 'A mark that would make a line longer than the limit is not sent: the page says so'
        else x.makes = m
        this.live = null
      }
      if (ev.quit) this.over = true
    } else if (ev.undo && this.inst && !this.over) {
      x.undo = this.papers().map(p => ({ p, t: p.items.filter(i => i.mine).pop() }))
      x.makes = { undo: true, shown: this.shot(ev) }
    }
  }
  shot(ev) {
    return { session: this.session, delivery: this.inst.delivery, state: this.sup.states[this.inst.state].name, scene: { view: clone(ev.view), brush: clone(ev.brush) },
      pending: new Map(this.open.pending.map(p => [p, this.pendingIds(p)])) }
  }
  expected(m, id, p, made) {
    const s = m.shown
    return { id, op: 'act', session: s.session, delivery: s.delivery, core: 'canvas', by: this.actor, scene: { value: { scene: s.scene, pending: s.pending.get(p) }, parts: [s.state] }, ...(made ? { made } : {}) }
  }
  add(o) {
    const r = { dropped: false, answer: null, flying: false, sent: false, mustDrop: false, ...o }
    this.reqs.push(r); this.byId.set(r.id, r)
    return r
  }

  line(l, x) {
    if (l.ping !== undefined) { x.wantPong = l.ping; return }
    if (l.log !== undefined) { this.session = l.session; this.actor = l.actor; x.wantLook = true; return }
    if (l.view !== undefined) {
      if (l.id !== undefined) this.looks.delete(l.id)
      if (l.session !== this.session || (this.inst && l.view <= this.inst.delivery)) return
      const missing = l.places.filter(p => p[1] && !(p[1] in l.handles)).map(p => p[1])
      if ((l.base !== null && !(this.inst && l.base === this.inst.delivery)) || missing.some(h => !this.known.has(h))) { x.wantLook = true; return }
      if (missing.length) { x.mayInstall = l; return }      // the page had it from an earlier view: both are accepted
      this.install(l); x.wantInstalled = l.view
      return
    }
    if (this.looks.has(l.id)) { this.looks.delete(l.id); return }
    const r = this.byId.get(l.id)
    if (!r || r.answer || r.dropped || !r.flying) return    // an old one
    r.flying = false; this.flying--
    if (l.error === 'busy') { x.noTell = true; return }
    r.answer = l
    if (won(l)) x.noTell = true
    else x.mustTell = 'An answer other than success is told to the person'
    if (r.undo) return
    for (const u of this.reqs) if (u.undo && u.waitsFor === r.id && !u.dropped && u.n === null) {
      if (landed(l)) u.n = l.act
      else if (l.unresolved === undefined) u.mustDrop = true
    }
  }
  install(l) {
    for (const r of this.reqs) if (!r.recovered && r.flying && this.sup.byId.has(r.id) && this.sup.mine(this.sup.views.get(l.view).state).includes(this.sup.byId.get(r.id).n)) throw new Error('the suite is wrong: a view came before the answer to ' + r.id)
    const v = this.sup.views.get(l.view)
    this.inst = { delivery: l.view, state: v.state, mine: new Set(this.sup.mine(v.state)) }
    Object.keys(l.handles).forEach(h => this.known.add(h))
  }

  effect(e, x) {
    const k = e && typeof e === 'object' ? Object.keys(e) : []
    need(k.length === 1 && ['send', 'keep', 'drop', 'tell', 'paint'].includes(k[0]), 'an effect is one of send, keep, drop, tell, paint', 'one of them', e)
    if (k[0] === 'tell') { need(typeof e.tell === 'string' && e.tell.trim() !== '', 'tell: the person has to know', 'a text', e); x.tells++ }
    else if (k[0] === 'paint') { need(e.paint === true, '{"paint": true}', true, e.paint); x.paint = true }
    else if (k[0] === 'drop') this.drop(e.drop)
    else if (k[0] === 'keep') this.keep(e.keep, x)
    else this.send(e.send, x)
  }
  drop(id) {
    const r = this.byId.get(id)
    if (!r || !this.kept.has(id)) return
    need((r.answer && r.answer.unresolved === undefined) || r.mustDrop, 'drop comes when an answer that is not `unresolved` or `busy` arrives, since from then on the log has it, or nobody will', 'still kept', { drop: id })
    if (!r.answer) r.dropped = true
    this.kept.delete(id)
  }
  keep(entry, x) {
    const q = entry && entry.request
    need(q && typeof q.id === 'string', 'keep: an entry of the recovery file', '{undoes?, request}', entry)
    const r = this.byId.get(q.id)
    if (!r) return this.fresh(entry, x)
    need(!r.dropped && !(r.answer && r.answer.unresolved === undefined), 'a request that is finished with is not kept again', null, entry)
    need(this.isCurrent(r, entry) || (r.waitsFor && r.n !== null && same(entry, { undoes: r.waitsFor, request: r.request })), 'It is not touched again, whatever arrives, and however often the act is sent', this.current(r), entry)
    this.kept.set(q.id, clone(entry))
  }
  fresh(entry, x) {
    const q = entry.request, m = x.makes
    need(m && !x.made, 'a request is made by pen up, an undo or quitting with a live mark, and by nothing else', null, entry)
    need(this.ids.has(q.id) && q.id !== '' && !this.looks.has(q.id), 'Pen up makes the request, with a new id', 'an id from id()', q.id)
    let made, waitsFor = null, n = null
    if (m.undo) {
      const fits = t => {
        if (!t) return false
        const number = q.made && q.made.value ? q.made.value.undo : undefined
        const byNumber = t.req ? this.number(t.req) : t.place
        const byName = t.req && this.number(t.req) === null ? t.req.id : null
        return number !== undefined ? number === byNumber && entry.undoes === undefined : byName !== null && entry.undoes === byName
      }
      const ok = x.undo.filter(u => fits(u.t))
      need(ok.length, 'Undo is about the last mark on the paper that is this actor\'s. If its act has no number yet, the undo says in `undoes` which request it waits for',
        x.undo.map(u => !u.t ? 'no undo' : u.t.req && this.number(u.t.req) === null ? { undoes: u.t.req.id } : { undo: u.t.req ? this.number(u.t.req) : u.t.place }), entry)
      this.open.paper = ok.flatMap(u => u.p.all)
      if (q.made) { n = q.made.value.undo; made = { value: { undo: n } } } else waitsFor = entry.undoes
    } else {
      need(entry.undoes === undefined, 'a mark undoes nothing', undefined, entry.undoes)
      made = { value: m.mark }
    }
    const ok = this.open.pending.filter(p => this.sameRequest(this.expected(m, q.id, p, made), q))
    need(ok.length, 'What an act says its actor was looking at is what the page showed when the gesture began, and what it made is the gesture',
      this.expected(m, q.id, this.open.pending[0], made), q)
    this.open.pending = ok
    x.made = this.add({ id: q.id, undo: !!m.undo, waitsFor, n, mark: m.undo ? null : m.mark, request: clone(q), recovered: false })
    this.kept.set(q.id, clone(entry))
  }
  send(o, x) {
    need(o && typeof o === 'object', 'send: an object', '{}', o)
    x.sends.push(o)
    if (o.op === 'look') {
      const { id, ...rest } = o, want = { op: 'look', session: this.session, core: 'canvas', follow: true }
      need(typeof id === 'string' && id !== '' && [...id].length <= 200 && !this.byId.has(id) && !this.looks.has(id), 'a look has an id of its own', 'a new id', id)
      need(same(rest, want), 'A page asks to follow `canvas`', want, rest)
      this.looks.add(id)
    }
    if (o.op !== 'act') return
    const r = this.byId.get(o.id)
    need(r && (this.kept.has(o.id) || r.answer), 'keep comes before the `send` of it', 'kept before', o)
    need(!r.dropped && !r.answer, 'a request that has its answer is not sent again', null, o)
    need(!r.flying, 'a request is sent again only when it was `busy`', null, o)
    need(this.inst, 'On start, after the first view, the requests in the file are sent', 'a view first', o)
    const c = this.current(r)
    need(!c.undoes, 'If its act has no number yet, the undo waits for it', { waitsFor: c.undoes }, o)
    need(this.sameRequest(c.request, o), r.recovered ? 'the requests in the file are sent in order, exactly as they are' : 'It is not touched again, whatever arrives, and however often the act is sent', c.request, o)
    need(this.isCurrent(r, this.kept.get(o.id)), 'The file is replaced before an undo that got its number is sent', c, this.kept.get(o.id))
    if (!r.sent) {
      const before = this.reqs.slice(0, this.reqs.indexOf(r)).find(q => !q.sent && !q.dropped && !q.mustDrop && !this.aside(q))
      need(!before, 'Requests are sent in the order they were made. What was made after an undo that waits, waits behind it', before && before.id, o.id)
    }
    r.sent = true; r.flying = true; this.flying++
    this.mostFlying = Math.max(this.mostFlying, this.flying)
    need(this.flying <= 32, 'At most 32 are sent and unanswered', 32, this.flying)
  }

  after(ev, x) {
    const ops = op => x.sends.filter(s => s.op === op)
    if (x.makes && !x.made) {
      if (x.undo) {
        const ok = x.undo.filter(u => !u.t)
        need(ok.length, 'Undo is about the last mark on the paper that is this actor\'s', x.undo.map(u => !u.t ? 'no undo' : u.t.req ? u.t.req.id : u.t.place), 'no request')
        this.open.paper = ok.flatMap(u => u.p.all)
      } else need(false, ev.quit ? 'On quit a mark being drawn ends as if the pen went up' : 'Pen up makes the request', 'a request', x.sends)
    }
    const inst = ops('installed'), pong = ops('pong')
    if (x.mayInstall) { if (inst.length) { x.wantInstalled = x.mayInstall.view; this.install(x.mayInstall) } else x.wantLook = true }
    if (x.wantInstalled !== null) need(inst.length === 1 && same(inst[0], { op: 'installed', session: this.session, view: x.wantInstalled }), 'Otherwise it is applied. Then `installed` is sent', x.wantInstalled, inst)
    else need(!inst.length, 'A view that is not applied is not said to be installed', [], inst)
    need(x.wantPong === null ? !pong.length : pong.length === 1 && same(pong[0], { op: 'pong', ping: x.wantPong }), 'a ping, which its page answers', x.wantPong, pong)
    if (x.wantLook) need(this.looks.size > 0, ev.line.log ? 'A page asks to follow `canvas` when it is greeted' : 'If not, it is not applied, and the page asks for a full look', 'a look', x.sends)
    need(x.sends.length === inst.length + pong.length + ops('look').length + ops('act').length, 'only what the supervisor knows is sent', 'look, installed, act, pong', x.sends)
    if (x.mustTell) need(x.tells > 0, x.mustTell, 'a tell', 'none')
    if (x.noTell) need(!x.tells, 'tell: the person has to know. Nothing went wrong here', 'none', x.tells)
    const want = this.reqs.filter(r => !r.dropped && !r.mustDrop && !(r.answer && r.answer.unresolved === undefined))
    need(want.length === this.kept.size && want.every(r => this.kept.has(r.id)), 'Studio keeps a copy of every request that has no answer, waiting undos too, and forgets what is finished with', want.map(r => r.id), [...this.kept.keys()])
    for (const r of want) need(this.isCurrent(r, this.kept.get(r.id)), 'So the page can die and nothing is lost: an undo whose request is finished with is kept with its number', this.current(r), this.kept.get(r.id))
  }
  compare(x, drawn, saved, aside) {
    if (drawn === undefined) this.was = null
    else {
      const all = this.papers(), ok = all.filter(p => same(this.paper(p), drawn))
      need(ok.length, 'What is drawn is `installed`, then the marks of `pending` in order, less what undos in `pending` take away, then `live`', this.paper(all[0]), drawn)
      const fits = ok.filter(p => this.over && this.open.last.includes(1) && x.last === undefined || (!this.over || this.open.last.includes(0)) && this.isLast(p, x.last))
      need(fits.length, 'last() → the mark that an undo would take away, or undefined', ok.map(p => { const t = p.items.filter(i => i.mine).pop(); return t ? t.mark : 'undefined' }), x.last === undefined ? 'undefined' : x.last)
      if (this.over && ok.every(p => p.items.some(i => i.mine))) this.open.last = [x.last === undefined ? 1 : 0]
      this.open.paper = fits.flatMap(p => p.all)
      need(x.paint || this.was === null || same(drawn, this.was), 'paint: `drawn()` may be different now', 'paint', 'none')
      this.was = drawn
    }
    need(this.isSaved() === saved, 'saved() → true if every request in `pending` has its answer', this.isSaved(), saved)
    need(this.putAside() === aside, 'aside() → how many requests were put aside, the undos that waited for them included', this.putAside(), aside)
  }
  isSaved() { return this.reqs.every(r => !this.pend(r) || !!r.answer) }
  putAside() { return this.reqs.filter(r => this.aside(r) || (r.answer && r.answer.unresolved !== undefined)).length }
  isLast(p, last) {                         // the mark an undo would take away: of this paper, without the live one
    const t = p.items.filter(i => i.mine).pop()
    return t ? !!last && ['points', 'color', 'size'].every(k => same(last[k], t.mark[k])) : last === undefined
  }

  // nothing is on its way any more
  quiet() {
    need(this.inst, 'A page asks to follow `canvas`, and gets a view', 'a view', null)
    need(this.inst.state === this.sup.now, 'The page has what a full look has, once nothing is on its way', this.sup.now, this.inst.state)
    for (const r of this.reqs) {
      if (this.aside(r)) continue             // and nothing waits behind it
      need(r.dropped || r.answer, 'every request is sent, and again if it was `busy`, until it has its answer', 'answered', r.request)
      need(!this.pend(r) || !r.answer, 'if that answer made a state, `installed.mine` has its act', 'finished', r.request)
    }
  }
}
module.exports = { Paper, readings, landed, won }
