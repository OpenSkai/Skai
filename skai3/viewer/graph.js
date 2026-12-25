// From the relations in a parsed log to what the page shows. Pure, and no DOM.
// Everything here is worked out from recorded values; `outcome` names the field it read.
(function (root) {
'use strict';

const isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v);
const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
const push = (map, key, item) => { const a = map.get(key); if (a) a.push(item); else map.set(key, [item]); };

const valueOf = (log, name) => { const h = log.handles.get(name); return h ? h.value : undefined; };
const partsOf = (log, name) => { const h = log.handles.get(name); return h ? h.parts : []; };
const field = (log, name, k) => { const v = valueOf(log, name); return isObject(v) && has(v, k) ? v[k] : undefined; };
const short = name => typeof name === 'string' ? name.slice(2, 10) : 'nothing';

// What a handle that acted is. Only ask this of an `f`: looking like one gives no power.
function functionOf(log, name) {
  const h = log.handles.get(name), v = h && h.value;
  if (isObject(v)) {
    if (typeof v.supervisor === 'string') return { kind: 'supervisor', name: v.supervisor };
    if (typeof v.core === 'string') return { kind: 'core', name: v.core };
    if (Array.isArray(v.command)) return { kind: 'command', name: typeof v.name === 'string' ? v.name : JSON.stringify(v.command) };
    if (typeof v.actor === 'string') return { kind: 'actor', name: v.actor };
    if (typeof v.page === 'string') return { kind: 'page', name: v.page };
    if (Array.isArray(v.studio)) return { kind: 'studio', name: 'Studio' };
  }
  return { kind: 'unknown', name: h ? 'not a function the format names' : 'not in this log' };
}
const isOp = (f, ...names) => f.kind === 'supervisor' && names.includes(f.name);
// Only acts have a request id, and only acts and reports name a view: that still says what a crossing is if its function was lost.
const isAct = (f, c) => f.kind === 'actor' || (f.kind === 'unknown' && c.id !== null);
const isReport = (f, c) => f.kind === 'page' || (f.kind === 'unknown' && c.id === null && c.delivery !== null);

const brief = v => { const s = typeof v === 'string' ? v : JSON.stringify(v); return s.length > 160 ? s.slice(0, 160) + '…' : s; };
const STARTED = 'started; no outcome recorded';

// How a crossing came out, the recorded field that says so, and whose words those are. An actor's own output is
// what it made, so its words mean nothing here, and a `read` may hold a place named "failed".
function outcome(log, c) {
  if (c.z === null) return { status: 'open', field: null, why: STARTED, by: null };
  const h = log.handles.get(c.z);
  if (!h) return { status: 'missing', field: null, why: 'the output is named, but its handle is not in this log', by: null };
  const f = functionOf(log, c.f), v = h.value;
  if (!isObject(v)) return null;
  const say = (status, field, x, by) => ({ status, field, why: brief(x), by });
  if (f.kind === 'core') {
    if (has(v, 'failed')) {
      return has(v, 'stopped') ? say('stopped', 'value.stopped', `${brief(v.stopped)}: ${brief(v.failed)}`, `the supervisor, which stopped core ${f.name}`)
        : say('failed', 'value.failed', v.failed, `the worker that ran core ${f.name}`);
    }
    if (isObject(v.done)) for (const k of ['lost', 'refused']) if (has(v.done, k)) return say(k, 'value.done.' + k, v.done[k], `core ${f.name}`);
  }
  if (f.kind === 'supervisor') {
    const by = `the supervisor’s ${f.name}`;
    if (isOp(f, 'authority', 'put') && has(v, 'failed')) return say('failed', 'value.failed', v.failed, by);
    if (isOp(f, 'authority') && has(v, 'denied')) return say('denied', 'value.denied', v.denied, by);
    if (isOp(f, 'terminate') && has(v, 'error')) return say('error', 'value.error', v.error, by);
    if (isOp(f, 'watch') && has(v, 'saw')) return say('saw', 'value.saw', has(v, 'why') ? `${brief(v.saw)}: ${brief(v.why)}` : v.saw, by);
  }
  if (f.kind === 'command' || f.kind === 'studio') {
    const who = f.kind === 'studio' ? 'Studio' : `command ${f.name}`;
    if (has(v, 'unrun')) return say('unrun', 'value.unrun', v.unrun, `the supervisor, about ${who}`);
    if (has(v, 'signal')) return say('signal', 'value.signal', v.signal, `the supervisor, about ${who}`);
    if (has(v, 'exit') && v.exit !== 0) return say('exit', 'value.exit', v.exit, `${who}, by its exit status`);
  }
  return null;
}

const puts = v => isObject(v) && isObject(v.put) && Object.keys(v.put).length > 0;

// Whether the log shows an action's end, as "An action ends" says.
function ending(log, members) {
  const last = members[members.length - 1], f = functionOf(log, last.f), open = members.filter(c => c.z === null).map(c => c.n);
  if (open.length) return { ended: false, why: `crossing ${open.join(', ')}: ${STARTED}` };
  if (members.length === 1 && last.after === null && !isAct(f, last)) return { ended: true, why: 'it is one crossing, and its output is recorded' };
  const v = valueOf(log, last.z);
  if (isObject(v)) {
    if (isOp(f, 'put')) return { ended: true, why: has(v, 'failed') ? 'put failed' : 'put made a state' };
    if (isOp(f, 'authority') && has(v, 'failed')) return { ended: true, why: 'authority ended it' };
    if (f.kind === 'core' && has(v, 'failed')) return { ended: true, why: has(v, 'stopped') ? 'the core was stopped' : 'the core failed' };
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
      g = { root: c.n, kind: c.after !== null ? 'part' : isAct(f, c) ? 'act' : 'single', members: [], orphanOf: c.after };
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
  const made = log.crossings.filter(c => c.z !== null).sort((a, b) => a.outN - b.outN);
  for (const c of made) spread(makes, c.z, c.n, c.outN, 'z');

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

  const graph = { nodes, groups, groupOf, after, functions: [...functions.values()], index: [...index.values()], makes, uses, holders };
  graph.flows = latestFlows(log, graph);
  graph.history = histories(log, made);
  Object.assign(graph, presence(log, graph));
  graph.problems = [...graph.history.problems, ...contradictions(log, graph)].sort((a, b) => a.line - b.line || a.n - b.n);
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
      const list = graph.makes.get(name) || [], end = known(list, c.n);
      let i = end - 1;
      while (i >= 0 && !list[i].whole) i--;
      const from = list[i < 0 ? end - 1 : i];
      if (!from) continue;
      const use = graph.uses.get(name).find(u => u.n === c.n);
      const key = from.n + ' ' + c.n;
      if (!pairs.has(key)) pairs.set(key, { from: from.n, to: c.n, by: [] });
      pairs.get(key).by.push({ handle: name, out: from.where, in: use.where });
    }
  }
  return [...pairs.values()];
}

