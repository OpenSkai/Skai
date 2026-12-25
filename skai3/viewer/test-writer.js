// TEST ONLY. A second writer of logs, from SPEC.md, so that the viewer can be tested without Skai. What came out of
// every function is decided by this file. No core runs: "canvas" here is a name with a source that says nothing.
// It shares nothing with the page. What it keeps of its own, `states` and `views`, is for comparing with what the page works out.
//   node viewer/test-writer.js DIR    writes the logs made here
'use strict';
const crypto = require('node:crypto');

const sha = text => crypto.createHash('sha256').update(text, 'utf8').digest('hex');
// RFC 8785, for the values that are written here: a replacer that hands JSON.stringify sorted keys.
const canonical = v => Array.isArray(v) ? '[' + v.map(canonical).join() + ']'
  : v && typeof v === 'object' ? '{' + Object.entries(v).sort(([a], [b]) => a < b ? -1 : 1).map(([k, x]) => JSON.stringify(k) + ':' + canonical(x)).join() + '}'
    : JSON.stringify(v);
const lineOf = body => { const s = typeof body === 'string' ? body : canonical(body); return `${sha(s)} ${s}\n`; };
const nameOf = (value, parts) => 'h/' + sha(canonical({ value, parts }));

class Writer {
  constructor({ commands = [], edits = [] } = {}) {
    this.text = 'skai3-log-v2\n';
    this.seq = 0; this.n = 0;
    this.known = new Set(); this.fresh = []; this.crossings = [];
    this.states = new Map(); // core → { name, places: Map place → [handle, act], ranks: [place…], mine: Map actor → [act…] }
    this.views = new Map();  // n → { n, session, actor, core, state, base, places: [[place, handle, rank]…] }
    this.sessions = new Map(); // name → { name, n, actor, studio }
    this.acts = new Map();   // n → actor
    this.grants = { commands, edits };
    this.nothing = this.h(null);
  }

  // Handles, crossings and entries
  h(value, parts = []) {
    const name = nameOf(value, parts);
    if (!this.known.has(name)) { this.known.add(name); this.fresh.push({ value, parts }); }
    return name;
  }
  op(name) { return this.h({ supervisor: name }); }
  actor(name) { return this.h({ actor: name }); }
  core(name) { return this.h({ core: name, source: `# TEST. Not the source of ${name}.star: the viewer's test writer made this log.\n` }); }
  command(name) { return this.h({ command: ['/usr/bin/true', '--test'], name }); }
  studio() { return this.h({ studio: ['/Applications/Test.app/Studio', '-Recovery', 'recovery.json'] }); }
  cross(f, x, z, more = {}) { this.crossings.push({ n: ++this.n, f, x, ...(z === null ? {} : { z }), ...more }); return this.n; }
  output(of, value) { this.crossings.push({ n: ++this.n, of, z: this.h(value) }); return this.n; }
  sync() {
    this.text += lineOf({ seq: ++this.seq, handles: this.fresh, crossings: this.crossings });
    this.fresh = []; this.crossings = [];
  }

  // The supervisor, sessions and Studio
  boot(studio = true) {
    const parts = [this.core('canvas'), this.core('outbox')], at = h => { if (!parts.includes(h)) parts.push(h); return parts.indexOf(h); };
    const commands = this.grants.commands.map(([who, name]) => [who, at(this.command(name))]);
    this.configuration = this.h({ log: '0123456789abcdef0123456789abcdef', cores: { canvas: 0, outbox: 1 }, commands, edits: this.grants.edits, studio: studio ? at(this.studio()) : null, actor: 'human' }, parts);
    const n = this.cross(this.op('boot'), this.nothing, this.configuration);
    this.sync();
    return n;
  }
  start(actor = 'human') {
    const n = this.cross(this.studio(), this.h({ to: actor }, [this.configuration]), null);
    this.sync();
    return this.session(n, actor, true);
  }
  open(actor) {
    const n = this.cross(this.op('session'), this.h({ to: actor }, [this.configuration]), this.actor(actor));
    this.sync();
    return this.session(n, actor, false);
  }
  session(n, actor, studio) { const s = { name: 's' + n, n, actor, studio }; this.sessions.set(s.name, s); return s; }
  watch(s, saw, why) { return this.cross(this.op('watch'), this.studio(), this.h({ saw, why }), { session: s.name }); }
  terminate(s) { const n = this.cross(this.op('terminate'), this.studio(), null, { session: s.name }); this.sync(); return n; }

