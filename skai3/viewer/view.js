// The page. Draws what log.js parsed and graph.js derived; keeps no facts of its own.
// Log content is untrusted: it only ever enters the page as text nodes, never as markup.
'use strict';
(() => {
const { parse, short } = SkaiLog;
const { derive, flowsOf, holding, paper, indexAt, evidence, told, story, unknowns, pictureOf, functionOf, STARTED } = SkaiGraph;
const map = SkaiArchitecture;
const $ = id => document.getElementById(id);

// What a view is without a report, and without an act that names it. It is not known to have failed.
const PREPARED = 'prepared; the log does not say whether it was shown';
const TABS = ['inspect', 'who', 'paper', 'unknown', 'index'];

const S = {
  logs: (globalThis.SkaiLogs || []).slice(), at: -1, log: null, graph: null,
  step: 0, sel: null, cursor: null, back: [], tab: 'inspect',
  filter: null, search: '', flat: false, lines: true, open: new Set(), more: new Map(),
  view: 'dynamic', part: null, boundary: 'process', problemsOpen: false,
  problems: [], loose: [], rows: [], tops: [], height: 0, rowOf: new Map(),
};

// Elements

function fill(node, kids) {
  for (const k of kids.flat(Infinity)) if (k !== null && k !== undefined && k !== false) node.append(typeof k === 'object' ? k : document.createTextNode(String(k)));
  return node;
}
function set(node, props) {
  for (const [k, v] of Object.entries(props || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith('on')) node.addEventListener(k.slice(2), v);
    else if (k === 'css') for (const [p, x] of Object.entries(v)) node.style.setProperty(p, x);
    else node.setAttribute(k, v === true ? '' : String(v));
  }
  return node;
}
const el = (tag, props, ...kids) => fill(set(document.createElement(tag), props), kids);
const svg = (tag, props, ...kids) => fill(set(document.createElementNS('http://www.w3.org/2000/svg', tag), props), kids);
const show = (node, ...kids) => { node.replaceChildren(); return fill(node, kids); };
// JSON with short things kept on one line, so that a list of points can be read.
function pretty(v, pad = '') {
  const one = JSON.stringify(v), deeper = pad + '  ';
  if (one.length <= 44 || v === null || typeof v !== 'object') return one;
  if (Array.isArray(v)) return '[\n' + v.map(x => deeper + pretty(x, deeper)).join(',\n') + '\n' + pad + ']';
  return '{\n' + Object.keys(v).map(k => `${deeper}${JSON.stringify(k)}: ${pretty(v[k], deeper)}`).join(',\n') + '\n' + pad + '}';
}
const plural = (n, word, many) => `${n} ${n === 1 ? word : many || word + 's'}`;
const mono = text => el('span', { class: 'mono' }, text);
const quiet = (...kids) => el('span', { class: 'quiet' }, kids);
const none = text => el('span', { class: 'none' }, text);

// Words for handles

const cut = (s, n) => s.length > n ? s.slice(0, n) + '…' : s;
let described = new Map();
function describe(name) {
  if (described.has(name)) return described.get(name);
  const h = S.log.handles.get(name);
  let text;
  if (!h) text = 'not in this log';
  else {
    const p = pictureOf(h.value);
    text = p ? `${plural(p.points.length, 'point')}${p.color ? ', ' + p.color : ''}` : cut(JSON.stringify(h.value), 90);
    if (h.parts.length) text += ` + ${plural(h.parts.length, 'part')}`;
  }
  described.set(name, text);
  return text;
}
const valueOf = name => { const h = S.log.handles.get(name); return h ? h.value : undefined; };
function fname(f) { return f.name + (f.ambiguous ? ' ' + short(f.handle) : ''); }
const functionAt = handle => S.graph.functions.find(f => f.handle === handle) || { handle, ...functionOf(S.log, handle), ns: [] };

function mark(name) {
  if (!S.sel || S.sel.type !== 'handle') return '';
  if (S.sel.name === name) return ' whole';
  const h = S.log.handles.get(name);
  return h && h.parts.includes(S.sel.name) ? ' part' : '';
}
const chip = (name, inRow) => el('button', {
  class: 'chip' + mark(name) + (S.log.handles.has(name) ? '' : ' missing'), title: `${name}\n${describe(name)}`,
  tabindex: inRow ? -1 : null, onclick: e => { e.stopPropagation(); go({ type: 'handle', name }); },
}, short(name));
const to = (sel, ...words) => el('button', { class: 'link', onclick: e => { e.stopPropagation(); go(sel); } }, words);
const link = n => S.log.positions.has(n) ? to({ type: 'crossing', n: S.log.positions.get(n).n }, 'n ' + n) : mono(`n ${n}, not in this log`);
const isAct = n => { const g = S.graph.groupOf.get(n); return !!g && g.kind === 'act' && g.root === n; };
const gesture = n => isAct(n) ? to({ type: 'group', root: n }, 'act ' + n) : mono(`act ${n}, not in this log`);
const actorOf = n => { const f = isAct(n) && S.graph.nodes.get(n).f; return f && f.kind === 'actor' ? f.name : null; };

const WORDS = { open: 'no outcome recorded', failed: 'failed', stopped: 'stopped', lost: 'lost', refused: 'refused', denied: 'denied', unrun: 'not run', exit: 'exit not 0', signal: 'ended by a signal', error: 'error', missing: 'output not in log' };
const badge = o => el('span', { class: 'badge ' + o.status, title: `${o.field ? o.field + ' = ' : ''}${o.why}` }, o.status === 'saw' ? cut(o.why.split(':')[0], 30) : WORDS[o.status]);
const reason = o => o.field ? [badge(o), ' ', mono(JSON.stringify(o.why)), quiet(` Said by ${o.by}; read from ${o.field}.`)]
  : [badge(o), ' ', o.why, o.status === 'open' && '. Whether it had an effect cannot be known from this log.'];

function picture(marks, cls, label) {
  marks = marks.filter(Boolean);
  if (!marks.length) return null;
  let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity, pad = 4;
  for (const m of marks) { pad = Math.max(pad, m.size); for (const [x, y] of m.points) { x0 = Math.min(x0, x); x1 = Math.max(x1, x); y0 = Math.min(y0, y); y1 = Math.max(y1, y); } }
  const w = x1 - x0 + 2 * pad, h = y1 - y0 + 2 * pad;
  if (!Number.isFinite(w) || !Number.isFinite(h)) return null;
  return svg('svg', { class: cls, viewBox: `${x0 - pad} ${y0 - pad} ${w} ${h}`, role: 'img', 'aria-label': label },
    marks.map(m => svg('polyline', { points: m.points.map(p => p.join(',')).join(' '), fill: 'none', stroke: m.color || '#555555', 'stroke-width': m.size, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })));
}
// A handle's own points, or those of the things it is made of. Stops at a state and at what was lost.
function marksOf(name, seen = new Set()) {
  if (seen.has(name)) return [];
  seen.add(name);
  const h = S.log.handles.get(name);
  if (!h) return [];
  const own = pictureOf(h.value);
  if (own) return [own];
  if (h.value && typeof h.value === 'object' && ('put' in h.value || 'state' in h.value || 'lost' in h.value)) return [];
  return h.parts.flatMap(p => marksOf(p, seen));
}

// A long list, a page at a time, always saying how much is left.
function paged(key, items, one, size = 60) {
  const n = S.more.get(key) || size;
  return [items.slice(0, n).map(one), items.length > n && el('button', { onclick: () => { S.more.set(key, n + size * 5); renderPanel(); } }, `Show more (${items.length - n} not shown)`)];
}
// A long text, the start of it until asked, always saying how much there is.
function text(key, s, size = 4000) {
  const whole = s.length <= size || S.more.has(key);
  return [el('pre', {}, whole ? s : cut(s, size)), !whole && el('button', { onclick: () => { S.more.set(key, 1); renderPanel(); } }, `Show all ${s.length} characters`)];
}
const list = (key, items, one, size) => el('ul', { class: 'list' }, paged(key, items, x => el('li', {}, one(x)), size));
const facts = pairs => el('dl', { class: 'facts' }, pairs.filter(Boolean).map(([k, ...v]) => [el('dt', {}, k), el('dd', {}, v)]));

// Choosing a log

function load(i) {
  const item = S.logs[i];
  if (!item) return;
  S.at = i;
  const log = parse(item.text), old = log.version === 1;
  document.body.classList.toggle('old', old);
  Object.assign(S, { log: old ? null : log, graph: old ? null : derive(log), sel: null, cursor: null, back: [], filter: null, search: '', more: new Map(), problemsOpen: false, tab: 'inspect' });
  described = new Map();
  $('search').value = '';
  $('old').hidden = !old;
  if (old) { showOld(item); return; }
  S.step = log.lastN;
  S.problems = [...log.problems, ...S.graph.problems].sort((a, b) => a.line - b.line);
  // What stands in the file and cannot stand among the crossings: it gets rows of its own.
  S.loose = [...log.problems.filter(p => p.kind !== 'broken' && p.text !== undefined).map(p => ({ line: p.line, kind: p.kind + ' line', why: p.message, text: p.text })),
    ...log.unplaced.map(u => ({ line: u.line, kind: 'crossing not placed', why: u.why, text: JSON.stringify(u.raw) }))].sort((a, b) => a.line - b.line);
  const few = log.crossings.length <= 200;
  S.lines = few;
  S.open = new Set(few ? S.graph.groups.map(g => g.root) : []);
  $('scroll').scrollTop = 0;
  renderAll();
}
function showOld(item) {
  $('old').textContent = `${item.name} is a log of version 1 (skai3-log-v1), and this page reads version 2.`;
  $('what').textContent = '';
  renderSide();
  if (S.view === 'static') renderStatic();
}
async function openFile(file) {
  if (!file) return;
  const bytes = new Uint8Array(await file.arrayBuffer());
  const text = new TextDecoder('utf-8', { ignoreBOM: true }).decode(bytes);
  const back = new TextEncoder().encode(text);
  const same = back.length === bytes.length && back.every((b, i) => b === bytes[i]);
  S.logs.push({ name: file.name, about: 'Opened from a file', bytes: bytes.length, text, notUtf8: !same });
  load(S.logs.length - 1);
}

// Moving about

function go(sel, { push = true, tab = true, follow = true } = {}) {
  if (push && S.sel && JSON.stringify(S.sel) !== JSON.stringify(sel)) S.back.push(S.sel);
  S.sel = sel;
  if (tab) S.tab = 'inspect';
  if (sel.type === 'crossing') {
    const node = S.graph.nodes.get(sel.n);
    if (follow && node) S.open.add(node.group);
    S.cursor = 'c' + sel.n;
  }
  if (sel.type === 'group') S.cursor = 'g' + sel.root;
  if (sel.type === 'loose') S.cursor = 'l' + sel.i;
  layout();
  if (sel.type !== 'handle') reveal();
  renderRows();
  renderHead();
  renderPanel();
  $('tab').scrollTop = 0;
}
function goBack() {
  const sel = S.back.pop();
  if (sel) go(sel, { push: false });
}
function stepTo(n) {
  S.step = Math.max(0, Math.min(S.log.lastN, n));
  const c = S.log.positions.get(S.step);
  renderStep();
  if (c) go({ type: 'crossing', n: c.n }, { push: false, tab: false, follow: false });
  else { renderRows(); renderPanel(); }
}
// The paper always is that of the position in the log. This moves there, and keeps what is selected.
function showPaper(core, index) {
  const lines = S.graph.history.cores.get(core), next = lines[index + 1];
  S.step = index > 0 ? lines[index].at : next ? next.at - 1 : S.log.lastN;
  openTab('paper');
  renderStep(); renderRows();
}
function openTab(tab) { S.tab = tab; renderPanel(); $('tab').scrollTop = 0; }
function reveal() {
  const n = S.cursor && Number(S.cursor.slice(1));
  let i = S.rows.findIndex(r => r.key === S.cursor);
  if (i < 0) i = S.rowOf.has(n) && S.cursor[0] !== 'l' ? S.rowOf.get(n) : -1;
  if (i < 0) return;
  const box = $('scroll'), top = S.tops[i], bottom = top + heightOf(S.rows[i]);
  if (top < box.scrollTop) box.scrollTop = Math.max(0, top - 40);
  else if (bottom > box.scrollTop + box.clientHeight) box.scrollTop = bottom - box.clientHeight + 40;
}
function setFilter(filter) { S.filter = filter; $('scroll').scrollTop = 0; renderSide(); layout(); renderHead(); renderRows(); }
function toggle(root) { if (S.open.has(root)) S.open.delete(root); else S.open.add(root); layout(); renderRows(); }
function setView(view) {
  S.view = view;
  $('dynamic').hidden = view !== 'dynamic';
  $('static').hidden = view !== 'static';
  $('to-dynamic').setAttribute('aria-pressed', String(view === 'dynamic'));
  $('to-static').setAttribute('aria-pressed', String(view === 'static'));
  $('stamp').className = view === 'dynamic' ? 'recorded' : 'drawn';
  $('stamp').textContent = view === 'dynamic' ? 'Every row and line is worked out from this log' : 'Drawn by hand, explains, proves nothing';
  if (view === 'static') renderStatic(); else if (S.log) renderRows();
}

// Rows

const heightOf = r => r.type === 'group' || r.type === 'loose' ? 34 : 44;
const selOf = r => r.type === 'group' ? { type: 'group', root: r.g.root } : r.type === 'loose' ? { type: 'loose', i: r.i } : { type: 'crossing', n: r.c.n };

function shown(c) {
  if (S.filter && !S.filter.fs.has(c.f)) return false;
  const q = S.search.trim().toLowerCase();
  if (!q) return true;
  const f = S.graph.nodes.get(c.n).f, bare = q.replace(/^h\//, '');
  return f.name.toLowerCase().includes(q) || f.kind === q || (c.id !== null && c.id.toLowerCase().includes(q))
    || String(c.n) === q || q === 'n ' + c.n || q === '#' + c.n || c.session === q || q === 's' + c.n
    || (bare.length >= 4 && [c.f, c.x, c.z].some(h => h && h.startsWith('h/' + bare)));
}

function layout() {
  const rows = [], q = S.search.trim().toLowerCase(), filtered = S.filter || q;
  S.rowOf = new Map();
  if (S.flat) {
    for (const n of [...S.log.positions.keys()].sort((a, b) => a - b)) {
      const c = S.log.positions.get(n);
      if (!shown(c)) continue;
      if (c.n === n) { S.rowOf.set(n, rows.length); rows.push({ type: 'crossing', key: 'c' + n, c }); }
      else rows.push({ type: 'output', key: 'o' + n, c });
    }
  } else {
    for (const g of S.graph.groups) {
      const members = filtered ? g.members.filter(shown) : g.members;
      if (!members.length) continue;
      const alone = g.kind !== 'act' && g.members.length === 1, open = alone || S.open.has(g.root);
      if (!alone) {
        if (!open) for (const c of members) S.rowOf.set(c.n, rows.length);
        rows.push({ type: 'group', key: 'g' + g.root, g, open, count: members.length });
      }
      if (open) for (const c of members) { S.rowOf.set(c.n, rows.length); rows.push({ type: 'crossing', key: 'c' + c.n, c }); }
    }
  }
  if (!S.filter) S.loose.forEach((l, i) => { if (!q || l.text.toLowerCase().includes(q)) rows.push({ type: 'loose', key: 'l' + i, i }); });
  S.rows = rows;
  S.tops = [];
  let y = 0;
  for (const r of rows) { S.tops.push(y); y += heightOf(r); }
  S.height = y;
  $('canvas').style.height = y + 'px';
  S.afterLines = lanes(S.graph.after.map(e => ({ ...e })), 3);
  S.flowLines = lanes(S.graph.flows.map(e => ({ ...e })), 7);
}

// Gives each line between two visible rows a lane that is free along its length, if there is one.
function lanes(edges, count) {
  const at = [];
  for (const e of edges) {
    const a = S.rowOf.get(e.from), b = S.rowOf.get(e.to);
    if (a !== undefined && b !== undefined && a !== b) at.push(Object.assign(e, { a, b, lo: Math.min(a, b), hi: Math.max(a, b) }));
  }
  at.sort((p, q) => p.lo - q.lo || p.hi - q.hi);
  const free = new Array(count).fill(-1);
  for (const e of at) {
    let l = free.findIndex(end => end <= e.lo);
    if (l < 0) l = free.indexOf(Math.min(...free));
    free[l] = Math.max(free[l], e.hi);
    e.lane = l;
  }
  return at;
}

const isLater = r => r.type === 'loose' ? false : r.type === 'group' ? r.g.root > S.step : r.type === 'output' ? r.c.outN > S.step : r.c.n > S.step;

// What a crossing says of itself besides f, x and z.
const says = c => [c.id !== null && `id ${c.id}`, c.session !== null && c.session,
  c.delivery !== null && `${S.graph.nodes.get(c.n).f.kind === 'page' ? 'installed' : 'was shown'} view ${c.delivery}`, c.base !== null && `patch of view ${c.base}`].filter(Boolean).join(' · ');

function crossingRow(c) {
  const node = S.graph.nodes.get(c.n), known = c.z !== null, laterOut = known && c.outN > S.step;
  const f = functionAt(c.f), view = S.graph.views.get(c.n);
  return [
    el('span'),
    el('span', { class: 'n' }, c.n),
    el('span', {}, el('div', { class: 'cut' }, el('button', { class: 'link', tabindex: -1, title: 'Show on the architecture map', onclick: e => { e.stopPropagation(); toComponent(f); } }, fname(f))),
      el('div', { class: 'kind cut', title: says(c) || null, css: { 'padding-left': '4px' } }, [f.kind, says(c)].filter(Boolean).join(' · '))),
    el('span', {}, el('div', { class: 'cut' }, chip(c.x, true)), el('div', { class: 'kind cut' }, describe(c.x))),
    el('span', { class: 'quiet', 'aria-hidden': 'true' }, '→'),
    known ? el('span', { css: laterOut ? { opacity: '.38' } : null }, el('div', { class: 'cut' }, chip(c.z, true)), el('div', { class: 'kind cut' }, describe(c.z)))
      : none(STARTED),
    el('span', { class: 'gut' }),
    el('span', {},
      el('div', { class: 'cut' }, node.outcome && node.outcome.status !== 'open' && badge(node.outcome),
        view && el('span', { class: 'badge plain', title: installedWords(view) }, evidence(view).length ? 'installed' : 'prepared'),
        node.repeats.length > 0 && el('span', { class: 'badge plain', title: 'Same function, input and output at n ' + node.repeats.join(', ') }, `same as n ${cut(node.repeats.join(', '), 16)}`)),
      el('div', { class: 'kind cut' }, `entry ${c.seq}`, c.form === 'started' && known && ` · output n ${c.outN}, entry ${c.outSeq}`, c.after !== null && ` · after ${c.after}`)),
  ];
}
function groupRow(r) {
  const g = r.g, first = g.members[0], core = g.members.find(c => S.graph.nodes.get(c.n).f.kind === 'core');
  const last = [...g.members].reverse().find(c => { const v = valueOf(c.z); return S.graph.nodes.get(c.n).f.kind === 'core' && v && typeof v === 'object' && 'done' in v; });
  const f = functionAt(first.f);
  return [
    el('button', { class: 'link', tabindex: -1, 'aria-label': r.open ? 'Collapse' : 'Expand', onclick: e => { e.stopPropagation(); toggle(g.root); } }, r.open ? '▾' : '▸'),
    el('span', { class: 'cut' }, `${g.kind === 'act' ? 'act' : 'part of an action'} ${g.root}: ${fname(f)}`, core && ` → ${fname(functionAt(core.f))}`,
      el('span', { class: 'quiet', css: { 'font-weight': 400 } }, ` · ${first.z ? describe(first.z) : ''}`, last && ` · done ${cut(JSON.stringify(valueOf(last.z).done), 70)}`)),
    el('span', { class: 'small', css: { 'font-weight': 400 } }, g.outcomes.map(o => [badge(o), ' ']),
      !g.ended && !g.outcomes.some(o => o.status === 'open') && [el('span', { class: 'badge open', title: g.why }, 'end not recorded'), ' '],
      quiet(`${r.count < g.members.length ? r.count + ' of ' : ''}${plural(g.members.length, 'crossing')} · ${g.entries.length > 1 ? 'entries' : 'entry'} ${g.entries.join(', ')}`)),
  ];
}
function outputRow(c) {
  return [el('span'), el('span', { class: 'n' }, c.outN),
    el('span', { css: { 'grid-column': '3 / 5' } }, 'came out of ', link(c.n)), el('span', {}, '→'),
    el('span', {}, el('div', { class: 'cut' }, chip(c.z, true)), el('div', { class: 'kind cut' }, describe(c.z))), el('span'), el('span', { class: 'kind' }, `entry ${c.outSeq}`)];
}
function looseRow(l) {
  return [el('span'), el('span', { class: 'cut' }, `line ${l.line}, ${l.kind}: ${l.why}`), el('span', { class: 'badge missing' }, 'not among the crossings')];
}
const ROW = { group: groupRow, crossing: r => crossingRow(r.c), output: r => outputRow(r.c), loose: r => looseRow(S.loose[r.i]) };

function renderRows() {
  if (S.view !== 'dynamic') return;
  const box = $('scroll'), top = box.scrollTop, bottom = top + (box.clientHeight || 700);
  let lo = 0;
  while (lo < S.rows.length - 1 && S.tops[lo + 1] <= top - 200) lo++;
  const kids = [], here = S.log.positions.get(S.step);
  let current = null;
  for (let i = lo; i < S.rows.length && S.tops[i] < bottom + 200; i++) {
    const r = S.rows[i], selected = r.key === S.cursor;
    if (selected) current = 'row-' + r.key;
    const now = here && (r.type === 'crossing' ? r.c === here && (!S.flat || r.c.n === S.step) : r.type === 'output' ? r.c.outN === S.step : r.type === 'group' && !r.open && r.g.members.includes(here));
    kids.push(el('div', {
      id: 'row-' + r.key, role: 'option', 'aria-selected': String(selected), css: { top: S.tops[i] + 'px' },
      class: 'row ' + r.type + (selected ? ' selected' : '') + (now ? ' now' : '') + (isLater(r) ? ' later' : '') + (r.type === 'crossing' && r.c.z === null ? ' open' : ''),
      onclick: () => go(selOf(r)),
      ondblclick: r.type === 'group' ? () => toggle(r.g.root) : null,
    }, ROW[r.type](r)));
  }
  if (!S.rows.length) kids.push(el('p', { class: 'quiet', css: { padding: '14px' } },
    S.log.crossings.length ? 'No crossing matches the filter.' : 'This log holds no crossing that can be read.'));
  const layer = svg('svg', { id: 'edges', 'aria-hidden': 'true' });
  show($('canvas'), layer, kids);
  if (current) box.setAttribute('aria-activedescendant', current); else box.removeAttribute('aria-activedescendant');
  drawLines(layer, top - 200, bottom + 200);
}

function drawLines(layer, top, bottom) {
  top = Math.max(0, top);
  const box = $('canvas'), gut = box.querySelector('.gut');
  const width = box.clientWidth || 700, x = gut ? gut.offsetLeft : width * .7;
  set(layer, { width, height: Math.max(0, Math.min(bottom, S.height) - top), viewBox: `0 ${top} ${width} ${Math.max(1, Math.min(bottom, S.height) - top)}` });
  layer.style.top = top + 'px';
  const mid = i => S.tops[i] + heightOf(S.rows[i]) / 2;
  const seen = e => S.tops[e.lo] < bottom && S.tops[e.hi] > top;
  const chosen = e => S.sel && (S.sel.type === 'crossing' ? e.from === S.sel.n || e.to === S.sel.n
    : S.sel.type === 'handle' && !!e.by && e.by.some(b => b.handle === S.sel.name));
  const later = e => Math.max(e.from, e.to) > S.step;
  const line = (e, d, color, dash) => layer.append(
    svg('path', { d, fill: 'none', stroke: color, 'stroke-width': chosen(e) ? 2.2 : 1.2, 'stroke-dasharray': dash, opacity: later(e) ? .2 : chosen(e) ? 1 : .55 }));
  const arrow = (e, ax, ay, dir, color) => layer.append(
    svg('path', { d: `M${ax} ${ay}l${5 * dir} -3.5v7z`, fill: color, opacity: later(e) ? .2 : chosen(e) ? 1 : .7 }));
  for (const e of S.afterLines) {
    if (!seen(e)) continue;
    const lx = 24 - e.lane * 7, a = mid(e.a), b = mid(e.b);
    line(e, `M32 ${a + 4}H${lx}V${b - 4}H30`, 'var(--quiet)', null);
    arrow(e, 34, b - 4, -1, 'var(--quiet)');
  }
  for (const e of S.flowLines) {
    if (!seen(e) || !(S.lines || chosen(e))) continue;
    const lx = x + 13 + e.lane * 7, a = mid(e.a), b = mid(e.b);
    line(e, `M${x + 2} ${a + 5}H${lx}V${b - 5}H${x + 5}`, 'var(--flow)', '4 2');
    arrow(e, x, b - 5, 1, 'var(--flow)');
  }
}

// Around the rows

function renderSide() {
  show($('cases'), S.logs.map((l, i) => el('button', { class: 'item', 'aria-pressed': String(i === S.at), title: l.about || null, onclick: () => load(i) },
    el('div', { class: 'cut' }, l.name), l.about && el('div', { class: 'kind', css: i === S.at ? null : { display: 'none' } }, l.about))),
  !S.logs.length && el('p', { class: 'quiet' }, 'No saved logs.'));
  if (!S.log) return show($('functions'));
  const order = ['actor', 'page', 'studio', 'core', 'command', 'supervisor', 'unknown'];
  const fs = [...S.graph.functions].sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind) || (a.name < b.name ? -1 : a.name > b.name ? 1 : a.ns[0] - b.ns[0]));
  show($('functions'), fs.map(f => {
    const on = !!S.filter && S.filter.fs.has(f.handle);
    return el('button', { class: 'item cut', 'aria-pressed': String(on), title: `Show only what ${f.name} did`,
      onclick: () => setFilter(on && S.filter.fs.size === 1 ? null : { label: `${fname(f)} (${f.kind})`, fs: new Set([f.handle]) }) },
    el('span', { class: 'count' }, f.ns.length), fname(f), ' ', el('span', { class: 'kind' }, f.kind));
  }));
}

function renderStep() {
  const s = $('slider');
  s.max = S.log.lastN; s.value = S.step;
  const c = S.log.positions.get(S.step);
  $('position').textContent = `position ${S.step} of ${S.log.lastN}` + (c ? `, entry ${c.n === S.step ? c.seq : c.outSeq}` : S.step ? ', missing' : '');
  $('back-step').disabled = S.step <= 0;
  $('next-step').disabled = S.step >= S.log.lastN;
}

function renderProblems() {
  const box = $('problems'), item = S.logs[S.at], all = S.problems, n = S.more.get('problems') || 100;
  box.hidden = !all.length && !item.notUtf8;
  if (box.hidden) return;
  const kinds = k => all.filter(p => p.kind === k).length;
  show(box, el('details', { open: S.problemsOpen, ontoggle: e => { S.problemsOpen = e.target.open; } },
    el('summary', {}, `This log is not intact: ${[[kinds('torn'), 'torn line'], [kinds('damaged'), 'damaged line'], [kinds('broken'), 'contradiction']].filter(([n]) => n).map(([n, w]) => plural(n, w)).join(', ') || 'bytes that are not UTF-8'}. Nothing was repaired.`),
    item.notUtf8 && el('p', {}, 'The file has bytes that are not UTF-8. They are shown as �, so the checksum of that line cannot match.'),
    el('ul', {}, all.slice(0, n).map(p => el('li', {}, el('strong', {}, `Line ${p.line}, ${p.kind}. `), p.message, p.text !== undefined && el('div', { class: 'mono quiet' }, cut(p.text, 400))))),
    all.length > n && el('button', { onclick: () => { S.more.set('problems', n + 500); renderProblems(); } }, `Show more (${all.length - n} not shown)`),
    S.loose.length > 0 && el('p', {}, `What could not be placed is whole in the last ${plural(S.loose.length, 'row')} of the list.`)));
}

function renderHead() {
  const total = S.log.crossings.length, some = S.filter || S.search.trim() ? S.log.crossings.filter(shown).length : total;
  const open = S.log.crossings.filter(c => c.z === null).length, roots = S.graph.groups.map(g => g.root);
  show($('head'),
    el('span', {}, some < total ? el('strong', {}, `${some} of ${total} crossings`) : plural(total, 'crossing'), open > 0 && [' ', el('span', { class: 'badge open' }, `${open} without output`)]),
    S.filter && el('button', { onclick: () => setFilter(null), title: 'Clear this filter' }, `only ${S.filter.label} ×`),
    S.sel && S.sel.type === 'handle' && el('span', { class: 'cut legend' }, 'Marked: ', el('span', { class: 'chip whole' }, short(S.sel.name)), ' itself, ', el('span', { class: 'chip part' }, 'dashed'), ' handles that have it as a part'),
    el('span', { class: 'grow' }),
    el('span', { title: 'The crossing this one follows from, as the log says' }, el('span', { class: 'key' }), 'after'),
    el('span', { title: 'The same handle: from the latest output that had it to a later input. Taken from equal names; the log records no cause here. The handle for null is left out, being the same everywhere.' }, el('span', { class: 'key flow' }), 'same handle'),
    el('label', { title: 'Off: only for what is selected' }, el('input', { type: 'checkbox', checked: S.lines, onchange: e => { S.lines = e.target.checked; renderRows(); } }), 'all'),
    el('button', { onclick: () => { S.flat = !S.flat; layout(); renderHead(); reveal(); renderRows(); } }, S.flat ? 'By action' : 'In log order'),
    !S.flat && el('button', { onclick: () => { S.open = new Set(S.open.size ? [] : roots); layout(); renderHead(); renderRows(); } }, S.open.size ? 'Collapse' : 'Expand'));
}

// The panel

function renderPanel() {
  for (const t of TABS) $('tab-' + t).setAttribute('aria-selected', String(S.tab === t));
  $('back').disabled = !S.back.length;
  if (!S.log) return show($('tab'));
  const panels = { inspect: selectedPanel, who: whoPanel, paper: paperPanel, unknown: unknownPanel, index: indexPanel };
  show($('tab'), panels[S.tab]());
}
function selectedPanel() {
  const s = S.sel;
  if (!s) return overview();
  if (s.type === 'crossing') return crossingPanel(S.log.byN.get(s.n));
  if (s.type === 'group') { const g = S.graph.groupOf.get(s.root); return g.kind === 'act' ? storyPanel(story(S.log, S.graph, s.root)) : partPanel(g); }
  if (s.type === 'loose') return loosePanel(S.loose[s.i], s.i);
  return handlePanel(s.name);
}

function overview() {
  const acts = S.graph.groups.filter(g => g.kind === 'act'), landed = acts.filter(g => g.why === 'put made a state').length;
  const status = new Map();
  for (const g of acts) for (const o of g.outcomes) if (o.status !== 'saw') status.set(o.status, (status.get(o.status) || 0) + 1);
  return [
    el('h2', {}, 'This log'),
    facts([
      ['gestures', `${acts.length}. ${landed} made a state.`],
      status.size > 0 && ['in them', [...status].map(([k, n]) => [el('span', { class: 'badge ' + k }, `${WORDS[k]} ${n}`), ' '])],
      ['sessions', plural(S.graph.sessions.size, 'session'), ', ', plural(S.graph.boots.length, 'start'), ' of the supervisor'],
      ['views', plural(S.graph.views.size, 'view')],
    ]),
    el('p', {}, 'Select an act to see what became of it: what the actor was shown, what the core did, who decided, what changed and which views had it. Select a crossing for what was supplied, what acted and what came out, or a handle to find it everywhere.'),
    el('p', { class: 'quiet' }, 'Left and right step through the log, and Paper shows the state at that position. Up and down move through the rows. Enter opens an action, B goes back, / finds.'),
  ];
}

// Views and sessions in words

const how = v => v.base === null ? 'full' : ['patch of ', link(v.base)];
const installedWords = v => { const e = evidence(v)[0]; return e ? e.how === 'report' ? `installed, as the page’s report at n ${e.n} says` : `installed, as act ${e.n} says by naming it` : PREPARED; };
const status = v => evidence(v).length ? installedWords(v) : none(PREPARED);
const stateChip = (state, words = 'the paper then') => {
  const at = S.graph.history.where.get(state);
  return [chip(state), ' ', at ? el('button', { class: 'link', onclick: () => showPaper(at.core, at.index) }, words) : quiet('This log cannot say what was on the paper in it.')];
};
const viewLine = v => [link(v.n), el('span', {}, `to ${v.actor}, ${v.session}: `, how(v), '. ', status(v), '.')];

function viewFacts(v) {
  const has = told(S.graph, v);
  return [
    el('h2', {}, `View ${v.n}`),
    facts([
      ['for', `${v.actor}, session ${v.session}`, v.follow ? ', following' : ', once'],
      ['state', stateChip(v.state)],
      ['kind', how(v)],
      ['shown', status(v), '.'],
      evidence(v).length > 1 && ['said by', evidence(v).slice(0, 40).map(e => [link(e.n), ' ']), evidence(v).length > 40 && `and ${evidence(v).length - 40} more`],
    ]),
    has === null ? el('p', { class: 'note bad' }, 'What it told cannot be worked out: this log does not hold its state, or its base.')
      : [el('p', { class: 'small quiet' }, v.base === null ? `It had every place that held something, ${has.length}, in this order:` : `It had what differed from its base, ${plural(has.length, 'place')}, in order of rank:`), placeList('told' + v.n, has)],
  ];
}

const placeList = (key, places) => list(key, places, p => [
  picture(p.handle === null ? [] : marksOf(p.handle), 'thumb', 'Drawn') || el('span', { class: 'thumb' }), el('span', { class: 'mono cut', title: `${p.place}, rank ${p.rank}` }, p.place),
  p.handle === null ? quiet('empty') : chip(p.handle), el('span', { class: 'cut small quiet' }, held(p.act))], 60);
const held = act => act === 0 ? 'as before it was ever filled' : ['left so by ', gesture(act), actorOf(act) !== null && ` of ${actorOf(act)}`];

function studioEnd(c) {
  if (c.z === null) return [none(STARTED), '.'];
  const v = valueOf(c.z), o = S.graph.nodes.get(c.n).outcome;
  return [link(c.outN), ' ', o ? reason(o) : ['exit ', mono(JSON.stringify(v && v.exit)), '.']];
}
function sessionFacts(s) {
  const { graph, log } = S, views = s.views.map(n => graph.views.get(n)), shownViews = views.filter(v => evidence(v).length).length;
  const over = s.nextBoot !== null && ['The supervisor started again at ', link(s.nextBoot), ', so it was over by then.'];
  return facts([
    ['actor', s.actor === null ? none('not known: what opened it is not in this log') : s.actor],
    s.n !== null && ['opened', link(s.n), s.by === 'studio' ? ' by starting Studio' : ' on stdin'],
    ...s.events.map(e => [e.what === 'terminate' ? 'terminate' : 'seen', link(e.n), ' ', e.what === 'terminate'
      ? log.byN.get(e.n).z === null ? ['The supervisor was about to kill it: ', none(STARTED), '.'] : graph.nodes.get(e.n).outcome ? reason(graph.nodes.get(e.n).outcome) : 'The supervisor sent the signal. That is not its exit.'
      : [el('strong', {}, String(e.what)), e.why !== null && [': ', mono(String(e.why))]]]),
    s.by === 'studio' && ['came out', studioEnd(log.byN.get(s.n))],
    s.again && ['after that', 'Studio was started again as ', to({ type: 'crossing', n: graph.sessions.get(s.again).n }, s.again), '.'],
    !s.end && ['ended', none('the log does not say'), s.by === 'open' ? '. It never does for a session opened on stdin. ' : '. ', over],
    ['views', views.length ? [`${views.length}: ${shownViews} installed`, shownViews < views.length && `, ${views.length - shownViews} ${PREPARED}`, '.'] : 'none'],
    ['acts', s.acts.length ? [s.acts.slice(0, 12).map(n => [gesture(n), ' ']), s.acts.length > 12 && `and ${s.acts.length - 12} more, listed where it was opened`] : 'none'],
  ]);
}
const sessionTitle = s => `${s.name}: ${s.actor === null ? 'actor not known' : s.actor}${s.by === 'studio' ? ', in Studio' : ''}`;

function whoPanel() {
  const all = [...S.graph.sessions.values()], groups = [...S.graph.boots.map(b => [b, all.filter(s => s.boot === b.n)]), [null, all.filter(s => s.boot === null)]].filter(([b, ss]) => b || ss.length);
  return [
    el('p', { class: 'small quiet' }, 'Every session, under the start of the supervisor that it belongs to. A log never says how a supervisor ended.'),
    paged('who', groups, ([b, ss]) => [
      el('h2', {}, b ? ['Supervisor started, ', link(b.n)] : 'The start they belong to is not in this log'),
      b && el('p', { class: 'small' }, 'It read ', chip(b.configuration), '.', !ss.length && ' No session was opened.'),
      paged('who' + (b && b.n), ss, s => el('div', { class: 'card' }, el('h2', {}, sessionTitle(s)), sessionFacts(s)), 20),
    ], 20),
  ];
}

function configurationFacts(name, actor) {
  const v = valueOf(name), parts = (S.log.handles.get(name) || { parts: [] }).parts;
  if (v === null || typeof v !== 'object' || !Array.isArray(v.commands) || !Array.isArray(v.edits)) return el('p', { class: 'note bad' }, 'This configuration cannot be read in this log.');
  const mine = pair => actor === undefined || pair[0] === actor, whose = actor === undefined ? '' : ` for ${actor}`;
  const commands = v.commands.filter(mine), edits = v.edits.filter(mine);
  return facts([
    actor === undefined && ['log', mono(String(v.log))],
    actor === undefined && ['Studio is for', String(v.actor), v.studio === null ? ', and none is started' : [', program ', chip(parts[v.studio])]],
    actor === undefined && ['cores', Object.keys(v.cores || {}).map(k => [k, ' ', chip(parts[v.cores[k]]), ' '])],
    ['commands' + whose, commands.length ? commands.map(([who, i]) => [actor === undefined && who + ' ', functionOf(S.log, parts[i]).name, ' ', chip(parts[i]), ' ']) : 'none granted'],
    ['may edit' + whose, edits.length ? edits.map(([who, core]) => `${actor === undefined ? who + ' in ' : ''}${core}`).join(', ') : 'nothing that others left'],
  ]);
}

// What became of a gesture

function storyPanel(s) {
  const g = S.graph, act = S.log.byN.get(s.act), made = valueOf(s.made), marks = marksOf(s.made), view = g.views.get(s.view);
  const wrong = s.outcomes.filter(o => !['open', 'missing'].includes(o.status)), brought = s.had.filter(v => v.news !== false), had = s.had.filter(v => v.news === false);
  const said = made !== null && typeof made === 'object' ? made.undo : undefined, asked = s.steps.filter(p => p.kind === 'supervisor' && p.name === 'authority');
  return [
    el('h2', {}, `Act ${s.act} of ${s.actor === null ? 'an actor that is not in this log' : s.actor}`),
    el('p', {}, s.put ? ['It made a state at ', link(s.put.n), `. ${plural(s.had.length, 'later view')} had it, ${s.had.filter(v => v.installed.length).length} of them known to be installed.`]
      : s.ended ? 'It ended, and made no state.' : [none('Its end is not in this log'), ` ${s.why}.`]),
    s.outcomes.map(o => el('p', {}, link(o.n), ' ', reason(o))),
    facts([
      ['request id', s.id === null ? none('none recorded') : mono(s.id)],
      ['session', s.session === null ? none('none recorded') : g.sessions.get(s.session).n === null ? `${s.session}, which this log does not hold` : to({ type: 'crossing', n: g.sessions.get(s.session).n }, s.session),
        s.later !== null && [' It was recorded after the supervisor had started again at ', link(s.later), ', so it came over a later connection than the one it was made in.']],
    ]),

    el('h2', {}, 'What the actor was shown'),
    !view ? el('p', { class: 'note bad' }, s.view === null ? 'The act names no view.' : `The act names view ${s.view}, which is not in this log.`)
      : [el('p', {}, 'View ', link(s.view), ', ', how(view), ', of state ', stateChip(view.state)),
        el('p', {}, 'It was installed: the act says so, by naming the last view its page had when the gesture began.', s.shown.installed.length > 0 && [' Also said at ', s.shown.installed.slice(0, 12).map(e => [link(e.n), ' ']), s.shown.installed.length > 12 && `and ${s.shown.installed.length - 12} more`, '.'], ' That a person saw it, no log can say.')],

    el('h2', {}, 'What its scene said'),
    el('p', {}, 'Scene ', chip(s.scene)),
    s.look && Object.keys(s.look).map(k => el('p', { class: 'small' }, k + ' ', mono(cut(JSON.stringify(s.look[k]), 400)))),
    s.pending === null ? el('p', { class: 'note bad' }, 'It does not say what was pending.')
      : s.pending.length === 0 ? el('p', {}, 'Nothing was pending.')
        : [el('p', {}, 'Pending, which is what else this actor had made and saw:'),
          list('pending' + s.act, s.pending, p => [mono(cut(String(p.id), 60)), p.act === null ? none('not in this log: refused, or never arrived; it does not say which') : gesture(p.act)], 12)],

    el('h2', {}, 'What it made'),
    picture(marks, 'picture', 'What the act made, drawn'),
    el('p', {}, chip(s.made), ' ', quiet(describe(s.made)), Number.isInteger(said) && [' It names ', gesture(said), '.']),
    made !== undefined && marks.length === 0 && text('made' + s.act, pretty(made), 600),

    el('h2', {}, 'What the core did'),
    s.steps.length ? list('steps' + s.act, s.steps, stepWords, 40) : el('p', {}, none('no step of a core is recorded')),

    el('h2', {}, 'Who decided'),
    !asked.length && el('p', {}, 'Authority was not asked in this action.'),
    asked.map(p => {
      const a = p.about !== null && typeof p.about === 'object' ? p.about : {}, edit = 'edit' in a;
      return el('div', { class: 'card' },
        el('p', {}, link(p.n), edit ? ` Whether ${a.actor} may change what others left in ${a.edit}: ` : [` Ask ${a.ask}, for `, mono(JSON.stringify(a.asked) ?? '?'), ` by ${a.actor}: `],
          p.outcome ? reason(p.outcome) : p.granted !== undefined ? [el('strong', {}, 'granted'), ' ', mono(JSON.stringify(p.granted))] : 'no answer that can be read.'),
        el('p', { class: 'small' }, 'Decided from the configuration ', chip(p.configuration), p.boot === null ? '. The start that read it is not in this log.' : [', read at the start at ', link(p.boot), '. In it:']),
        configurationFacts(p.configuration, a.actor));
    }),

    el('h2', {}, 'What it changed'),
    s.put ? [el('p', {}, 'State ', stateChip(s.put.state, 'the paper after it'), ', made at ', link(s.put.n), '.'),
      list('changes' + s.act, s.put.changes, c => [el('span', { class: 'mono' }, c.place), thing(c.was), '→', thing(c.now), quiet(held(c.now.act))], 40)]
      : el('p', {}, s.ended ? `Nothing: ${s.why}.` : ['No put is recorded. ', s.why, '.'], wrong.length > 0 && ' See the outcome above.'),

    el('h2', {}, `Views that had it (${s.had.length})`),
    !s.put ? el('p', {}, s.ended ? 'It made no state, so there was nothing for a view to have.' : 'No state of it is recorded.') : [
      !s.had.length && el('p', {}, 'This log has no view of that state or a later one.'),
      brought.length > 0 && [el('p', { class: 'small quiet' }, 'Those that brought it, in full or as a patch of a view that did not have it:'), list('brought' + s.act, brought, v => viewLine(g.views.get(v.n)), 12)],
      had.length > 0 && [el('p', { class: 'small quiet' }, 'Those that continued a view which had it already:'), list('had' + s.act, had, v => viewLine(g.views.get(v.n)), 8)],
      s.unsure.length > 0 && el('p', { class: 'note bad' }, `Of ${plural(s.unsure.length, 'later view')} this log cannot say whether they had it: `, s.unsure.slice(0, 12).map(n => [link(n), ' ']), s.unsure.length > 12 && `and ${s.unsure.length - 12} more`),
    ],

    s.put && [el('h2', {}, 'What became of those places since'),
      s.since.length ? list('since' + s.act, s.since, c => [el('span', { class: 'mono' }, c.place), gesture(c.act), quiet(`of ${c.by}`), '→', thing(c.now)], 12) : el('p', {}, 'No later act in this log changed them.')],

    el('h2', {}, 'Its crossings'),
    membersList(S.graph.groupOf.get(s.act)),
  ];
}
const thing = p => p.handle === null ? quiet('empty') : chip(p.handle);

function stepWords(p) {
  const who = el('strong', {}, p.name), v = valueOf(p.came);
  const said = p.outcome ? reason(p.outcome) : null;
  if (p.kind === 'core') {
    if ('ask' in p) return [link(p.n), el('span', {}, who, ' asked for ', mono(JSON.stringify(p.ask)), p.request !== null && [' with ', chip(p.request), ' ', mono(describe(p.request))])];
    if ('done' in p) return [link(p.n), el('span', {}, who, ' was done: ', mono(cut(JSON.stringify(p.done), 300)), p.puts ? ', and puts something. ' : ', and puts nothing. ', said)];
    return [link(p.n), el('span', {}, who, ': ', said || quiet(describe(p.came)))];
  }
  if (p.kind === 'command') return [link(p.n), el('span', {}, 'command ', who, ' was started with ', chip(p.given), '. ', p.came === null ? [none(STARTED), '.'] : ['Out came ', chip(p.came), ' ', mono(cut(JSON.stringify(v), 300)), ' ', said])];
  return [link(p.n), el('span', {}, p.name === 'put' ? 'then ' : 'was answered by ', who, ': ', p.came !== null && [chip(p.came), ' '], said || mono(describe(p.came)))];
}
const membersList = g => list('g' + g.root, g.members, c => [link(c.n), fname(functionAt(c.f)), ' ', chip(c.x), '→', c.z ? chip(c.z) : none(STARTED)]);

// Part of an action whose act is not in the log.
function partPanel(g) {
  return [
    el('h2', {}, `Part of an action, from ${g.root}`),
    el('p', { class: 'note bad' }, g.orphanOf === null ? 'It does not begin with an act.' : `Its first crossing follows ${g.orphanOf}, which is not in this log. Whose act it was is not known.`),
    facts([['ended', g.ended ? `yes: ${g.why}` : [none('not in this log'), ' ', g.why]], ['entries', g.entries.join(', ')]]),
    g.outcomes.map(o => el('p', {}, link(o.n), ' ', reason(o))),
    el('h2', {}, 'Crossings'), membersList(g),
  ];
}
const loosePanel = (l, i) => [el('h2', {}, `Line ${l.line}: ${l.kind}`), el('p', { class: 'note bad' }, l.why), el('h2', {}, 'As it stands in the file'), text('loose' + i, l.text, 20000)];

function crossingPanel(c) {
  const node = S.graph.nodes.get(c.n), f = functionAt(c.f), flow = flowsOf(S.log, S.graph, c.n), g = S.graph.groupOf.get(c.n);
  const twin = S.graph.index.find(e => e.f === c.f && e.x === c.x).observed.filter(o => o.n !== c.n && o.z !== c.z);
  const session = S.graph.sessions.get('s' + c.n), view = S.graph.views.get(c.n), reported = f.kind === 'page' && S.graph.views.get(c.delivery);
  const parts = (S.log.handles.get(c.x) || { parts: [] }).parts;
  const relation = (key, title, items, side) => items.length > 0 && [el('h2', {}, title), list(key + c.n, items, e => [link(e.n), el('span', { class: 'mono quiet' }, e[side]), chip(e.handle)], 12)];
  return [
    g.kind === 'act' && el('p', {}, el('button', { onclick: () => go({ type: 'group', root: g.root }) }, `What became of act ${g.root}`)),
    el('h2', {}, `Crossing ${c.n}`),
    !shown(c) && el('p', { class: 'note' }, 'The filter hides this crossing in the list.'),
    facts([
      ['function', el('button', { class: 'link', onclick: () => toComponent(f) }, fname(f)), ` ${f.kind} `, chip(c.f)],
      ['input', chip(c.x), ' ', quiet(describe(c.x))],
      ['output', ...(c.z === null ? [none(STARTED)] : [chip(c.z), ' ', quiet(describe(c.z))])],
      node.outcome && ['outcome', reason(node.outcome)],
      ['in the log', c.form === 'whole' ? `entry ${c.seq}, line ${c.line}` : `started in entry ${c.seq}, line ${c.line}. ` + (c.outN === null ? 'No later record says what came out.' : `Its output is n ${c.outN}, entry ${c.outSeq}, line ${c.outLine}.`)],
      ['after', c.after === null ? 'none: it is not in an action after an act' : link(c.after)],
      node.followers.length > 0 && ['followed by', node.followers.map(link)],
      c.id !== null && ['request id', mono(c.id)],
      c.session !== null && ['session', S.graph.sessions.get(c.session).n === null ? `${c.session}, which this log does not hold` : to({ type: 'crossing', n: S.graph.sessions.get(c.session).n }, c.session)],
      c.delivery !== null && ['view', link(c.delivery)],
      c.base !== null && ['base', link(c.base)],
      node.repeats.length > 0 && ['repeated', 'Separate occurrences with the same function, input and output: ', node.repeats.slice(0, 40).map(link), node.repeats.length > 40 && ` and ${node.repeats.length - 40} more`],
      twin.length > 0 && ['also given', 'The same function and input, with another output or none: ', twin.slice(0, 40).map(o => link(o.n)), twin.length > 40 && ` and ${twin.length - 40} more`],
    ]),
    view && viewFacts(view),
    reported && [el('h2', {}, 'What it reports'), el('ul', { class: 'list' }, el('li', {}, viewLine(reported)))],
    session && [el('h2', {}, `Session ${sessionTitle(session)}`), sessionFacts(session),
      session.views.length > 0 && [el('h2', {}, 'Its views'), list('sv' + c.n, session.views, n => viewLine(S.graph.views.get(n)), 12)],
      session.acts.length > 0 && [el('h2', {}, 'Its acts'), list('sa' + c.n, session.acts, n => [gesture(n), quiet(describe(S.log.byN.get(n).z))], 12)]],
    f.kind === 'supervisor' && f.name === 'boot' && c.z !== null && [el('h2', {}, 'The configuration it read'), configurationFacts(c.z)],
    f.kind === 'supervisor' && f.name === 'authority' && [el('h2', {}, 'Decided from'), el('p', {}, chip(parts[0])), configurationFacts(parts[0])],
    relation('into', 'Its input came earlier out of', flow.into, 'out'),
    relation('onward', 'Its output went later into', flow.onward, 'in'),
    el('h2', {}, 'As recorded'),
    text('raw' + c.n, JSON.stringify(c.raw) + (c.rawOut ? '\n' + JSON.stringify(c.rawOut) : '')),
  ];
}

function handlePanel(name) {
  const h = S.log.handles.get(name), G = S.graph;
  const made = G.makes.get(name) || [], used = G.uses.get(name) || [], acted = G.functions.find(f => f.handle === name), at = G.history.where.get(name);
  const places = (key, title, items) => items.length > 0 && [el('h2', {}, `${title} (${items.length})`),
    list(key + name, items, m => [link(m.n), el('span', { class: 'cut' }, fname(functionAt(S.log.byN.get(m.n).f))), el('span', { class: 'mono quiet' }, m.where)], 15)];
  if (!h) return [el('h2', {}, 'Handle'), el('p', { class: 'mono' }, name), el('p', { class: 'note bad' }, 'The log names this handle, but does not hold it: the record that did is missing, damaged or was changed.'), places('m', 'Named in outputs', made), places('u', 'Named in inputs', used)];
  const own = pictureOf(h.value), marks = own ? [own] : marksOf(name);
  const holders = G.holders.get(name) || [], deep = holding(G, name);
  const direct = new Set([name, ...holders]);
  const deeper = S.log.crossings.filter(c => ![c.x, c.z].some(z => direct.has(z)) && [c.x, c.z].some(z => deep.has(z))).length;
  return [
    el('h2', {}, 'Handle'),
    el('p', { class: 'mono', css: { 'overflow-wrap': 'anywhere' } }, name),
    el('p', { class: 'quiet small' }, `Name recomputed from its value and parts. First recorded in entry ${h.seq}, line ${h.line}.`),
    at && el('p', {}, `State ${at.index} of ${at.core === null ? 'an unknown core' : 'core ' + at.core}. `, el('button', { onclick: () => showPaper(at.core, at.index) }, 'The paper in it')),
    picture(marks, 'picture', 'The points in this handle, drawn'),
    !own && marks.length > 0 && el('p', { class: 'quiet small' }, `Drawn from ${plural(marks.length, 'handle')} with points under this one.`),
    el('h2', {}, 'Value'),
    h.value !== null && typeof h.value === 'object' && typeof h.value.source === 'string'
      ? [el('pre', {}, JSON.stringify({ ...h.value, source: '(below)' }, null, 2)), el('pre', {}, h.value.source)]
      : text('json' + name, pretty(h.value)),
    el('h2', {}, `Parts (${h.parts.length})`),
    h.parts.length ? list('p' + name, h.parts.map((p, i) => [p, i]), ([p, i]) => [el('span', { class: 'quiet mono' }, i), chip(p), el('span', { class: 'cut quiet' }, describe(p))], 40) : el('p', { class: 'quiet' }, 'None.'),
    places('m', 'Came out of', made), places('u', 'Was given to', used),
    acted && [el('h2', {}, 'Acted'), el('p', {}, `As the function of ${plural(acted.ns.length, 'crossing')}. `, el('button', { onclick: () => setFilter({ label: fname(acted), fs: new Set([name]) }) }, 'Show only these'))],
    holders.length > 0 && [el('h2', {}, `Is a part of (${holders.length})`), list('h' + name, holders, p => [chip(p), el('span', { class: 'cut quiet' }, describe(p))], 15)],
    deeper > 0 && el('p', { class: 'note' }, `${plural(deeper, 'other crossing')} ${deeper === 1 ? 'has' : 'have'} it deeper inside. Walk up through what it is a part of to reach them.`),
  ];
}

function paperPanel() {
  const cores = [...S.graph.history.cores];
  return [
    el('p', { class: 'small quiet' }, `What each core’s places held at position ${S.step}, added up from the recorded outputs of put. No function was run. In order of rank, which is the order they are drawn in.`),
    !cores.length && el('p', {}, 'No state of a core is in this log.'),
    cores.map(([core, lines]) => {
      const i = indexAt(S.graph, core, S.step), line = lines[i], { places, emptied } = paper(S.graph, core, i), wrong = S.problems.filter(p => S.graph.history.problems.includes(p) && lines.slice(1, i + 1).some(l => l.n === p.n));
      return el('div', { class: 'card' },
        el('h2', {}, core === null ? 'Unknown core' : core),
        el('p', { class: 'small' },
          el('button', { disabled: i === 0, 'aria-label': 'State before', onclick: () => showPaper(core, i - 1) }, '‹'), ` state ${i} of ${lines.length - 1} `,
          el('button', { disabled: i === lines.length - 1, 'aria-label': 'State after', onclick: () => showPaper(core, i + 1) }, '›'), ' ',
          line.state !== null && chip(line.state), line.n === null ? ', before any put' : [' made at ', link(line.n), ' by ', gesture(line.act), ` of ${line.by}`]),
        wrong.slice(0, 8).map(p => el('p', { class: 'note bad' }, p.message)),
        wrong.length > 8 && el('p', { class: 'note bad' }, `${wrong.length - 8} more like these, in the list of problems.`),
        picture(places.flatMap(p => marksOf(p.handle)), 'picture tall', 'What the places held, drawn'),
        placeList('s' + core, places),
        !places.length && el('p', { class: 'quiet' }, 'Every place is empty.'),
        emptied.length > 0 && [el('p', { class: 'small quiet' }, 'Emptied:'), list('e' + core, emptied, p => [mono(p.place), quiet(held(p.act))], 8)]);
    }),
  ];
}

function unknownPanel() {
  const u = unknowns(S.log, S.graph), G = S.graph;
  const section = (title, items, one, note) => items.length > 0 && [el('h2', {}, `${title} (${items.length})`), note && el('p', { class: 'small quiet' }, note), list(title, items, one, 20)];
  return [
    el('p', { class: 'small quiet' }, 'What this log leaves open. None of it is said to have failed, and none to have gone well.'),
    section('Started; no outcome recorded', u.open, n => [link(n), el('span', {}, `${functionAt(S.log.byN.get(n).f).kind} ${fname(functionAt(S.log.byN.get(n).f))}`)], 'Each was about to be run. It may have run, in part or in whole, or not at all.'),
    section('Views prepared; the log does not say whether they were shown', u.views, n => [link(n), el('span', {}, `to ${G.views.get(n).actor}, ${G.views.get(n).session}, `, how(G.views.get(n)))]),
    section('Actions without an end', u.actions, n => [isAct(n) ? gesture(n) : link(n), el('span', {}, G.groupOf.get(n).why)]),
    section('Sessions whose end the log does not say', u.sessions, name => { const s = G.sessions.get(name); return [s.n === null ? mono(name) : to({ type: 'crossing', n: s.n }, name), el('span', {}, sessionTitle(s), s.nextBoot !== null && [', over when the supervisor started again at ', link(s.nextBoot)])]; }),
    section('Pending requests that are not in the log', u.pending, p => [gesture(p.act), mono(cut(String(p.id), 60))], 'An act said that these were on the paper. They may have been refused, or never have arrived.'),
    section('Outputs that are named and not in the log', u.missing, n => link(n)),
    section('Lines and crossings that cannot be read or placed', S.loose.map((l, i) => i), i => [to({ type: 'loose', i }, 'line ' + S.loose[i].line), el('span', {}, S.loose[i].kind)]),
    el('h2', {}, 'What no log can say'),
    el('p', {}, 'Whether lines are missing from its end, how a supervisor ended, whether a request was sent again, and whether a person saw what a page installed.'),
    el('h2', {}, `What this log does say (${u.wrong.length})`),
    el('p', { class: 'small quiet' }, 'Recorded as failed, lost, refused, stopped, denied, not run, or ended otherwise than with 0. This is known, and not missing.'),
    u.wrong.length ? list('wrong', u.wrong, o => [link(o.n), el('span', {}, reason(o))], 20) : el('p', {}, 'Nothing.'),
  ];
}

function indexPanel() {
  const all = S.graph.index.filter(e => !S.filter || S.filter.fs.has(e.f)).sort((a, b) => b.observed.length - a.observed.length || a.observed[0].n - b.observed[0].n);
  return [
    el('p', { class: 'small quiet' }, 'For each function and input, every output observed in the whole log. Worked out here, most repeated first. ', S.filter && `Only ${S.filter.label}.`),
    paged('index', all, e => el('div', { class: 'card' },
      el('div', {}, el('strong', {}, fname(functionAt(e.f))), ' ', chip(e.x), ' ', el('span', { class: 'cut quiet small' }, describe(e.x))),
      e.outputs > 1 && el('p', { class: 'note' }, `${e.outputs} different outputs for the same input.`),
      list('i' + e.f + e.x, e.observed, o => [link(o.n), '→', o.z === null ? none(STARTED) : chip(o.z)], 8))),
  ];
}

// The architecture map

function componentOf(f) {
  const has = test => map.components.find(c => (c.acts || []).some(a => a.kind === f.kind && test(a)));
  return has(a => a.name === f.name) || has(a => a.rest) || null;
}
function toComponent(f) {
  const c = componentOf(f);
  S.part = c ? c.id : null;
  S.unmapped = c ? null : f;
  setView('static');
}
const actedIn = id => S.log ? S.graph.functions.filter(f => { const c = componentOf(f); return c && c.id === id; }) : [];

const W = 164, H = 108, GX = 22, GY = 32, TOP = 24;
const px = c => 8 + c * (W + GX), py = r => TOP + r * (H + GY);

function renderStatic() {
  const lens = map.boundaries.find(b => b.id === S.boundary);
  const sideOf = id => lens.sides.findIndex(s => s.members.includes(id));
  const cards = map.components.map(c => {
    const fs = actedIn(c.id), side = sideOf(c.id);
    return el('div', { class: 'part-card' + (fs.length ? ' acted' : '') + (S.part === c.id ? ' chosen' : '') + (side >= 0 ? ' side-' + side : lens.sides.length ? ' outside-lens' : ''),
      css: { left: px(c.col) + 'px', top: py(c.row) + 'px', width: W + 'px', height: H + 'px' }, onclick: () => choose(c.id) },
    el('button', { class: 'link', css: { padding: '0', color: 'inherit', 'font-weight': 600, 'text-align': 'left' }, 'aria-pressed': String(S.part === c.id) }, c.title),
    el('div', { class: 'small', css: fs.length ? null : { '-webkit-line-clamp': '4' } }, c.does),
    fs.length > 0 && el('div', { class: 'seen' }, fs.slice(0, 4).map(f => el('button', { title: `Show the ${f.ns.length} recorded crossings of ${f.name}`, onclick: e => { e.stopPropagation(); see([f], fname(f)); } }, `${cut(f.name, 12)} ${f.ns.length}`)), fs.length > 4 && `+${fs.length - 4}`));
  });
  const cols = Math.max(...map.components.map(c => c.col)) + 1, rows = Math.max(...map.components.map(c => c.row)) + 1;
  const width = px(cols), height = py(rows);
  const unmatched = S.log ? S.graph.functions.filter(f => !componentOf(f)) : [];
  show($('map'),
    el('div', { id: 'claim' }, el('strong', {}, 'Drawn by hand, explains, proves nothing.'),
      el('div', { class: 'switch', role: 'group', 'aria-label': 'Boundary' }, map.boundaries.map(b => el('button', { 'aria-pressed': String(b.id === S.boundary), onclick: () => { S.boundary = b.id; renderStatic(); } }, b.title))),
      el('span', { class: 'small', css: { 'flex-basis': '100%' } }, lens.sides.map((s, i) => el('span', { class: 'swatch side-' + i }, s.title)), lens.text)),
    el('div', { id: 'plan', css: { width: width + 'px', height: height + 'px' } },
      map.groups.map(g => el('div', { class: 'region', css: { left: px(g.cols[0]) - 8 + 'px', top: py(g.rows[0]) - 22 + 'px', width: (g.cols[1] - g.cols[0]) * (W + GX) + W + 16 + 'px', height: (g.rows[1] - g.rows[0]) * (H + GY) + H + 29 + 'px' } }, el('span', {}, g.title))),
      callLines(width, height), cards),
    S.log && el('p', { class: 'small' }, `Solid cards acted in the log "${S.logs[S.at].name}", with their number of crossings. The rest did not act in it, or can never be the function of a crossing.`),
    unmatched.length > 0 && el('p', { class: 'note bad' }, 'Acted in this log and is not on the map: ', unmatched.map(f => `${f.name} (${f.kind}, ${f.ns.length})`).join(', ')));
  renderPart();
}

function callLines(width, height) {
  const at = new Map(map.components.map(c => [c.id, c])), layer = svg('svg', { width, height, viewBox: `0 0 ${width} ${height}`, 'aria-hidden': 'true' });
  for (const a of map.components) for (const id of a.calls) {
    const b = at.get(id);
    const near = S.part === a.id || S.part === id, dx = b.col - a.col, dy = b.row - a.row;
    let d, tip;
    if (dx === 0) {
      const down = Math.sign(dy), x = px(a.col) + W / 2;
      const y1 = py(a.row) + (down > 0 ? H : 0), y2 = py(b.row) + (down > 0 ? 0 : H);
      if (Math.abs(dy) === 1) { d = `M${x} ${y1}V${y2 - 5 * down}`; tip = [x, y2, 90 * down]; }
      else { const r = px(a.col) + W, m = r + 14, ya = py(a.row) + H * .7, yb = py(b.row) + H * .3; d = `M${r} ${ya}C${m} ${ya} ${m} ${ya} ${m} ${ya + 14 * down}V${yb - 14 * down}C${m} ${yb} ${m} ${yb} ${r + 5} ${yb}`; tip = [r, yb, 180]; }
    } else if (Math.abs(dx) > 1) { // around the cards between: along the space above its own row
      const s = Math.sign(dx), x1 = px(a.col) + (s > 0 ? W : 0), x2 = px(b.col) + (s > 0 ? 0 : W);
      const y1 = py(a.row) + 34, y2 = py(b.row) + H - 24, over = py(a.row) - 7;
      d = `M${x1} ${y1}H${x1 + 7 * s}V${over}H${x2 - 11 * s}V${y2}H${x2 - 5 * s}`; tip = [x2, y2, s > 0 ? 0 : 180];
    } else {
      const s = Math.sign(dx), x1 = px(a.col) + (s > 0 ? W : 0), x2 = px(b.col) + (s > 0 ? 0 : W);
      const y1 = py(a.row) + H / 2 + dy * 9, y2 = py(b.row) + H / 2 - dy * 9, m = (x1 + x2) / 2;
      d = `M${x1} ${y1}C${m} ${y1} ${m} ${y2} ${x2 - 5 * s} ${y2}`; tip = [x2, y2, s > 0 ? 0 : 180];
    }
    const color = near ? 'var(--accent)' : 'var(--map-line)';
    layer.append(svg('path', { d, fill: 'none', stroke: color, 'stroke-width': near ? 2.2 : 1.3 }),
      svg('path', { d: 'M0 0l-7 -4v8z', fill: color, transform: `translate(${tip[0]} ${tip[1]}) rotate(${tip[2]})` }));
  }
  return layer;
}

function choose(id) {
  S.part = id; S.unmapped = null;
  const fs = actedIn(id);
  if (fs.length) setFilter({ label: map.components.find(c => c.id === id).title, fs: new Set(fs.map(f => f.handle)) });
  renderStatic();
}
function see(fs, label) {
  setFilter({ label, fs: new Set(fs.map(f => f.handle)) });
  setView('dynamic');
}

function renderPart() {
  const c = map.components.find(c => c.id === S.part), box = $('part');
  if (S.unmapped) return show(box, el('p', {}, `${S.unmapped.name} (${S.unmapped.kind}) acted in this log and is not on the map.`));
  if (!c) return show(box, el('p', {}, 'Select a component to see what it does, what it owns and where its source is.'), el('p', { class: 'quiet' }, 'Selecting one that acted in the open log also limits the recorded view to it.'));
  const fs = actedIn(c.id), total = fs.reduce((n, f) => n + f.ns.length, 0), title = id => map.components.find(x => x.id === id).title;
  const callers = map.components.filter(x => x.calls.includes(c.id));
  const jump = id => el('button', { class: 'link', onclick: () => choose(id) }, title(id));
  show(box,
    el('h2', {}, c.title), el('p', {}, c.does),
    el('h2', {}, 'Owns'), el('p', {}, c.owns),
    c.calls.length > 0 && [el('h2', {}, 'Calls'), el('p', {}, c.calls.map(jump))],
    callers.length > 0 && [el('h2', {}, 'Called by'), el('p', {}, callers.map(x => jump(x.id)))],
    el('h2', {}, 'Source'),
    c.source === null ? el('p', { class: 'quiet' }, 'None: it is not a program of Skai.')
      : c.source.length ? c.source.map(path => el('p', { class: 'mono' }, path)) : el('p', { class: 'quiet' }, 'Not filled in: this map was drawn from the contract, and the contract does not name its file.'),
    S.log && [el('h2', {}, 'In the open log'), fs.length
      ? [el('p', {}, `${plural(total, 'crossing')}. The recorded view now shows nothing else.`), el('button', { onclick: () => see(fs, c.title) }, total === 1 ? 'See it' : 'See them')]
      : el('p', { class: 'quiet' }, c.acts ? 'Did not act.' : 'A log cannot show this component acting: it is not the function of any crossing.')]);
}

// Start

function renderAll() {
  const item = S.logs[S.at];
  $('what').textContent = `${item.name} · ${item.bytes} bytes · ${plural(S.log.entries.length, 'intact entry', 'intact entries')} · ${plural(S.log.handles.size, 'handle')}`;
  renderSide(); renderStep(); renderProblems(); layout(); renderHead(); renderRows(); renderPanel();
  if (S.view === 'static') renderStatic();
}
function moveCursor(by) {
  if (!S.rows.length) return;
  let i = S.rows.findIndex(r => r.key === S.cursor);
  if (i < 0) i = S.cursor && S.rowOf.has(Number(S.cursor.slice(1))) ? S.rowOf.get(Number(S.cursor.slice(1))) : by > 0 ? -1 : S.rows.length;
  const r = S.rows[Math.max(0, Math.min(S.rows.length - 1, i + by))];
  go(selOf(r), { follow: false });
  if (r.key !== S.cursor) { S.cursor = r.key; reveal(); renderRows(); }
}

$('to-dynamic').addEventListener('click', () => setView('dynamic'));
$('to-static').addEventListener('click', () => setView('static'));
$('slider').addEventListener('input', e => stepTo(Number(e.target.value)));
$('back-step').addEventListener('click', () => stepTo(S.step - 1));
$('next-step').addEventListener('click', () => stepTo(S.step + 1));
$('back').addEventListener('click', goBack);
$('search').addEventListener('input', e => { S.search = e.target.value; if (!S.log) return; $('scroll').scrollTop = 0; layout(); renderHead(); renderRows(); });
for (const t of TABS) $('tab-' + t).addEventListener('click', () => openTab(t));
const soon = () => { if (S.log) renderRows(); };
$('scroll').addEventListener('scroll', soon);
addEventListener('resize', soon);
// Rows are made again after a click, so the focus goes to what stays.
$('scroll').addEventListener('click', () => $('scroll').focus({ preventScroll: true }));
$('file').addEventListener('change', e => { openFile(e.target.files[0]); e.target.value = ''; });
addEventListener('dragover', e => { e.preventDefault(); document.body.classList.add('dropping'); });
addEventListener('dragleave', e => { if (!e.relatedTarget) document.body.classList.remove('dropping'); });
addEventListener('drop', e => { e.preventDefault(); document.body.classList.remove('dropping'); setView('dynamic'); openFile(e.dataTransfer.files[0]); });
addEventListener('keydown', e => {
  if (!S.log || S.view !== 'dynamic' || e.metaKey || e.ctrlKey || e.altKey) return;
  if (/^(INPUT|SELECT|TEXTAREA)$/.test(e.target.tagName)) { if (e.key === 'Escape') $('scroll').focus(); return; }
  const inRows = e.target === document.body || e.target === $('scroll');
  const act = {
    ArrowLeft: () => stepTo(S.step - 1), ArrowRight: () => stepTo(S.step + 1),
    ArrowUp: inRows && (() => moveCursor(-1)), ArrowDown: inRows && (() => moveCursor(1)),
    Enter: inRows && S.cursor && S.cursor[0] === 'g' && (() => toggle(Number(S.cursor.slice(1)))),
    b: goBack, '/': () => $('search').focus(),
  }[e.key];
  if (act) { e.preventDefault(); act(); }
});

// index.html#case=NAME&step=12&act=5&view=map&tab=paper opens there directly. n=5 is a crossing, handle=h/… a handle.
const want = new URLSearchParams(location.hash.slice(1));
renderSide();
setView('dynamic');
if (S.logs.length) {
  load(Math.max(0, S.logs.findIndex(l => l.name === want.get('case'))));
  if (S.log) {
    if (want.has('step')) stepTo(Number(want.get('step')) || 0);
    if (S.log.byN.has(Number(want.get('n')))) go({ type: 'crossing', n: Number(want.get('n')) });
    if (isAct(Number(want.get('act')))) go({ type: 'group', root: Number(want.get('act')) });
    if (S.log.handles.has(want.get('handle'))) go({ type: 'handle', name: want.get('handle') });
    if (TABS.includes(want.get('tab'))) openTab(want.get('tab'));
  }
  if (want.get('view') === 'map') setView('static');
} else renderPanel();
})();
