// From the relations in a parsed log to what the page shows. Pure, and no DOM.
// Everything here is worked out from recorded values; `outcome` names the field it read.
(function (root) {
'use strict';

const isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v);
const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
const push = (map, key, item) => { const a = map.get(key); if (a) a.push(item); else map.set(key, [item]); };

// What a handle that acted is. Only ask this of an `f`: looking like one gives no power.
function functionOf(log, name) {
  const h = log.handles.get(name), v = h && h.value;
  if (isObject(v)) {
    if (typeof v.supervisor === 'string') return { kind: 'supervisor', name: v.supervisor };
    if (typeof v.core === 'string') return { kind: 'core', name: v.core };
    if (Array.isArray(v.command)) return { kind: 'command', name: typeof v.name === 'string' ? v.name : JSON.stringify(v.command) };
    if (typeof v.actor === 'string') return { kind: 'actor', name: v.actor };
  }
  return { kind: 'unknown', name: h ? 'not a function the format names' : 'not in this log' };
}

const brief = v => { const s = typeof v === 'string' ? v : JSON.stringify(v); return s.length > 160 ? s.slice(0, 160) + '…' : s; };

// How a crossing came out, and the recorded field that says so. An actor's own output is
// what it made, so its words mean nothing here, and a `read` may hold a place named "failed".
function outcome(log, c) {
  if (c.z === null) return { status: 'open', field: null, why: 'no output recorded' };
  const h = log.handles.get(c.z);
  if (!h) return { status: 'missing', field: null, why: 'the output is named, but its handle is not in this log' };
  const f = functionOf(log, c.f), v = h.value;
  if (!isObject(v)) return null;
  const say = (status, field, x) => ({ status, field, why: brief(x) });
  if (f.kind === 'core') {
    if (has(v, 'failed')) return say('failed', 'value.failed', v.failed);
    if (isObject(v.done)) {
      if (has(v.done, 'lost')) return say('lost', 'value.done.lost', v.done.lost);
      if (has(v.done, 'refused')) return say('refused', 'value.done.refused', v.done.refused);
    }
  }
  if (f.kind === 'supervisor' && f.name === 'authority') {
    if (has(v, 'failed')) return say('failed', 'value.failed', v.failed);
    if (has(v, 'denied')) return say('denied', 'value.denied', v.denied);
  }
  if (f.kind === 'supervisor' && f.name === 'put' && has(v, 'failed')) return say('failed', 'value.failed', v.failed);
  if (f.kind === 'command') {
    if (has(v, 'unrun')) return say('unrun', 'value.unrun', v.unrun);
    if (typeof v.exit === 'number' && v.exit !== 0) return say('exit', 'value.exit', v.exit);
  }
  return null;
}

const puts = v => isObject(v) && isObject(v.put) && Object.keys(v.put).length > 0;

// Whether the log shows an action's end, as "An action ends" says.
function ending(log, members) {
  const first = members[0], last = members[members.length - 1];
  const f = functionOf(log, last.f);
  if (members.some(c => c.z === null)) return { ended: false, why: 'no output recorded for crossing ' + members.filter(c => c.z === null).map(c => c.n).join(', ') };
  if (f.kind === 'supervisor' && f.name === 'look' && last === first) return { ended: true, why: 'a look' };
  const h = log.handles.get(last.z), v = h && h.value;
  if (isObject(v)) {
    if (f.kind === 'supervisor' && f.name === 'put') return { ended: true, why: has(v, 'failed') ? 'put failed' : 'put made a state' };
    if (f.kind === 'supervisor' && f.name === 'authority' && has(v, 'failed')) return { ended: true, why: 'authority ended it' };
    if (f.kind === 'core' && has(v, 'failed')) return { ended: true, why: 'the core failed' };
    if (f.kind === 'core' && has(v, 'done') && !puts(v)) return { ended: true, why: 'done, and puts nothing' };
  }
  return { ended: false, why: `nothing is recorded after crossing ${last.n}, which does not end an action` };
}

function derive(log) {
  const nodes = new Map(), groups = [], groupOf = new Map();
  const functions = new Map(), same = new Map(), index = new Map();
  const makes = new Map(), uses = new Map(); // handle → [{n, at: the position it is known from, where, whole}]
  const holders = new Map();                 // handle → handles that have it as a part
  const after = [];

  for (const h of log.handles.values()) for (const p of new Set(h.parts)) push(holders, p, h.name);

  const spread = (map, name, n, at, side) => {
    push(map, name, { n, at, where: side, whole: true });
    const h = log.handles.get(name);
    if (!h) return;
    const seen = new Map();
    h.parts.forEach((p, i) => seen.has(p) ? seen.get(p).push(i) : seen.set(p, [i]));
    for (const [p, at2] of seen) push(map, p, { n, at, where: `${side}.parts[${at2.join(', ')}]`, whole: false });
  };

  for (const c of log.crossings) {
    const f = functionOf(log, c.f);
    let g = c.after !== null ? groupOf.get(c.after) : undefined;
    if (!g) {
      g = { root: c.n, members: [], orphanOf: c.after };
      groups.push(g);
    } else after.push({ from: c.after, to: c.n });
    g.members.push(c);
    groupOf.set(c.n, g);
    nodes.set(c.n, { n: c.n, crossing: c, f, group: g.root, outcome: outcome(log, c), repeats: [], followers: [] });
    if (c.after !== null && nodes.has(c.after)) nodes.get(c.after).followers.push(c.n);

    if (!functions.has(c.f)) functions.set(c.f, { handle: c.f, ...f, ns: [] });
    functions.get(c.f).ns.push(c.n);

    if (c.z !== null) push(same, c.f + ' ' + c.x + ' ' + c.z, c.n);
    const key = c.f + ' ' + c.x;
    if (!index.has(key)) index.set(key, { f: c.f, x: c.x, observed: [] });
    index.get(key).observed.push({ n: c.n, z: c.z });

    spread(uses, c.x, c.n, c.n, 'x');
  }
  // In the order the outputs were recorded, which is not the order the crossings started in.
  for (const c of log.crossings.filter(c => c.z !== null).sort((a, b) => a.outN - b.outN)) spread(makes, c.z, c.n, c.outN, 'z');

  for (const ns of same.values()) if (ns.length > 1) for (const n of ns) nodes.get(n).repeats = ns.filter(m => m !== n);
  for (const e of index.values()) e.outputs = new Set(e.observed.filter(o => o.z !== null).map(o => o.z)).size;
  for (const g of groups) {
    Object.assign(g, ending(log, g.members));
    g.outcomes = g.members.map(c => ({ n: c.n, ...nodes.get(c.n).outcome })).filter(o => o.status);
    g.entries = [...new Set(g.members.flatMap(c => [c.seq, c.outSeq]).filter(s => s !== null))].sort((a, b) => a - b);
    g.ids = g.members.map(c => c.id).filter(id => id !== null);
  }
  // Two cores or commands may share a name: then the name alone is ambiguous on screen.
  const names = new Map();
  for (const f of functions.values()) push(names, f.kind + ' ' + f.name, f);
  for (const fs of names.values()) for (const f of fs) f.ambiguous = fs.length > 1;

  const graph = { nodes, groups, after, functions: [...functions.values()], index: [...index.values()], makes, uses, holders };
  graph.flows = latestFlows(log, graph);
  return graph;
}

// The handles of an input: itself, then its parts, each once.
function given(log, name) {
  const h = log.handles.get(name);
  return h ? [...new Set([name, ...h.parts])] : [name];
}

const isNothing = (log, name) => { const h = log.handles.get(name); return !!h && h.value === null && h.parts.length === 0; };

// For every handle a crossing was given, the latest earlier crossing that had it as its output,
// else the latest that had it as a part of its output. One line per pair of crossings.
// This is identity of handles, not a record of cause: only `after` is recorded as such.
// The handle *nothing* is left out: it is the same one everywhere.
function latestFlows(log, graph) {
  const pairs = new Map();
  for (const c of log.crossings) {
    for (const name of given(log, c.x)) {
      if (isNothing(log, name)) continue;
      const earlier = before(graph.makes.get(name), c.n);
      const from = earlier.findLast ? (earlier.findLast(m => m.whole) || earlier[earlier.length - 1])
        : (earlier.filter(m => m.whole).pop() || earlier[earlier.length - 1]);
      if (!from) continue;
      const use = graph.uses.get(name).find(u => u.n === c.n);
      const key = from.n + ' ' + c.n;
      if (!pairs.has(key)) pairs.set(key, { from: from.n, to: c.n, by: [] });
      pairs.get(key).by.push({ handle: name, out: from.where, in: use.where });
    }
  }
  return [...pairs.values()];
}

// Those of a list, ordered by `at`, that were known before position n.
function before(list, n) {
  if (!list) return [];
  let lo = 0, hi = list.length;
  while (lo < hi) { const mid = (lo + hi) >> 1; if (list[mid].at < n) lo = mid + 1; else hi = mid; }
  return list.slice(0, lo);
}

// Every relation of one crossing's handles to others, for the inspector.
function flowsOf(log, graph, n) {
  const c = log.byN.get(n), into = [], onward = [];
  for (const name of given(log, c.x)) {
    if (isNothing(log, name)) continue;
    for (const m of before(graph.makes.get(name), c.n)) into.push({ handle: name, n: m.n, out: m.where });
  }
  if (c.z !== null) {
    for (const name of given(log, c.z)) {
      if (isNothing(log, name)) continue;
      for (const u of graph.uses.get(name) || []) if (u.at > c.outN) onward.push({ handle: name, n: u.n, in: u.where });
    }
  }
  return { into, onward };
}

// Everything that has a handle somewhere under it, however deep.
function holding(graph, name) {
  const seen = new Set(), todo = [name];
  while (todo.length) for (const h of graph.holders.get(todo.pop()) || []) if (!seen.has(h)) { seen.add(h); todo.push(h); }
  return seen;
}

const isIndex = (i, parts) => i === null || (Number.isInteger(i) && i >= 0 && i < parts.length);

// Each core's places after position `step`, from nothing but the recorded outputs of `put`.
function stateAt(log, step) {
  const cores = new Map(), rootOf = new Map();
  const coreOf = name => {
    const path = [];
    let at = name, core = null;
    while (at !== undefined) {
      if (rootOf.has(at)) { core = rootOf.get(at); break; }
      path.push(at);
      const h = log.handles.get(at);
      if (!h) break;
      if (h.parts.length === 0) { core = isObject(h.value) && typeof h.value.state === 'string' ? h.value.state : null; break; }
      at = h.parts[0];
    }
    for (const p of path) rootOf.set(p, core);
    return core;
  };
  const done = log.crossings.filter(c => c.z !== null && c.outN <= step)
    .filter(c => { const f = functionOf(log, c.f); return f.kind === 'supervisor' && f.name === 'put'; })
    .sort((a, b) => a.outN - b.outN);
  const lost = [];
  for (const c of done) {
    const z = log.handles.get(c.z);
    if (z && isObject(z.value) && has(z.value, 'failed')) continue;
    if (!z || !isObject(z.value) || !isObject(z.value.put)) { lost.push(`The put at ${c.n} has no readable state as its output.`); continue; }
    const name = coreOf(c.z);
    if (name === null) lost.push(`The state made at ${c.n} cannot be followed back to a core's first state. It is shown under "unknown core".`);
    if (!cores.has(name)) cores.set(name, { core: name, state: null, n: 0, puts: 0, places: new Map(), problems: [] });
    const s = cores.get(name);
    const prior = z.parts[0], had = s.state;
    if (had !== null && prior !== had) s.problems.push(`The put at ${c.n} follows a state that is not the one left at ${s.n}.`);
    if (had === null && prior !== undefined && (log.handles.get(prior) || { parts: [0] }).parts.length) s.problems.push(`The put at ${c.n} follows a state whose own put is not in this log.`);
    for (const place of Object.keys(z.value.put).sort()) {
      const pair = z.value.put[place];
      const ok = Array.isArray(pair) && pair.length === 2 && pair.every(p => Array.isArray(p) && p.length === 2 && isIndex(p[0], z.parts));
      if (!ok) { s.problems.push(`The put at ${c.n} says something unreadable of place ${JSON.stringify(place)}.`); continue; }
      const [was, now] = pair.map(([i, act]) => ({ handle: i === null ? null : z.parts[i], act }));
      const old = s.places.get(place) || { handle: null, act: 0 };
      if (old.handle !== was.handle || old.act !== was.act) s.problems.push(`The put at ${c.n} says place ${JSON.stringify(place)} held something other than the puts before it left there.`);
      if (s.places.has(place) || now.handle !== null) s.places.set(place, { place, ...now, n: c.n });
    }
    Object.assign(s, { state: c.z, n: c.n, puts: s.puts + 1 });
  }
  return {
    problems: lost,
    cores: [...cores.values()].map(s => ({
      ...s, places: [...s.places.values()].filter(p => p.handle !== null),
      emptied: [...s.places.values()].filter(p => p.handle === null).map(p => p.place),
    })),
  };
}

// Points that can be drawn, or null. The color is used only if it is a plain hex color.
function pictureOf(value) {
  if (!isObject(value) || !Array.isArray(value.points) || value.points.length === 0) return null;
  const ok = p => Array.isArray(p) && p.length >= 2 && Number.isFinite(p[0]) && Number.isFinite(p[1]);
  if (!value.points.every(ok)) return null;
  return {
    points: value.points.map(p => [p[0], p[1]]),
    color: typeof value.color === 'string' && /^#[0-9a-f]{6}$/i.test(value.color) ? value.color : null,
    size: Number.isFinite(value.size) && value.size > 0 ? value.size : 1,
  };
}

const api = { derive, outcome, functionOf, flowsOf, holding, stateAt, pictureOf, given };
if (typeof module !== 'undefined' && module.exports) module.exports = api;
else root.SkaiGraph = api;
})(typeof globalThis !== 'undefined' ? globalThis : this);