  // Views
  state(core) {
    if (!this.states.has(core)) this.states.set(core, { name: this.h({ state: core }), places: new Map(), ranks: [] });
    return this.states.get(core);
  }
  look(s, { core = 'canvas', follow = false, base = null } = {}) {
    const now = this.state(core), x = this.h({ to: s.actor, version: 1, follow }, base ? [now.name, base.state] : [now.name]);
    const n = this.cross(this.op('look'), x, now.name, { session: s.name, ...(base && { base: base.n }) });
    const held = new Map([...now.places].map(([p, [h]]) => [p, h]));
    const places = now.ranks.map((p, rank) => [p, held.get(p), rank]).filter(([p, h]) => base ? (base.held.get(p) ?? null) !== h : h !== null);
    const view = { n, session: s.name, actor: s.actor, core, state: now.name, base: base && base.n, held, places, x };
    this.views.set(n, view);
    return view;
  }
  report(view) { return this.cross(this.h({ page: view.actor }), view.x, view.state, { session: view.session, delivery: view.n }); }

  // An action: begin, then steps of the core, each followed by an answer or a put
  begin(view, value, parts = [], { pending = [], id = `r${this.n}`, core = view.core, scene = { view: { x: 0, y: 0, scale: 1 }, brush: { color: '#1f6feb', size: 3 } } } = {}) {
    const f = this.actor(view.actor), x = this.h({ scene, pending }, [view.state]), z = this.h(value, parts);
    const n = this.cross(f, x, z, { id, session: view.session, delivery: view.n });
    this.acts.set(n, view.actor);
    return { act: n, id, by: view.actor, core, made: z, scene: x, memory: this.nothing, reads: [], asks: 0, last: { n, f, x, z } };
  }
  follow(a, f, x, z) { a.last = { n: this.cross(f, x, z, { after: a.last.n }), f, x, z }; return a.last.n; }
  step(a, value, parts = []) {
    const { f, x, z } = a.last;
    a.out = this.h(value, parts);
    return this.follow(a, this.core(a.core), this.h('step', [a.memory, f, x, z]), a.out);
  }
  ask(a, what, request) { a.memory = this.h({ memory: ++a.asks }, [a.made]); a.request = this.h(request); return this.step(a, { ask: what }, [a.memory, a.request]); }
  // read and seen: of the places named, what they hold now
  holds(a, op, places, of = this.state(a.core).places) {
    const contents = [], value = {};
    for (const p of [...places].sort()) {
      const [h, act] = of.get(p) || [null, 0];
      if (h !== null && !contents.includes(h)) contents.push(h);
      value[p] = [h === null ? null : contents.indexOf(h), act];
    }
    this.ask(a, op, { [op]: places });
    const answer = this.h(value, contents), x = op === 'read' ? this.h('now', [this.state(a.core).name, a.request]) : this.h('then', [a.scene, a.request]);
    this.follow(a, this.op(op), x, answer);
    if (op === 'read') a.reads.push(answer);
  }
  authority(a, asked, value, parts = []) { return this.follow(a, this.op('authority'), this.h({ actor: a.by, asked, ask: a.asks }, [this.configuration, a.request]), this.h(value, parts)); }
  mayEdit(a, value) { return this.follow(a, this.op('authority'), this.h({ actor: a.by, act: a.act, edit: a.core }, [this.configuration, this.state(a.core).name, a.out]), this.h(value)); }
  run(a, name) { a.command = this.command(name); a.last = { f: a.command, x: a.request, z: null, n: this.cross(a.command, a.request, null, { after: a.last.n }) }; this.sync(); }
  came(a, value) { a.last.z = this.h(value); this.output(a.last.n, value); }
  // changes: place → handle or null, left so by this act, or [handle or null, act]
  put(a, changes) {
    const s = this.state(a.core), parts = [s.name], put = {};
    const at = h => { if (h === null) return null; if (!parts.includes(h)) parts.push(h); return parts.indexOf(h); };
    for (const [as, held] of Object.entries(changes).map(([p, h]) => [p.replace('*', `#${a.act}`), h]).sort((x, y) => x[0] < y[0] ? -1 : 1)) {
      const was = s.places.get(as) || [null, 0], now = Array.isArray(held) ? held : [held, a.act];
      put[as] = [[at(was[0]), was[1]], [at(now[0]), now[1]]];
      s.places.set(as, now);
      if (now[0] !== null && !s.ranks.includes(as)) s.ranks.push(as);
    }
    const x = this.h({ act: a.act, by: a.by }, [s.name, a.out, ...a.reads]);
    s.name = this.h({ act: a.act, by: a.by, put }, parts);
    return this.follow(a, this.op('put'), x, s.name);
  }

