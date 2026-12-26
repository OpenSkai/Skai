// TEST ONLY. A slow and obvious second version of what the page works out: every answer is found by going through the
// whole log again, straight from the lines, with nothing kept between two questions. It shares nothing with the page.
'use strict';
const { nameOf } = require('./test-writer.js');

class Slow {
  constructor(text) {
    this.handles = new Map(); this.crossings = [];
    for (const line of text.split('\n').slice(1, -1)) {
      const body = JSON.parse(line.slice(65));
      for (const h of body.handles) this.handles.set(nameOf(h.value, h.parts), h);
      for (const c of body.crossings) {
        if ('of' in c) Object.assign(this.crossings.find(s => s.n === c.of), { z: c.z, outN: c.n });
        else this.crossings.push({ ...c, outN: 'z' in c ? c.n : null });
      }
    }
  }
  value(name) { return this.handles.get(name).value; }
  is(c, what, name) { const v = this.value(c.f); return !!v && what in v && (name === undefined || v[what] === name); }
  looks() { return this.crossings.filter(c => this.is(c, 'supervisor', 'look')); }

  // The states from a core's first to this one.
  chain(state) {
    const h = this.handles.get(state);
    return h.value.put ? [...this.chain(h.parts[0]), state] : [state];
  }
  core(state) { return this.value(this.chain(state)[0]).state; }

  // [[place, handle or null, rank, act]…] for every place that was ever filled, in order of rank
  paper(state) {
    const all = [];
    for (const name of this.chain(state).slice(1)) {
      const { value, parts } = this.handles.get(name);
      for (const place of Object.keys(value.put).sort()) {
        const [i, act] = value.put[place][1], old = all.find(p => p[0] === place);
        if (old) { old[1] = i === null ? null : parts[i]; old[3] = act; } else if (i !== null) all.push([place, parts[i], all.length, act]);
      }
    }
    return all;
  }
  // What SPEC.md says a view says of the places
  told(n) {
    const c = this.crossings.find(c => c.n === n), now = this.paper(c.z).map(([p, h, r]) => [p, h, r]);
    if (!('base' in c)) return now.filter(([, h]) => h !== null);
    const before = this.paper(this.crossings.find(b => b.n === c.base).z);
    return now.filter(([p, h]) => { const b = before.find(q => q[0] === p); return (b ? b[1] : null) !== h; });
  }
  installed(n) { return this.crossings.filter(c => c.delivery === n).map(c => c.n); }
  // The state that act n made, or null
  made(n) {
    const put = this.crossings.find(c => this.is(c, 'supervisor', 'put') && this.value(c.x).act === n);
    return put && this.value(put.z).put ? put : null;
  }
  // The views that had what act n made
  had(n) {
    const put = this.made(n);
    return !put ? [] : this.looks().filter(c => this.chain(c.z).includes(put.z)).map(c => c.n);
  }
  // Everything after an act, by following `after`
  action(n) {
    const out = [n];
    for (const c of this.crossings) if (out.includes(c.after)) out.push(c.n);
    return out;
  }
  sessions() {
    return this.crossings.filter(c => this.is(c, 'studio') || this.is(c, 'supervisor', 'session')).map(c => {
      const mine = this.crossings.filter(o => o.session === 's' + c.n), saw = mine.filter(o => this.is(o, 'supervisor', 'watch'));
      return {
        name: 's' + c.n, actor: this.value(c.x).to, views: mine.filter(o => this.is(o, 'supervisor', 'look')).map(o => o.n), acts: mine.filter(o => 'id' in o).map(o => o.n),
        saw: saw.map(o => this.value(o.z).saw), killed: mine.filter(o => this.is(o, 'supervisor', 'terminate')).map(o => [o.n, o.outN]), came: this.is(c, 'studio') ? c.outN : null,
        // Started again: the next Studio, if no supervisor started in between.
        again: this.is(c, 'studio') ? (o => o && this.is(o, 'studio') ? 's' + o.n : null)(this.crossings.find(o => o.n > c.n && (this.is(o, 'studio') || this.is(o, 'supervisor', 'boot')))) : null,
      };
    });
  }
}

// Every question asked of both versions. → { asked, differ: [{ what, page, slow }] }
function compare(text) {
  const L = require('./log.js'), G = require('./graph.js'), slow = new Slow(text), log = L.parse(text), graph = G.derive(log);
  const out = { asked: 0, differ: [] };
  const same = (what, page, other) => { out.asked++; if (JSON.stringify(page) !== JSON.stringify(other)) out.differ.push({ what, page, slow: other }); };
  same('crossings', log.crossings.map(c => [c.n, c.f, c.x, c.z, c.outN]), slow.crossings.map(c => [c.n, c.f, c.x, c.z ?? null, c.outN]));
  for (const [core, lines] of graph.history.cores) for (const l of lines) {
    const all = slow.paper(l.state), { places, emptied } = G.paper(graph, core, l.index), four = p => [p.place, p.handle, p.rank, p.act];
    same(`core of state ${l.state}`, core, slow.core(l.state));
    same(`paper in ${l.state}`, places.map(four), all.filter(p => p[1] !== null));
    same(`emptied in ${l.state}`, emptied.map(four), all.filter(p => p[1] === null));
  }
  same('views', [...graph.views.keys()], slow.looks().map(c => c.n));
  for (const v of graph.views.values()) {
    same(`told by view ${v.n}`, G.told(graph, v).map(p => [p.place, p.handle, p.rank]), slow.told(v.n));
    same(`installed view ${v.n}`, G.evidence(v).map(e => e.n), slow.installed(v.n));
  }
  for (const c of slow.crossings.filter(c => 'id' in c)) {
    const s = G.story(log, graph, c.n), put = slow.made(c.n);
    same(`action of ${c.n}`, [c.n, ...s.steps.map(p => p.n)], slow.action(c.n));
    same(`state of ${c.n}`, s.put && [s.put.n, s.put.state], put && [put.n, put.z]);
    same(`views that had ${c.n}`, s.had.map(v => v.n), slow.had(c.n));
  }
  same('sessions', [...graph.sessions.values()].map(s => ({
    name: s.name, actor: s.actor, views: s.views, acts: s.acts, saw: s.events.filter(e => e.what !== 'terminate').map(e => e.what),
    killed: s.events.filter(e => e.what === 'terminate').map(e => [e.n, log.byN.get(e.n).outN]), came: s.by === 'studio' ? log.byN.get(s.n).outN : null, again: s.again })), slow.sessions());
  same('what nothing is known of', G.unknowns(log, graph).open, slow.crossings.filter(c => !('z' in c)).map(c => c.n));
  same('views without a report or an act', G.unknowns(log, graph).views, slow.looks().map(c => c.n).filter(n => !slow.installed(n).length));
  same('problems', [...log.problems, ...graph.problems], []);
  return out;
}

module.exports = { Slow, compare };
