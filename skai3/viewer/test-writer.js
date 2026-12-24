// TEST ONLY. Writes logs in the format of SPEC.md with outputs decided by this file, so the
// viewer can be tested without Skai. No core runs: "canvas" here is a name with a fake source.
//   node skai3/viewer/test-writer.js DIR    writes the samples the page is shipped with
'use strict';
const { canonical, nameOf, sha256 } = require('./log.js');

const OPS = ['look', 'read', 'change', 'put', 'authority'];
const lineOf = body => { const s = typeof body === 'string' ? body : canonical(body); return `${sha256(s)} ${s}\n`; };

class Writer {
  constructor() {
    this.text = 'skai3-log-v1\n';
    this.seq = 0; this.n = 0;
    this.known = new Map(); this.fresh = []; this.pending = [];
    this.states = new Map(); // core → { name, places: Map }
    this.op = Object.fromEntries(OPS.map(o => [o, { value: { supervisor: o }, parts: [] }]));
  }
  h(value, parts = []) {
    const handle = { value, parts }, name = nameOf(handle);
    if (!this.known.has(name)) { this.known.set(name, handle); this.fresh.push(handle); }
    return name;
  }
  actor(name) { return this.h({ actor: name }); }
  core(name) { return this.h({ core: name, source: `# SAMPLE. Not the source of ${name}.star: the viewer's test writer made this log.\n` }); }
  sup(op) { return this.h(this.op[op].value); }
  cross(f, x, z, more = {}) { this.pending.push({ n: ++this.n, f, x, ...(z === null ? {} : { z }), ...more }); return this.n; }
  output(of, z) { this.pending.push({ n: ++this.n, of, z }); return this.n; }
  sync() {
    this.text += lineOf({ seq: ++this.seq, handles: this.fresh, crossings: this.pending });
    this.fresh = []; this.pending = [];
  }
  state(core) {
    if (!this.states.has(core)) this.states.set(core, { name: this.h({ state: core }), places: new Map() });
    return this.states.get(core);
  }
  look(by, core = 'canvas') {
    const s = this.state(core).name;
    this.cross(this.sup('look'), this.h({ to: by }, [s]), s);
    this.sync();
    return s;
  }
  // changes: place → handle name or null, '*' standing for the act.
  put(core, by, act, last, out, reads, changes) {
    const s = this.state(core), parts = [s.name], put = {};
    const at = h => { if (h === null) return null; if (!parts.includes(h)) parts.push(h); return parts.indexOf(h); };
    for (const [as, now] of Object.entries(changes).map(([p, h]) => [p.replace('*', `#${act}`), h]).sort((a, b) => a[0] < b[0] ? -1 : 1)) {
      const was = s.places.get(as) || [null, 0];
      put[as] = [[at(was[0]), was[1]], [at(now), act]];
      s.places.set(as, [now, act]);
    }
    const x = this.h({ act, by }, [s.name, out, ...reads]);
    s.name = this.h({ act, by, put }, parts);
    this.cross(this.sup('put'), x, s.name, { after: last });
  }
  // One whole action on the canvas: reads the places it names, then is done.
  act(by, frame, value, parts, { id, reads, done, changes, failed, core = 'canvas' } = {}) {
    const made = this.h(value, parts), actor = this.actor(by), c = this.core(core), none = this.h(null);
    const act = this.cross(actor, frame, made, id === undefined ? {} : { id });
    let x = this.h('step', [none, actor, frame, made]), after = act;
    const answers = [];
    if (reads) {
      const s = this.state(core), request = this.h({ read: reads }), memory = this.h({ made: 'waiting' }, [made]);
      after = this.cross(c, x, this.h({ ask: 'read' }, [memory, request]), { after });
      const contents = [], value = {};
      for (const p of reads) {
        const [h, by] = s.places.get(p) || [null, 0];
        if (h !== null && !contents.includes(h)) contents.push(h);
        value[p] = [h === null ? null : contents.indexOf(h), by];
      }
      const now = this.h('now', [s.name, request]), answer = this.h(value, contents);
      after = this.cross(this.sup('read'), now, answer, { after });
      answers.push(answer);
      x = this.h('step', [memory, this.sup('read'), now, answer]);
    }
    if (failed) { this.cross(c, x, this.h({ failed, returned: null }), { after }); this.sync(); return act; }
    const names = Object.keys(changes || {}).sort(), contents = [], put = {};
    for (const p of names) {
      const h = changes[p];
      if (h !== null && !contents.includes(h)) contents.push(h);
      put[p] = h === null ? null : contents.indexOf(h);
    }
    const out = this.h(names.length ? { done, put } : { done }, contents);
    after = this.cross(c, x, out, { after });
    if (names.length) this.put(core, by, act, after, out, answers, changes);
    this.sync();
    return act;
  }
  mark(points, color = '#1f6feb', size = 3) { return { points, color, size }; }
  draw(by, frame, value, id) {
    const made = this.h(value);
    return this.act(by, frame, value, [], { id, done: { landed: '*' }, changes: { '*': made } });
  }
  // The first entry of an action with a command. `finish` writes the second.
  send(by, frame, value, name, id) {
    const made = this.h(value), actor = this.actor(by), c = this.core('outbox'), none = this.h(null);
    const act = this.cross(actor, frame, made, { id });
    const memory = this.h({ sent: value.send }), request = this.h({ value: value.send });
    const ask = this.cross(c, this.h('step', [none, actor, frame, made]), this.h({ ask: name }, [memory, request]), { after: act });
    return { by, act, ask, memory, request, c, value, name };
  }
  start(a) {
    a.command = this.h({ command: ['/usr/bin/true', '--sample'], name: a.name });
    a.started = this.cross(a.command, a.request, null, { after: a.ask });
    this.sync();
    return a;
  }
  finish(a, answer) {
    const z = this.h(answer);
    this.output(a.started, z);
    const content = this.h({ sent: a.value.send, answer });
    const out = this.h({ done: { sent: '*' }, put: { '*': 0 } }, [content]);
    const last = this.cross(a.c, this.h('step', [a.memory, a.command, a.request, z]), out, { after: a.started });
    this.put('outbox', a.by, a.act, last, out, [], { '*': content });
    this.sync();
  }
  deny(a, why) {
    const z = this.h({ denied: why }), x = this.h({ actor: a.by, asked: a.name }, [a.request]);
    const n = this.cross(this.sup('authority'), x, z, { after: a.ask });
    this.cross(a.c, this.h('step', [a.memory, this.sup('authority'), x, z]), this.h({ done: { refused: why } }), { after: n });
    this.sync();
  }
}