  // Whole gestures on the canvas, without the sync at their end
  draw(view, points, more = {}) {
    const a = this.begin(view, { points, color: more.color || '#1f6feb', size: more.size || 3 }, [], more);
    this.step(a, { done: { landed: '*' }, put: { '*': 0 } }, [a.made]);
    this.put(a, { '*': a.made });
    return a;
  }
  erase(view, places, more = {}) {
    const a = this.begin(view, { erase: places }, [...new Set(places.map(p => view.held.get(p)))], more);
    this.holds(a, 'seen', places, new Map(places.map(p => [p, [view.held.get(p), Number(p.slice(1))]])));
    this.holds(a, 'read', places);
    return a;
  }
}

const wave = (x, y, k = 24) => Array.from({ length: k }, (_, i) => [x + i * 4, y + Math.round(Math.sin(i / 3) * 1000) / 50]);

// Every kind of thing that can be in a log, once. `at` says which crossing is which.
function tour() {
  const w = new Writer({ commands: [['human', 'post']], edits: [['human', 'canvas']] }), at = { boot: w.boot() };
  const s = w.start(), v1 = w.look(s, { follow: true }); w.sync();
  at.studio = s.n; at.first = v1.n;
  const a = w.draw(v1, wave(20, 40), { id: 'h-1' }); const v2 = w.look(s, { follow: true, base: v1 }); w.sync();
  at.draw = a.act; at.patch = v2.n;
  const b = w.draw(v1, wave(20, 40), { id: 'h-2', pending: ['h-1', 'h-gone'] }); w.sync();
  at.pending = b.act;
  at.report = w.report(v2); const v3 = w.look(s, { follow: true, base: v2 }); w.sync();
  at.named = v3.n;
  at.silent = w.watch(s, 'silent', 'ping 1 was not answered in 5s'); w.sync();
  at.back = w.watch(s, 'back', 'something came from it'); w.sync();
  const ai = w.open('ai'), av = w.look(ai); w.sync();
  at.open = ai.n;
  const p = `#${a.act}`, q = `#${b.act}`, one = a.made;
  const e = w.erase(v3, [p], { id: 'h-3' }); w.step(e, { done: { erased: [p] }, put: { [p]: null } }); w.put(e, { [p]: null }); w.sync();
  at.erase = e.act;
  const lost = w.erase(av, [p], { id: 'a-1' }), why = `${p} is empty now`, told = w.h({ lost: why, by: 'ai' }, [lost.made]);
  w.step(lost, { done: { lost: why }, put: { 'lost/*': 0 } }, [told]); w.put(lost, { 'lost/*': told }); w.sync();
  at.lost = lost.act;
  const barred = w.erase(av, [q], { id: 'a-2' }); w.step(barred, { done: { erased: [q] }, put: { [q]: null } });
  w.mayEdit(barred, { failed: `ai was not granted to change what others left in canvas: ${q}` }); w.sync();
  at.barred = barred.act;
  const v4 = w.look(s, { follow: true }); w.sync();
  const mark = w.draw(av, wave(30, 90, 12), { id: 'a-3', color: '#c2410c', size: 5 }); w.sync();
  w.report(v4); const v5 = w.look(s, { follow: true, base: v4 }); w.sync();
  const both = [q, `#${mark.act}`], word = w.h({ as: { letter: 'h' }, of: both }, [one, mark.made]);
  const combine = w.begin(v5, { combine: both, as: { letter: 'h' } }, [one, mark.made], { id: 'h-4' });
  w.holds(combine, 'seen', both, w.state('canvas').places); w.holds(combine, 'read', both);
  w.step(combine, { done: { landed: '*' }, put: { [both[0]]: null, [both[1]]: null, '*': 0 } }, [word]);
  w.mayEdit(combine, { granted: [both[1]] });
  w.put(combine, { [both[0]]: null, [both[1]]: null, '*': word }); w.sync();
  at.combine = combine.act;
  const undo = w.begin(v5, { undo: e.act }, [], { id: 'h-5' }); w.ask(undo, 'change', { change: e.act });
  w.follow(undo, w.op('change'), w.h('now', [w.state('canvas').name, undo.request]), w.h({ sample: 'the state that act made' }));
  w.holds(undo, 'read', [p]); w.step(undo, { done: { undone: e.act }, put: { [p]: [0, a.act] } }, [one]); w.put(undo, { [p]: [one, a.act] }); w.sync();
  at.undo = undo.act;
  const no = w.begin(v5, { erase: [] }, [], { id: 'h-6' }); w.step(no, { done: { refused: 'it names no places' } }); w.sync();
  at.refused = no.act;
  const bad = w.begin(v5, 'anything', [], { id: 'h-7' }); w.step(bad, { failed: 'it neither asks nor is done', returned: 3 }); w.sync();
  at.failed = bad.act;
  const loop = w.begin(v5, 'loop', [], { id: 'h-8' }); w.step(loop, { failed: 'the action used more than 2s', stopped: 'time' }); w.sync();
  at.stopped = loop.act;
  const o = w.look(s, { core: 'outbox' }); w.sync();
  const slow = w.begin(o, { send: 'hello', to: 'post' }, [], { id: 'h-9' }); w.ask(slow, 'post', { value: 'hello' });
  w.authority(slow, 'post', { granted: 'post' }, [w.command('post')]); w.run(slow, 'post');
  at.command = slow.act;
  const sent = answer => w.h({ sent: 'hello', answer });
  const cut = w.begin(o, { send: 'was this sent?', to: 'post' }, [], { id: 'h-10' }); w.ask(cut, 'post', { value: 'was this sent?' });
  w.authority(cut, 'post', { granted: 'post' }, [w.command('post')]); w.run(cut, 'post');
  at.cut = cut.act;
  const answer = { exit: 9, output: { received: true }, stderr: 'late' };
  w.came(slow, answer); w.step(slow, { done: { sent: '*' }, put: { '*': 0 } }, [sent(answer)]); w.put(slow, { '*': sent(answer) }); w.sync();
  const ao = w.look(ai, { core: 'outbox' }); w.sync();
  const denied = w.begin(ao, { send: 'hi', to: 'post' }, [], { id: 'a-4' }); w.ask(denied, 'post', { value: 'hi' });
  w.authority(denied, 'post', { denied: 'ai was not granted post' }); w.step(denied, { done: { refused: 'ai was not granted post' } }); w.sync();
  at.denied = denied.act;
  const race = w.begin(v5, 'race', [], { id: 'h-11' }); w.holds(race, 'read', [p]); w.step(race, { done: { landed: '*' }, put: { [p]: null } });
  w.follow(race, w.op('put'), w.h({ act: race.act, by: 'human' }, [w.state('canvas').name, race.out, ...race.reads]), w.h({ failed: `${p} changed since it was read` })); w.sync();
  at.putFailed = race.act;
  at.gone = w.watch(s, 'disconnected', 'its pipe ended'); w.sync();
  at.kill = w.terminate(s); w.output(at.kill, { signalled: true }); w.sync();
  at.signal = w.output(s.n, { signal: 'SIGKILL' }); w.sync();
  const s2 = w.start(), v6 = w.look(s2, { follow: true }); w.sync();
  at.again = s2.n;
  w.report(v6); w.watch(s2, 'disconnected', 'its pipe ended'); w.output(s2.n, { exit: 1 }); w.sync();
  const s3 = w.start(), v7 = w.look(s3, { follow: true }); w.sync();
  at.unended = s3.n;
  at.boot2 = w.boot();
  const s4 = w.start(), v8 = w.look(s4, { follow: true }); w.sync();
  w.report(v8); const late = w.draw(v7, wave(60, 120), { id: 'h-12' }), v9 = w.look(s4, { follow: true, base: v8 }); w.sync();
  at.late = late.act; at.prepared = v9.n; at.last = s4.n;
  w.watch(s4, 'disconnected', 'its pipe ended'); at.killing = w.terminate(s4);
  return Object.assign(w, { at });
}