// How many of a list, ordered by `at`, were known before position n.
function known(list, n) {
  let lo = 0, hi = list.length;
  while (lo < hi) { const mid = (lo + hi) >> 1; if (list[mid].at < n) lo = mid + 1; else hi = mid; }
  return lo;
}

// Every relation of one crossing's handles to others, for the inspector.
function flowsOf(log, graph, n) {
  const c = log.byN.get(n), into = [], onward = [];
  for (const name of given(log, c.x)) {
    if (isNothing(log, name)) continue;
    const list = graph.makes.get(name) || [];
    for (const m of list.slice(0, known(list, c.n))) into.push({ handle: name, n: m.n, out: m.where });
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

// States

const isIndex = (i, parts) => i === null || (Number.isInteger(i) && i >= 0 && i < parts.length);

// Each core's states in order, from nothing but the recorded outputs of `put`.
//   cores: core name → [{ index, state, n, at, act, by, changes: [{ place, was, now }] }], the first being the state before any put
//   where: state → { core, index }
// A state is of the core whose first state is under it, or else of the core that ran in its action. The name is null if neither is in the log.
function histories(log, made) {
  const cores = new Map(), where = new Map(), held = new Map(), roots = new Map(), problems = [];
  const complain = (c, message) => problems.push({ kind: 'broken', line: c.outLine, n: c.n, message });

  const rootOf = name => {
    const path = [];
    let at = name, found;
    while (at !== undefined) {
      if (roots.has(at)) { found = roots.get(at); break; }
      path.push(at);
      const h = log.handles.get(at);
      if (!h) break;
      if (!h.parts.length) { if (typeof field(log, at, 'state') === 'string') found = at; break; }
      at = h.parts[0];
    }
    for (const p of path) roots.set(p, found);
    return found;
  };
  const ranIn = c => {
    while (c && functionOf(log, c.f).kind !== 'core') c = log.byN.get(c.after);
    return c ? functionOf(log, c.f).name : null;
  };
  const enter = c => {
    const first = rootOf(c.z), core = first === undefined ? ranIn(c) : field(log, first, 'state');
    if (!cores.has(core)) {
      cores.set(core, [{ index: 0, state: first === undefined ? null : first, n: null, at: 0, act: 0, by: null, changes: [] }]);
      if (first !== undefined) where.set(first, { core, index: 0 });
      held.set(core, new Map());
    }
    return core;
  };

  for (const c of made) {
    const f = functionOf(log, c.f);
    if (isOp(f, 'look') && rootOf(c.z) !== undefined) enter(c);
    if (!isOp(f, 'put') || field(log, c.z, 'failed') !== undefined) continue;
    const z = log.handles.get(c.z);
    if (!z || !isObject(z.value) || !isObject(z.value.put)) { complain(c, `The put at ${c.n} has no readable state as its output. What it changed is not known.`); continue; }
    const core = enter(c), lines = cores.get(core), places = held.get(core), last = lines[lines.length - 1];
    if (core === null) complain(c, `The state made at ${c.n} is of a core that this log does not name.`);
    if (!where.has(z.parts[0])) complain(c, `The put at ${c.n} follows a state that this log does not show the making of. What changed before it is not known.`);
    else if (z.parts[0] !== last.state) complain(c, `The put at ${c.n} follows a state that is not the one ${last.n === null ? 'the core began with' : 'left at ' + last.n}.`);
    const changes = [];
    for (const place of Object.keys(z.value.put).sort()) {
      const pair = z.value.put[place];
      const ok = Array.isArray(pair) && pair.length === 2 && pair.every(p => Array.isArray(p) && p.length === 2 && isIndex(p[0], z.parts));
      if (!ok) { complain(c, `The put at ${c.n} says something unreadable of place ${JSON.stringify(place)}.`); continue; }
      const [was, now] = pair.map(([i, act]) => ({ handle: i === null ? null : z.parts[i], act }));
      const old = places.get(place) || { handle: null, act: 0 };
      if (old.handle !== was.handle || old.act !== was.act) complain(c, `The put at ${c.n} says place ${JSON.stringify(place)} held something other than the puts before it left there.`);
      places.set(place, now);
      changes.push({ place, was, now });
    }
    where.set(c.z, { core, index: lines.length });
    lines.push({ index: lines.length, state: c.z, n: c.n, at: c.outN, act: z.value.act, by: z.value.by, changes });
  }
  return { cores, where, problems };
}

// What a core's places held in its state number `index`, in order of rank. `act` is the act that left a place so.
function paper(graph, core, index) {
  const places = new Map(), ranks = new Map();
  for (const line of (graph.history.cores.get(core) || []).slice(1, index + 1)) {
    for (const { place, now } of line.changes) { // in canonical key order, as ranks are given
      if (now.handle !== null && !ranks.has(place)) ranks.set(place, ranks.size);
      places.set(place, now);
    }
  }
  const all = [...ranks].map(([place, rank]) => ({ place, rank, ...places.get(place) }));
  return { places: all.filter(p => p.handle !== null), emptied: all.filter(p => p.handle === null) };
}

// The number of the state that a core was in at a position of the log.
const indexAt = (graph, core, step) => { const lines = graph.history.cores.get(core); let i = lines.length - 1; while (i > 0 && lines[i].at > step) i--; return i; };

// Whether `state` is `earlier` or came after it, or null if this log cannot say.
function includes(graph, state, earlier) {
  const a = graph.history.where.get(state), b = graph.history.where.get(earlier);
  return a && b ? a.core === b.core && a.index >= b.index : null;
}

// Boots, sessions and views

const bootBefore = (boots, n) => { let found = null; for (const b of boots) if (b.n < n) found = b; return found; };

//   boots:    [{ n, configuration }]
//   sessions: name → { name, n, by: 'studio'|'open'|null, actor, configuration, boot, nextBoot, views, acts, reports, events, end, again }
//             `by` is null if the crossing that opened it is not in this log; `end` is null if the log does not say how it ended
//   views:    n → { n, session, actor, follow, state, base, core, index, reports, named }
//   ids:      request id → the act that has it
function presence(log, graph) {
  const boots = [], sessions = new Map(), views = new Map(), ids = new Map();
  const session = name => {
    if (!sessions.has(name)) sessions.set(name, { name, n: null, by: null, actor: null, configuration: null, boot: null, nextBoot: null, views: [], acts: [], reports: [], events: [], end: null, again: null });
    return sessions.get(name);
  };
  for (const c of log.crossings) {
    const f = graph.nodes.get(c.n).f, of = c.session === null ? null : session(c.session), view = views.get(c.delivery);
    if (isOp(f, 'boot')) boots.push({ n: c.n, configuration: c.z });
    if (f.kind === 'studio' || isOp(f, 'session')) {
      const boot = bootBefore(boots, c.n);
      Object.assign(session('s' + c.n), { n: c.n, by: f.kind === 'studio' ? 'studio' : 'open', actor: field(log, c.x, 'to') ?? null, configuration: partsOf(log, c.x)[0] ?? null, boot: boot && boot.n });
    }
    if (isOp(f, 'look')) {
      const at = graph.history.where.get(c.z);
      views.set(c.n, { n: c.n, session: c.session, actor: field(log, c.x, 'to') ?? null, follow: field(log, c.x, 'follow') ?? null, state: c.z, base: c.base,
        core: at ? at.core : null, index: at ? at.index : null, reports: [], named: [] });
      if (of) of.views.push(c.n);
    }
    if (isReport(f, c)) {
      if (of) of.reports.push(c.n);
      if (view) view.reports.push(c.n);
    }
    if (isAct(f, c)) {
      if (of) of.acts.push(c.n);
      if (view) view.named.push(c.n);
      if (c.id !== null && !ids.has(c.id)) ids.set(c.id, c.n);
    }
    if (of && isOp(f, 'watch')) of.events.push({ n: c.n, what: field(log, c.z, 'saw') ?? null, why: field(log, c.z, 'why') ?? null });
    if (of && isOp(f, 'terminate')) of.events.push({ n: c.n, what: 'terminate', why: null });
  }
  const studios = [...sessions.values()].filter(s => s.by === 'studio');
  for (const s of sessions.values()) if (s.n !== null) s.nextBoot = (boots.find(b => b.n > s.n) || { n: null }).n;
  studios.forEach((s, i) => {
    const came = log.byN.get(s.n).outN, gone = s.events.find(e => e.what === 'disconnected'), next = studios[i + 1];
    if (came !== null || gone) s.end = { disconnected: gone ? gone.n : null, came };
    if (next && next.boot === s.boot) s.again = next.name;
  });
  return { boots, sessions, views, ids };
}

// The evidence that a view was installed. None means that the log does not say, and not that it was not.
const evidence = view => [...view.reports.map(n => ({ n, how: 'report' })), ...view.named.map(n => ({ n, how: 'act' }))].sort((a, b) => a.n - b.n);

// What a view told a page, in order of rank: every place that holds something, or for a patch every place that
// holds another handle than in its base. Null if this log does not have what is needed to say.
function told(graph, view) {
  if (view.index === null) return null;
  const now = paper(graph, view.core, view.index);
  if (view.base === null) return now.places;
  const base = graph.views.get(view.base);
  if (!base || base.index === null || base.core !== view.core) return null;
  const before = new Map(paper(graph, view.core, base.index).places.map(p => [p.place, p.handle]));
  return [...now.places, ...now.emptied].sort((a, b) => a.rank - b.rank).filter(p => (before.get(p.place) ?? null) !== p.handle);
}

// Where intact lines say what the format does not allow, or what other lines contradict.
function contradictions(log, graph) {
  const out = [], { nodes, views, sessions, boots } = graph;
  let early = false;
  for (const c of log.crossings) {
    const { f } = nodes.get(c.n), act = isAct(f, c), parts = partsOf(log, c.x);
    const complain = message => out.push({ kind: 'broken', line: c.line, n: c.n, message });

    if (f.kind === 'unknown' && log.handles.has(c.f)) complain(`What acted at ${c.n} is ${f.name}.`);
    if (c.form === 'started' && !['command', 'studio', 'unknown'].includes(f.kind) && !isOp(f, 'terminate')) complain(`Crossing ${c.n} is written as about to be run, and is of ${f.kind} ${f.name}.`);
    if (act && c.after !== null) complain(`Crossing ${c.n} is an act and says it follows from ${c.after}.`);
    if (act && [c.id, c.session, c.delivery].includes(null)) complain(`The act at ${c.n} does not have a request id, a session and a view.`);
    if (!act && c.id !== null) complain(`Crossing ${c.n} has a request id and is not an act.`);
    if (c.base !== null && !isOp(f, 'look')) complain(`Crossing ${c.n} has a base and is not a view.`);
    if (c.delivery !== null && !act && !isReport(f, c)) complain(`Crossing ${c.n} names a view, and is neither an act nor a report.`);
    if (act && c.id !== null && graph.ids.get(c.id) !== c.n) complain(`The request id of act ${c.n} is that of act ${graph.ids.get(c.id)} already.`);

    const s = c.session === null ? null : sessions.get(c.session);
    if (s && (s.n === null || s.n >= c.n)) complain(`Crossing ${c.n} is of session ${JSON.stringify(c.session)}, and this log does not hold what opened it.`);
    else if (s) {
      const who = isOp(f, 'look') ? field(log, c.x, 'to') : ['actor', 'page'].includes(f.kind) ? f.name : s.actor;
      if (who !== s.actor) complain(`Crossing ${c.n} is of ${JSON.stringify(who)}, and its session ${s.name} is of ${JSON.stringify(s.actor)}.`);
      if (isOp(f, 'watch', 'terminate') && c.x !== log.byN.get(s.n).f) complain(`Crossing ${c.n} is about something else than session ${s.name} started.`);
    }

    if (c.delivery !== null) {
      const v = views.get(c.delivery), state = act ? parts[0] : c.z;
      if (!v || v.n >= c.n) complain(`Crossing ${c.n} names view ${c.delivery}, which this log does not hold.`);
      else {
        if (v.session !== c.session) complain(`Crossing ${c.n} is of session ${c.session}, and view ${v.n} that it names was prepared for ${v.session}.`);
        if (state !== v.state) complain(`Crossing ${c.n} says that view ${v.n} was of state ${short(state)}, and it is of ${short(v.state)}.`);
        if (!act && c.x !== log.byN.get(v.n).x) complain(`The report at ${c.n} has another input than view ${v.n}.`);
      }
    }
    if (c.base !== null && isOp(f, 'look')) {
      const v = views.get(c.base);
      if (!v || v.n >= c.n) complain(`View ${c.n} continues view ${c.base}, which this log does not hold.`);
      else {
        if (v.session !== c.session) complain(`View ${c.n} continues view ${v.n}, which was prepared for another session.`);
        if (parts[1] !== v.state) complain(`View ${c.n} says its base was of state ${short(parts[1])}, and view ${v.n} is of ${short(v.state)}.`);
        if (!evidence(v).some(e => e.n < c.n)) complain(`View ${c.n} continues view ${v.n}, and nothing before it says that one was installed.`);
      }
    }

    if (isOp(f, 'look') && c.z !== null && parts[0] !== c.z) complain(`View ${c.n} was to be of state ${short(parts[0])}, and is of ${short(c.z)}.`);
    if (isOp(f, 'put')) {
      const root = graph.groupOf.get(c.n), made = valueOf(log, c.z);
      if (root.kind === 'act' && field(log, c.x, 'act') !== root.root) complain(`The put at ${c.n} is in the action of act ${root.root}, and was given act ${brief(field(log, c.x, 'act') ?? null)}.`);
      if (isObject(made) && has(made, 'put')) {
        if (partsOf(log, c.z)[0] !== parts[0]) complain(`The put at ${c.n} was given state ${short(parts[0])}, and what it made follows ${short(partsOf(log, c.z)[0])}.`);
        if (['act', 'by'].some(k => made[k] !== field(log, c.x, k))) complain(`The put at ${c.n} was given another act or actor than the state it made names.`);
      }
    }

    const boot = bootBefore(boots, c.n);
    if (!boot && !early && !isOp(f, 'boot')) { early = true; complain(`Nothing before crossing ${c.n} says that a supervisor started.`); }
    if ((isOp(f, 'authority', 'session') || f.kind === 'studio') && boot && parts[0] !== boot.configuration) complain(`Crossing ${c.n} has another configuration than the start at ${boot.n} read.`);

    const prior = c.after === null ? null : log.byN.get(c.after);
    if (!prior) continue;
    const before = nodes.get(prior.n).f, asked = partsOf(log, prior.z)[1];
    if (f.kind === 'core' && [prior.f, prior.x, prior.z].some((h, i) => h !== parts[i + 1])) complain(`Core ${f.name} was told at ${c.n} of something else than crossing ${prior.n}, which it follows.`);
    if (f.kind !== 'core' && before.kind === 'core' && field(log, prior.z, 'ask') !== undefined && parts[1] !== asked) complain(`Crossing ${c.n} was given another request than core ${before.name} made at ${prior.n}.`);
    if (f.kind === 'command' && c.x !== partsOf(log, prior.x)[1]) complain(`Command ${f.name} was given at ${c.n} something else than the request that was granted at ${prior.n}.`);
  }
  return out;
}

// What became of one gesture: everything the log says about the action of act n, from the view it began with
// to the views that had what it made.
function story(log, graph, n) {
  const act = log.byN.get(n), g = graph.groupOf.get(n), { views, sessions, ids, history, nodes, boots } = graph;
  const scene = valueOf(log, act.x), session = sessions.get(act.session) || null, view = views.get(act.delivery) || null, boot = bootBefore(boots, n);

  const steps = g.members.slice(1).map(c => {
    const { f, outcome } = nodes.get(c.n), v = valueOf(log, c.z), step = { n: c.n, kind: f.kind, name: f.name, given: c.x, came: c.z, outcome };
    if (f.kind === 'core' && isObject(v)) {
      if (has(v, 'ask')) Object.assign(step, { ask: v.ask, request: partsOf(log, c.z)[1] ?? null });
      if (has(v, 'done')) Object.assign(step, { done: v.done, puts: puts(v) });
    }
    if (isOp(f, 'authority')) {
      const b = bootBefore(boots, c.n);
      Object.assign(step, { about: valueOf(log, c.x), configuration: partsOf(log, c.x)[0] ?? null, boot: b && b.n });
      if (isObject(v) && has(v, 'granted')) step.granted = v.granted;
    }
    return step;
  });

  let line = null, core = null;
  for (const c of g.members) {
    const at = isOp(nodes.get(c.n).f, 'put') && c.z !== null && history.where.get(c.z);
    if (at) { core = at.core; line = history.cores.get(core)[at.index]; }
  }
  const had = [], unsure = [], since = [];
  if (line) {
    for (const v of views.values()) {
      if (v.n < line.at) continue;
      const it = includes(graph, v.state, line.state);
      if (it === null) unsure.push(v.n);
      if (!it) continue;
      const base = views.get(v.base), before = base ? includes(graph, base.state, line.state) : null;
      // `news`: whether this view brought it, or continues one that had it. Null if the base is not in this log.
      had.push({ n: v.n, session: v.session, actor: v.actor, base: v.base, exact: v.state === line.state, news: v.base === null ? true : before === null ? null : !before, installed: evidence(v) });
    }
    const places = new Set(line.changes.map(ch => ch.place));
    for (const l of history.cores.get(core).slice(line.index + 1)) for (const ch of l.changes) if (places.has(ch.place)) since.push({ place: ch.place, act: l.act, by: l.by, put: l.n, now: ch.now });
  }

  return {
    act: n, id: act.id, actor: nodes.get(n).f.kind === 'actor' ? nodes.get(n).f.name : null, made: act.z, scene: act.x, session: act.session, view: act.delivery,
    shown: view && { state: view.state, base: view.base, core: view.core, index: view.index, installed: evidence(view).filter(e => e.n !== n) },
    look: isObject(scene) && isObject(scene.scene) ? scene.scene : null,
    pending: isObject(scene) && Array.isArray(scene.pending) ? scene.pending.map(id => ({ id, act: ids.get(id) ?? null })) : null,
    // A session belongs to one start of the supervisor: an act recorded in another came over a later connection.
    later: session && session.n !== null && boot && session.boot !== boot.n ? boot.n : null,
    steps, ended: g.ended, why: g.why, outcomes: g.outcomes,
    put: line && { n: line.n, state: line.state, core, index: line.index, changes: line.changes },
    had, unsure, since,
  };
}

// What this log leaves open, and what it says went wrong. Nothing is in both.
function unknowns(log, graph) {
  const pending = [], outcomeOf = c => graph.nodes.get(c.n).outcome;
  for (const c of log.crossings) {
    const ids = isAct(graph.nodes.get(c.n).f, c) ? field(log, c.x, 'pending') : null;
    if (Array.isArray(ids)) for (const id of ids) if (!graph.ids.has(id)) pending.push({ act: c.n, id });
  }
  return {
    views: [...graph.views.values()].filter(v => !evidence(v).length).map(v => v.n),
    open: log.crossings.filter(c => c.z === null).map(c => c.n),
    missing: log.crossings.filter(c => (outcomeOf(c) || {}).status === 'missing').map(c => c.n),
    actions: graph.groups.filter(g => !g.ended && !g.members.some(c => c.z === null)).map(g => g.root),
    sessions: [...graph.sessions.values()].filter(s => !s.end).map(s => s.name),
    pending,
    wrong: log.crossings.map(c => ({ n: c.n, ...outcomeOf(c) })).filter(o => o.status && !['open', 'missing', 'saw'].includes(o.status)),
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

const api = { derive, outcome, functionOf, flowsOf, holding, paper, indexAt, includes, evidence, told, story, unknowns, pictureOf, given, STARTED };
if (typeof module !== 'undefined' && module.exports) module.exports = api;
else root.SkaiGraph = api;
})(typeof globalThis !== 'undefined' ? globalThis : this);