const wave = (x, y, k = 24) => Array.from({ length: k }, (_, i) => [x + i * 4, y + Math.round(Math.sin(i / 3) * 1000) / 50]);

function tour() {
  const w = new Writer();
  const f0 = w.look('human');
  const a = w.h(w.mark(wave(20, 40)));
  const first = w.draw('human', f0, w.mark(wave(20, 40)), 'h-1');
  w.draw('human', f0, w.mark(wave(20, 40)), 'h-2');
  const f1 = w.look('human');
  w.look('ai');
  const p = `#${first}`;
  w.act('human', f1, { erase: [p] }, [a], { id: 'h-3', reads: [p], done: { erased: [p] }, changes: { [p]: null } });
  const made = w.h({ erase: [p] }, [a]);
  const why = 'a place it named is empty';
  const lost = w.h({ lost: why, by: 'ai' }, [made]);
  w.act('ai', f1, { erase: [p] }, [a], { id: 'a-1', reads: [p], done: { lost: why }, changes: { 'lost/*': lost } });
  const f2 = w.look('ai');
  const b = w.h(w.mark(wave(30, 90, 12), '#c2410c', 5));
  const second = w.draw('ai', f2, w.mark(wave(30, 90, 12), '#c2410c', 5), 'a-2');
  const f3 = w.look('human'), q = [...w.state('canvas').places].filter(([k, [h]]) => h === a && !k.startsWith('lost'))[0][0];
  const of = [q, `#${second}`];
  const together = w.h({ as: { letter: 'h' }, of }, [a, b]);
  w.act('human', f3, { combine: of, as: { letter: 'h' } }, [a, b],
    { id: 'h-4', reads: of, done: { landed: '*' }, changes: { [of[0]]: null, [of[1]]: null, '*': together } });
  w.act('human', f3, { erase: [] }, [], { id: 'h-5', done: { refused: 'it names no place' } });
  const o = w.look('human', 'outbox');
  const slow = w.start(w.send('human', o, { send: { text: 'hello' }, to: 'post' }, 'post', 'h-6'));
  w.draw('ai', w.look('ai'), w.mark([[10, 10], [60, 80]], '#15803d', 2), 'a-3');
  w.finish(slow, { exit: 0, output: { received: true }, stderr: '' });
  w.deny(w.send('ai', w.look('ai', 'outbox'), { send: 'hi', to: 'post' }, 'post', 'a-4'), 'ai was not granted post');
  w.act('human', w.look('human', 'broken'), 'anything', [], { id: 'h-7', core: 'broken', failed: 'index 3 is not one of 1 parts' });
  w.start(w.send('human', o, { send: { text: 'was this sent?' }, to: 'post' }, 'post', 'h-8'));
  return w;
}

// The tour with one byte changed in the middle, and its last line cut short.
function damaged() {
  const lines = tour().text.split('\n');
  const i = 6;
  lines[i] = lines[i].replace('"seq":6', '"seq":7');
  const text = lines.join('\n');
  return text.slice(0, -40);
}

function busy(actions = 80) {
  const w = new Writer(), shown = {};
  for (let i = 0; i < actions; i++) {
    const by = i % 3 ? 'human' : 'ai';
    if (i % 5 === 0 || !shown[by]) shown[by] = w.look(by);
    w.draw(by, shown[by], w.mark(wave(10 + i % 9 * 20, 20 + i % 7 * 30, 8 + i % 5)), `r-${i}`);
  }
  return w;
}

module.exports = { Writer, lineOf, wave, tour, damaged, busy };

if (require.main === module) {
  const fs = require('node:fs'), path = require('node:path');
  const dir = process.argv[2];
  if (!dir) { console.error('usage: node test-writer.js DIR'); process.exit(2); }
  fs.mkdirSync(dir, { recursive: true });
  for (const [name, text] of [['sample-tour', tour().text], ['sample-damaged', damaged()], ['sample-busy', busy().text]]) {
    fs.writeFileSync(path.join(dir, name + '.log'), text);
  }
}