// Strokes of one person whose page keeps up: every act names the view before it.
function strokes(count, points = 24) {
  const w = new Writer();
  w.boot();
  const s = w.start();
  let v = w.look(s, { follow: true }); w.sync();
  for (let i = 0; i < count; i++) {
    w.draw(v, wave(10 + i % 37 * 20, 20 + i % 53 * 30, points).map(([x, y]) => [x + i / 7, y]), { id: `r-${i}` });
    v = w.look(s, { follow: true, base: v });
    w.sync();
  }
  return w;
}

// Three actors who draw, erase, look, report and are cut off, as chance has it. The same seed gives the same log.
function random(seed, steps) {
  let s = seed;
  const upTo = n => { s = (s * 1103515245 + 12345) % 2147483648; return Math.floor(s / 65536) % n; }, any = list => list[upTo(list.length)];
  const w = new Writer({ edits: ['human', 'ai', 'guest'].map(a => [a, 'canvas']) });
  let people;
  const begin = () => {
    w.boot();
    people = [w.start(), w.open('ai'), w.open('guest')].map(session => ({ session, views: [], installed: null }));
    for (const p of people) { p.views.push(w.look(p.session)); w.sync(); }
  };
  begin();
  for (let i = 0; i < steps; i++) {
    const p = any(people), view = any(p.views), what = upTo(20), id = `x-${i}`;
    if (what < 7) w.draw(view, wave(upTo(500), upTo(500), 2 + upTo(4)), { id, pending: upTo(4) ? [] : [`x-${upTo(i + 1)}`].filter(x => x !== id) });
    else if (what < 12 && [...view.held.values()].some(Boolean)) {
      const place = any([...view.held].filter(([, h]) => h)).at(0), a = w.erase(view, [place], { id }), [now, left] = w.state('canvas').places.get(place);
      if (now === view.held.get(place) && !place.startsWith('lost')) {
        w.step(a, { done: { erased: [place] }, put: { [place]: null } });
        if (w.acts.get(left) !== p.session.actor)w.mayEdit(a, { granted: [place] });
        w.put(a, { [place]: null });
      } else w.step(a, { done: { refused: 'it is not there' } });
    } else if (what < 15) p.views.push(w.look(p.session));
    else if (what < 17 && p.installed) p.views.push(w.look(p.session, { follow: true, base: p.installed }));
    else if (what < 19) { w.report(view); p.installed = view; } else if (!upTo(4)) begin();
    if (w.crossings.length) w.sync();
  }
  return w;
}

// The tour with one byte changed in the middle, and its last line cut short.
function damaged() {
  const lines = tour().text.split('\n');
  lines[6] = lines[6].replace('"seq":6', '"seq":7');
  return lines.join('\n').slice(0, -40);
}

module.exports = { Writer, lineOf, nameOf, canonical, sha, wave, tour, strokes, random, damaged };

if (require.main === module) {
  const fs = require('node:fs'), path = require('node:path'), dir = process.argv[2];
  if (!dir) { console.error('usage: node test-writer.js DIR'); process.exit(2); }
  fs.mkdirSync(dir, { recursive: true });
  for (const [name, text] of [['test-tour', tour().text], ['test-damaged', damaged()], ['test-strokes', strokes(2000).text]]) fs.writeFileSync(path.join(dir, name + '.log'), text);
}
