// A literal, throwaway model of skai3/SPEC.md. Disk is an array of lines plus "how many are synced".
import { createHash } from 'node:crypto';
export const canon = v => {
  if (v === null || typeof v !== 'object') return JSON.stringify(v);
  if (Array.isArray(v)) return '[' + v.map(canon).join(',') + ']';
  return '{' + Object.keys(v).sort().map(k => JSON.stringify(k) + ':' + canon(v[k])).join(',') + '}';
};
export const sha = s => createHash('sha256').update(s).digest('hex');
export const H = (value, parts = []) => ({ value, parts });
export const name = h => 'h/' + sha(canon({ value: h.value, parts: h.parts }));
export const NOTHING = H(null);
const op = s => H({ supervisor: s });
const MAXASK = 100;

export class Sup {
  // cores: {name: {source, run}}, grants: [{actor,name,command}], commands: {name: fn(request)->handle}
  constructor({ cores, grants = [], commands = {}, disk = null, maxAsk = MAXASK }) {
    Object.assign(this, { cores, grants, commands, maxAsk });
    this.disk = disk || { lines: [], synced: 0 };
    this.stderr = []; this.ran = [];
    this.open();
  }
  open() {
    this.h = new Map(); this.x = []; this.n = 0; this.state = {}; this.ids = new Map(); this.first = {}; this.stateCore = new Map();
    const good = []; let bad = -1;
    this.disk.lines.forEach((l, i) => {
      const b = l.slice(65); const ok = sha(b) === l.slice(0, 64);
      if (!ok && bad < 0) bad = i;
      if (ok && bad >= 0 && JSON.parse(b).synced > bad) throw new Error('damage before a synced entry');
      if (ok && bad < 0) good.push(JSON.parse(b));
    });
    if (bad >= 0) { this.stderr.push(`cut ${this.disk.lines.length - bad} lines`); this.disk.lines.length = bad; }
    this.disk.synced = this.disk.lines.length;
    good.forEach(e => { e.handles.forEach(h => this.h.set(name(h), h)); e.crossings.forEach(c => { this.n = c.n; this.x.push(c); this.learn(c); }); });
    this.entry = null;
  }
  learn(c) { // state is built one way, live and on recovery
    if (c.f === name(op('put'))) this.setState(c.z);
    if (c.id) this.ids.set(c.id, c.n);
  }
  coreOf(s) { let h = this.h.get(s), g = 0; while (h && h.value && h.value.act !== undefined) { h = this.h.get(h.parts[0]); g++; } return h?.value?.state; }
  setState(s) { this.state[this.coreOf(s)] = s; }
  now(core) { const s = this.state[core]; if (s) return s; return this.rec(H({ state: core })); }
  begin() { this.entry = { handles: [], crossings: [] }; }
  rec(h) { const k = name(h); if (!this.h.has(k)) { for (const p of h.parts) if (!this.h.has(p)) throw new Error('part not recorded ' + p); this.h.set(k, h); this.entry?.handles.push(h); this.pendingH = 1; } return k; }
  cross(c) { c = { n: ++this.n, ...c }; this.entry.crossings.push(c); this.x.push(c); this.learn(c); return c.n; }
  write() { const e = this.entry; this.entry = null; const body = canon({ seq: this.disk.lines.length + 1, synced: this.disk.synced, ...e }); this.disk.lines.push(sha(body) + ' ' + body); }
  sync() { this.disk.synced = this.disk.lines.length; }
  bytes() { return this.disk.lines.reduce((a, l) => a + l.length + 1, 0); }
  // ---- supervisor functions, each a function of its input handle and what hangs under it
  static fold(get, s) { // places of a state, in first-filled order
    const chain = []; for (let h = get(s); h.value?.act !== undefined; h = get(h.parts[0])) chain.push(h);
    const at = new Map();
    for (const h of chain.reverse()) for (const p of Object.keys(h.value.put).sort()) { const i = h.value.put[p][1]; const v = i === null ? null : h.parts[i]; if (v !== null || at.has(p)) at.set(p, v); }
    return at;
  }
  static fns(get) {
    return {
      look: x => get(x.parts[0]),
      read: x => { const at = Sup.fold(get, x.parts[0]); const ps = get(x.parts[1]).value.read; const value = {}, parts = []; for (const p of ps) { const v = at.get(p) ?? null; if (v === null) value[p] = null; else { value[p] = parts.length; parts.push(v); } } return H(value, parts); },
      change: x => { const n = get(x.parts[1]).value.change; for (let h = get(x.parts[0]); h.value?.act !== undefined; h = get(h.parts[0])) if (h.value.act === n) return h; return NOTHING; },
      put: x => { const at = Sup.fold(get, x.parts[0]); const out = get(x.parts[1]); const put = {}, parts = [x.parts[0]]; for (const p of Object.keys(out.value.put).sort()) { const q = p.replaceAll('*', String(x.value.act)); const w = at.get(q) ?? null; const i = out.value.put[p]; const e = [null, null]; if (w !== null) e[0] = parts.push(w) - 1; if (i !== null) e[1] = parts.push(out.parts[i]) - 1; put[q] = e; } return H({ act: x.value.act, by: x.value.by, put }, parts); },
    };
  }
  look({ by, core, state }) {
    this.begin(); const s = state || this.now(core);
    if (!this.h.has(s)) { this.entry = null; return { error: 'no such state' }; }
    this.cross({ f: this.rec(op('look')), x: this.rec(H({ to: by }, [s])), z: s }); this.write();
    const places = [...Sup.fold(k => this.h.get(k), s)].filter(([, v]) => v !== null); const handles = {};
    const walk = k => { const st = [k]; while (st.length) { const q = st.pop(); if (handles[q]) continue; handles[q] = this.h.get(q); st.push(...handles[q].parts); } };
    places.forEach(([, v]) => walk(v));
    return { state: s, places, handles };
  }
  shown(by, frame) {
    const L = name(op('look')), P = name(op('put'));
    return this.x.some(c => (c.f === L && c.z === frame && this.h.get(c.x).value.to === by) || (c.f === P && c.z === frame && this.h.get(c.x).value.by === by));
  }
  act({ id, by, core, frame, made }, hooks = {}) {
    made = H(made.value, made.parts || []);
    if (this.ids.has(id)) return this.reply(this.ids.get(id));
    if (!this.shown(by, frame)) return { error: 'this actor was not shown that frame' };
    if (made.parts.some(p => !this.h.has(p))) return { error: 'unknown part' };
    this.begin(); this.now(core);
    const f = this.rec(H({ actor: by })), z = this.rec(made);
    const n = this.cross({ f, x: frame, z, id });
    this.run({ n, by, core, last: n, mem: this.rec(NOTHING), f, x: frame, z, asks: 0 }, hooks);
    return hooks.background ? { started: n } : this.reply(n);
  }
  open1(k) { const h = this.h.get(k); return { handle: k, value: h.value, parts: h.parts }; }
  step(coreH, x) { // R(core, x, out)
    const c = this.cores[coreH.value.core]; const inp = this.h.get(x); let out;
    const known = new Set(); inp.parts.forEach(p => { known.add(p); this.h.get(p).parts.forEach(q => known.add(q)); });
    try {
      const r = c.run({ value: inp.value, parts: inp.parts.map(p => this.open1(p)) });
      const v = r.value; if (!v || !('ask' in v || 'done' in v)) throw 'not an answer';
      const place = p => { if (typeof p === 'string') { if (!known.has(p)) throw 'a part it was not given'; return p; } return this.rec(H(p.value, (p.parts || []).map(place))); };
      for (const i of Object.values(v.put || {})) if (i !== null && !(i in r.parts)) throw 'wrong index';
      out = H(v, r.parts.map(place));
    } catch (e) { out = H({ failed: String(e) }); }
    return this.rec(out);
  }
  run(a, hooks) {
    const fns = Sup.fns(k => this.h.get(k));
    for (;;) {
      const src = this.cores[a.core]; const coreH = H({ core: a.core, source: src.source }); const cf = this.rec(coreH);
      const x = this.rec(H('step', [a.mem, a.f, a.x, a.z])); const z = this.step(coreH, x);
      a.last = this.cross({ f: cf, x, z, after: a.last }); const out = this.h.get(z);
      if ('failed' in out.value) break;
      if ('done' in out.value) {
        if (out.value.put && Object.keys(out.value.put).length) { const px = this.rec(H({ act: a.n, by: a.by }, [this.now(a.core), z])); this.cross({ f: this.rec(op('put')), x: px, z: this.rec(fns.put(this.h.get(px))), after: a.last }); }
        break;
      }
      if (++a.asks > this.maxAsk) break;                 // "ends as if the core had failed": no crossing for it is defined
      const [mem, req] = out.parts; a.mem = mem; const ask = out.value.ask; const rq = this.h.get(req);
      if (ask === 'read' || ask === 'change') {
        a.f = this.rec(op(ask)); a.x = this.rec(H('now', [this.now(a.core), req])); a.z = this.rec(fns[ask](this.h.get(a.x)));
        a.last = this.cross({ f: a.f, x: a.x, z: a.z, after: a.last }); continue;
      }
      const g = this.grants.find(g => g.actor === a.by && g.name === ask);
      if (!g) { a.f = this.rec(op('authority')); a.x = this.rec(H({ actor: a.by, asked: ask }, [req])); a.z = this.rec(H({ denied: 'not granted' })); a.last = this.cross({ f: a.f, x: a.x, z: a.z, after: a.last }); continue; }
      a.f = this.rec(H({ command: g.command, name: g.name })); a.x = req;
      const m = this.cross({ f: a.f, x: req, after: a.last }); this.write(); this.sync();
      if (hooks.crash === 'started-not-run') return; this.ran.push(m); const res = this.commands[ask](rq); if (hooks.crash === 'ran') return;
      if (hooks.background) hooks.background.push(() => { this.begin(); a.z = this.rec(res); this.cross({ of: m, z: a.z }); a.last = m; this.run(a, {}); });
      if (hooks.background) return;
      this.begin(); a.z = this.rec(res); this.cross({ of: m, z: a.z }); a.last = m;
    }
    this.write(); if (!hooks.noSync) this.sync();
  }
  reply(n) { // worked out from the log
    const kids = this.x.filter(c => c.after !== undefined); let at = n, st = null, last = null;
    const outs = new Map(this.x.filter(c => c.of).map(c => [c.of, c.z]));
    for (;;) { const c = kids.find(k => k.after === at); if (!c) break; last = c; at = c.n; if (c.f === name(op('put'))) st = c.z; else if (this.h.get(c.f).value.core) last.isCore = 1; if (!c.z && !outs.has(c.n)) return { act: n, unresolved: c.n }; }
    let c = last; if (st) c = kids.find(k => k.n === last.after);
    const v = this.h.get(c.z)?.value;
    if (v && 'failed' in v) return { act: n, failed: v.failed };
    if (v && 'done' in v) return { act: n, done: v.done, state: st };
    return { act: n, CANNOT_TELL: 'the last crossing is ' + canon(v) };
  }
  restart(o = {}) { const d = { lines: this.disk.lines.slice(0, o.lose ? this.disk.synced : undefined), synced: 0 }; return new Sup({ cores: this.cores, grants: this.grants, commands: this.commands, disk: d, maxAsk: this.maxAsk }); }
  verify() { // exactly what the spec says: run each rerunnable crossing again from what is in the log
    const fns = Sup.fns(k => this.h.get(k)); let checked = 0, differ = [];
    for (const c of this.x) { if (!c.z || !c.f) continue; const fv = this.h.get(c.f).value; let again; if (fv.supervisor in fns) again = name(fns[fv.supervisor](this.h.get(c.x))); else if (fv.core) again = this.step(this.h.get(c.f), c.x); else continue; checked++; if (again !== c.z) differ.push(c.n); }
    return { checked, differ };
  }
}

// ---- canvas, against the opened-one-level input the spec gives
const refuse = why => H({ done: { refused: why } });
export const canvas = { source: 'canvas', run(inp) {
  const [m, f, x, z] = inp.parts; const mv = m.value;
  const finish = (ctx, made, now, back) => { // now: {place: handle or null}
    for (const p of ctx.places) if (now[p] !== ctx.want[p]) return H({ done: { lost: 'changed' }, put: { 'lost/*': 0 } }, [{ value: { lost: 'changed' }, parts: [made, ...ctx.places.map(q => now[q]).filter(v => v !== null)] }]);
    return back(now);
  };
  if (mv === null) {
    const v = z.value;
    if (v && v.points) return H({ done: { landed: '*' }, put: { '*': 0 } }, [z.handle]);
    if (v && (v.erase || v.combine)) { const ps = v.erase || v.combine; if (!ps.length || new Set(ps).size !== ps.length || ps.some(p => p.startsWith('lost/')) || z.parts.length !== ps.length) return refuse('no sense'); return H({ ask: 'read' }, [{ value: { stage: 'read', made: v }, parts: [z.handle, ...z.parts] }, { value: { read: ps } }]); }
    if (v && v.undo) return H({ ask: 'change' }, [{ value: { stage: 'change', n: v.undo, by: f.value.actor }, parts: [z.handle] }, { value: { change: v.undo } }]);
    return refuse('no sense');
  }
  if (mv.stage === 'change') {
    if (z.value === null || z.value.by !== mv.by) return refuse('not yours');
    return H({ ask: 'read' }, [{ value: { stage: 'undo', n: mv.n, put: z.value.put }, parts: [m.parts[0], ...z.parts] }, { value: { read: Object.keys(z.value.put) } }]);
  }
  const now = {}; for (const [p, i] of Object.entries(z.value)) now[p] = i === null ? null : z.parts[i];
  if (mv.stage === 'read') {
    const v = mv.made, ps = v.erase || v.combine, want = {}; ps.forEach((p, i) => want[p] = m.parts[1 + i]);
    return finish({ places: ps, want }, m.parts[0], now, () => { const put = {}; ps.forEach(p => put[p] = null); if (v.erase) return H({ done: { erased: ps }, put }); put['*'] = 0; return H({ done: { landed: '*' }, put }, [{ value: { as: v.as, of: ps }, parts: ps.map(p => now[p]) }]); });
  }
  const want = {}, put = {}, parts = []; const at = i => i === null ? null : m.parts[1 + i];
  for (const [p, [w, n]] of Object.entries(mv.put)) { want[p] = at(n); put[p] = at(w) === null ? null : parts.push(at(w)) - 1; }
  return finish({ places: Object.keys(mv.put), want }, m.parts[0], now, () => H({ done: { undone: mv.n }, put }, parts));
} };
export const mark = (k = 1) => ({ value: { points: [[k, 1], [2, 2]], color: '#2159b3', size: 4 } });
