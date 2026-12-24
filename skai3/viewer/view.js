// The page. Draws what log.js parsed and graph.js derived; keeps no facts of its own.
// Log content is untrusted: it only ever enters the page as text nodes, never as markup.
'use strict';
(() => {
const { parse, short } = SkaiLog;
const { derive, flowsOf, holding, stateAt, pictureOf, functionOf } = SkaiGraph;
const map = SkaiArchitecture;
const $ = id => document.getElementById(id);

const S = {
  logs: (globalThis.SkaiLogs || []).slice(), at: -1, log: null, graph: null,
  step: 0, sel: null, cursor: null, back: [], tab: 'inspect',
  filter: null, search: '', flat: false, lines: true, open: new Set(), more: new Map(),
  view: 'dynamic', part: null, boundary: 'process', problemsOpen: false,
  rows: [], tops: [], height: 0, rowOf: new Map(),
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
const link = n => el('button', { class: 'link', onclick: e => { e.stopPropagation(); go({ type: 'crossing', n }); } }, 'n ' + n);
const WORDS = { open: 'no output recorded', failed: 'failed', lost: 'lost', refused: 'refused', denied: 'denied', unrun: 'not run', exit: 'exit not 0', missing: 'output not in log' };
const badge = o => el('span', { class: 'badge ' + o.status, title: `${o.field ? o.field + ' = ' : ''}${o.why}` }, WORDS[o.status]);

function picture(marks, cls, label) {
  marks = marks.filter(Boolean);
  if (!marks.length) return null;
  let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
  for (const m of marks) for (const [x, y] of m.points) { x0 = Math.min(x0, x); x1 = Math.max(x1, x); y0 = Math.min(y0, y); y1 = Math.max(y1, y); }
  const pad = Math.max(4, ...marks.map(m => m.size)), w = x1 - x0 + 2 * pad, h = y1 - y0 + 2 * pad;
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

// Choosing a log

function load(i) {
  const item = S.logs[i];
  if (!item) return;
  S.at = i;
  S.log = parse(item.text);
  S.graph = derive(S.log);
  described = new Map();
  Object.assign(S, { step: S.log.lastN, sel: null, cursor: null, back: [], filter: null, search: '', more: new Map(), problemsOpen: false, tab: 'inspect' });
  $('search').value = '';
  const few = S.log.crossings.length <= 200;
  S.lines = few;
  S.open = new Set(few ? S.graph.groups.map(g => g.root) : []);
  $('scroll').scrollTop = 0;
  renderAll();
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
function reveal() {
  const n = S.cursor && Number(S.cursor.slice(1));
  let i = S.rows.findIndex(r => r.key === S.cursor);
  if (i < 0) i = S.rowOf.has(n) ? S.rowOf.get(n) : -1;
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

const heightOf = r => r.type === 'group' ? 34 : 44;

function shown(c) {
  if (S.filter && !S.filter.fs.has(c.f)) return false;
  const q = S.search.trim().toLowerCase();
  if (!q) return true;
  const f = S.graph.nodes.get(c.n).f, bare = q.replace(/^h\//, '');
  return f.name.toLowerCase().includes(q) || f.kind === q || (c.id !== null && c.id.toLowerCase().includes(q))
    || String(c.n) === q || q === 'n ' + c.n
    || (bare.length >= 4 && [c.f, c.x, c.z].some(h => h && h.startsWith('h/' + bare)));
}

function layout() {
  const rows = [], filtered = S.filter || S.search.trim();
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
      const single = g.members.length === 1, open = single || S.open.has(g.root);
      if (!single) {
        if (!open) for (const c of members) S.rowOf.set(c.n, rows.length);
        rows.push({ type: 'group', key: 'g' + g.root, g, open, count: members.length });
      }
      if (open) for (const c of members) { S.rowOf.set(c.n, rows.length); rows.push({ type: 'crossing', key: 'c' + c.n, c }); }
    }
  }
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

const isLater = r => r.type === 'group' ? r.g.root > S.step : r.type === 'output' ? r.c.outN > S.step : r.c.n > S.step;

function crossingRow(c) {
  const node = S.graph.nodes.get(c.n), known = c.z !== null, laterOut = known && c.outN > S.step;
  const f = functionAt(c.f);
  return [
    el('span'),
    el('span', { class: 'n' }, c.n),
    el('span', {}, el('div', { class: 'cut' }, el('button', { class: 'link', tabindex: -1, title: 'Show on the architecture map', onclick: e => { e.stopPropagation(); toComponent(f); } }, fname(f))),
      el('div', { class: 'kind cut', css: { 'padding-left': '4px' } }, f.kind, c.id !== null ? ' · id ' + c.id : '')),
    el('span', {}, el('div', { class: 'cut' }, chip(c.x, true)), el('div', { class: 'kind cut' }, describe(c.x))),
    el('span', { class: 'quiet', 'aria-hidden': 'true' }, '→'),
    known ? el('span', { css: laterOut ? { opacity: '.38' } : null }, el('div', { class: 'cut' }, chip(c.z, true)), el('div', { class: 'kind cut' }, describe(c.z)))
      : el('span', { class: 'none' }, 'no output recorded'),
    el('span', { class: 'gut' }),
    el('span', {},
      el('div', { class: 'cut' }, node.outcome && node.outcome.status !== 'open' && badge(node.outcome),
        node.repeats.length > 0 && el('span', { class: 'badge plain', title: 'Same function, input and output at n ' + node.repeats.join(', ') }, `same as n ${cut(node.repeats.join(', '), 16)}`)),
      el('div', { class: 'kind cut' }, `entry ${c.seq}`, c.form === 'started' && known && ` · output n ${c.outN}, entry ${c.outSeq}`, c.after !== null && ` · after ${c.after}`)),
  ];
}
function groupRow(r) {
  const g = r.g, first = g.members[0], core = g.members.find(c => S.graph.nodes.get(c.n).f.kind === 'core');
  const last = [...g.members].reverse().find(c => { const h = c.z && S.log.handles.get(c.z); return h && S.graph.nodes.get(c.n).f.kind === 'core' && h.value && typeof h.value === 'object' && 'done' in h.value; });
  const said = last ? `done ${cut(JSON.stringify(S.log.handles.get(last.z).value.done), 70)}` : '';
  const f = functionAt(first.f);
  return [
    el('button', { class: 'link', tabindex: -1, 'aria-label': r.open ? 'Collapse' : 'Expand', onclick: e => { e.stopPropagation(); toggle(g.root); } }, r.open ? '▾' : '▸'),
    el('span', { class: 'cut' }, `${g.orphanOf !== null ? 'part of an action' : 'act'} ${g.root}: ${fname(f)}`, core && ` → ${fname(functionAt(core.f))}`,
      el('span', { class: 'quiet', css: { 'font-weight': 400 } }, ` · ${first.z ? describe(first.z) : ''}${said ? ' · ' + said : ''}`)),
    el('span', { class: 'small', css: { 'font-weight': 400 } }, g.outcomes.map(o => [badge(o), ' ']),
      !g.ended && !g.outcomes.some(o => o.status === 'open') && [el('span', { class: 'badge open', title: g.why }, 'end not recorded'), ' '],
      el('span', { class: 'quiet' }, `${r.count < g.members.length ? r.count + ' of ' : ''}${plural(g.members.length, 'crossing')} · ${g.entries.length > 1 ? 'entries' : 'entry'} ${g.entries.join(', ')}`)),
  ];
}
function outputRow(c) {
  return [el('span'), el('span', { class: 'n' }, c.outN),
    el('span', { css: { 'grid-column': '3 / 5' } }, 'came out of ', link(c.n)), el('span', {}, '→'),
    el('span', {}, el('div', { class: 'cut' }, chip(c.z, true)), el('div', { class: 'kind cut' }, describe(c.z))), el('span'), el('span', { class: 'kind' }, `entry ${c.outSeq}`)];
}

function renderRows() {
  if (S.view !== 'dynamic') return;
  const box = $('scroll'), top = box.scrollTop, bottom = top + (box.clientHeight || 700);
  let lo = 0;
  while (lo < S.rows.length - 1 && S.tops[lo + 1] <= top - 200) lo++;
  const kids = [];
  let current = null;
  for (let i = lo; i < S.rows.length && S.tops[i] < bottom + 200; i++) {
    const r = S.rows[i], selected = r.key === S.cursor;
    if (selected) current = 'row-' + r.key;
    const here = S.log.positions.get(S.step);
    const now = here && (r.type === 'crossing' ? r.c === here && (!S.flat || r.c.n === S.step) : r.type === 'output' ? r.c.outN === S.step : !r.open && r.g.members.includes(here));
    kids.push(el('div', {
      id: 'row-' + r.key, role: 'option', 'aria-selected': String(selected), css: { top: S.tops[i] + 'px' },
      class: 'row ' + r.type + (selected ? ' selected' : '') + (now ? ' now' : '') + (isLater(r) ? ' later' : '') + (r.type === 'crossing' && r.c.z === null ? ' open' : ''),
      onclick: () => go(r.type === 'group' ? { type: 'group', root: r.g.root } : { type: 'crossing', n: r.c.n }),
      ondblclick: r.type === 'group' ? () => toggle(r.g.root) : null,
    }, r.type === 'group' ? groupRow(r) : r.type === 'output' ? outputRow(r.c) : crossingRow(r.c)));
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
  const seen = e => S.tops[e.hi] <= bottom && S.tops[e.lo] >= top - 1 || (S.tops[e.lo] < bottom && S.tops[e.hi] > top);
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
  !S.logs.length && el('p', { class: 'quiet' }, 'No saved logs. Run node viewer/bundle.js LOGDIR, or open a file.'));
  if (!S.log) return;
  const order = ['actor', 'core', 'command', 'supervisor', 'unknown'];
  const fs = [...S.graph.functions].sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind) || (a.name < b.name ? -1 : a.name > b.name ? 1 : a.ns[0] - b.ns[0]));
  show($('functions'), fs.map(f => {
    const on = !!S.filter && S.filter.fs.has(f.handle);
    return el('button', { class: 'item cut', 'aria-pressed': String(on), title: `Show only what ${f.name} did`,
      onclick: () => setFilter(on && S.filter.fs.size === 1 ? null : { label: fname(f), fs: new Set([f.handle]) }) },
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
  const box = $('problems'), item = S.logs[S.at], all = S.log.problems;
  box.hidden = !all.length && !item.notUtf8;
  if (box.hidden) return;
  const kinds = k => all.filter(p => p.kind === k).length;
  show(box, el('details', { open: S.problemsOpen, ontoggle: e => { S.problemsOpen = e.target.open; } },
    el('summary', {}, `This log is not intact: ${[[kinds('torn'), 'torn line'], [kinds('damaged'), 'damaged line'], [kinds('broken'), 'contradiction']].filter(([n]) => n).map(([n, w]) => plural(n, w)).join(', ') || 'bytes that are not UTF-8'}. Nothing was repaired.`),
    item.notUtf8 && el('p', {}, 'The file has bytes that are not UTF-8. They are shown as �, so the checksum of that line cannot match.'),
    el('ul', {}, all.map(p => el('li', {}, el('strong', {}, `Line ${p.line}, ${p.kind}. `), p.message, p.text !== undefined && el('div', { class: 'mono quiet' }, cut(p.text, 400)))))));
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
  for (const t of ['inspect', 'state', 'index']) $('tab-' + t).setAttribute('aria-selected', String(S.tab === t));
  $('back').disabled = !S.back.length;
  const box = $('tab');
  if (S.tab === 'state') return show(box, statePanel());
  if (S.tab === 'index') return show(box, indexPanel());
  if (!S.sel) return show(box, el('p', {}, 'Select a crossing to see what was supplied, what acted and what came out. Select a handle to find it everywhere.'),
    el('p', { class: 'quiet' }, 'Left and right step through the log. Up and down move through the rows. Enter opens an action, B goes back, / finds.'));
  show(box, S.sel.type === 'crossing' ? crossingPanel(S.log.byN.get(S.sel.n)) : S.sel.type === 'group' ? groupPanel(S.graph.groups.find(g => g.root === S.sel.root)) : handlePanel(S.sel.name));
}

const facts = pairs => el('dl', { class: 'facts' }, pairs.filter(Boolean).map(([k, ...v]) => [el('dt', {}, k), el('dd', {}, v)]));
const reason = o => o.field ? [badge(o), ' because ', el('span', { class: 'mono' }, o.field), ' is ', el('span', { class: 'mono' }, JSON.stringify(o.why))] : [badge(o), ' ', o.status === 'open' ? 'Whether it had an effect cannot be known from this log.' : o.why];

function crossingPanel(c) {
  const node = S.graph.nodes.get(c.n), f = functionAt(c.f), flow = flowsOf(S.log, S.graph, c.n);
  const twin = S.graph.index.find(e => e.f === c.f && e.x === c.x).observed.filter(o => o.n !== c.n && o.z !== c.z);
  const relation = (key, title, list, side) => list.length > 0 && [el('h2', {}, title), el('ul', { class: 'list' }, paged(key + c.n, list, e => el('li', {}, link(e.n), el('span', { class: 'mono quiet' }, e[side]), chip(e.handle)), 12))];
  return [
    el('h2', {}, `Crossing ${c.n}`),
    !shown(c) && el('p', { class: 'note' }, 'The filter hides this crossing in the graph.'),
    facts([
      ['function', el('button', { class: 'link', onclick: () => toComponent(f) }, fname(f)), ` ${f.kind} `, chip(c.f)],
      ['input', chip(c.x), ' ', el('span', { class: 'quiet' }, describe(c.x))],
      ['output', ...(c.z === null ? [el('span', { class: 'none' }, 'no output recorded')] : [chip(c.z), ' ', el('span', { class: 'quiet' }, describe(c.z))])],
      node.outcome && ['outcome', reason(node.outcome)],
      ['in the log', c.form === 'whole' ? `entry ${c.seq}, line ${c.line}` : `started in entry ${c.seq}, line ${c.line}. ` + (c.outN === null ? 'No later record says what came out.' : `Its output is n ${c.outN}, entry ${c.outSeq}, line ${c.outLine}.`)],
      ['after', c.after === null ? 'nothing: it starts an action, or is a look' : S.log.byN.has(c.after) ? link(c.after) : `n ${c.after}, which is not in this log`],
      node.followers.length > 0 && ['followed by', node.followers.map(link)],
      c.id !== null && ['request id', el('span', { class: 'mono' }, c.id)],
      node.repeats.length > 0 && ['repeated', 'Separate occurrences with the same function, input and output: ', node.repeats.slice(0, 40).map(link), node.repeats.length > 40 && ` and ${node.repeats.length - 40} more`],
      twin.length > 0 && ['also given', 'The same function and input, with another output or none: ', twin.slice(0, 40).map(o => link(o.n)), twin.length > 40 && ` and ${twin.length - 40} more`],
    ]),
    relation('into', 'Its input came earlier out of', flow.into, 'out'),
    relation('onward', 'Its output went later into', flow.onward, 'in'),
    el('h2', {}, 'As recorded'),
    el('pre', {}, JSON.stringify(c.raw) + (c.rawOut ? '\n' + JSON.stringify(c.rawOut) : '')),
  ];
}

function groupPanel(g) {
  return [
    el('h2', {}, `Action ${g.root}`),
    facts([
      ['ended', g.ended ? `yes: ${g.why}` : el('span', { class: 'none' }, `not in this log: ${g.why}`)],
      ['entries', g.entries.join(', ')],
      g.ids.length > 0 && ['request id', el('span', { class: 'mono' }, g.ids.join(', '))],
      g.orphanOf !== null && ['note', `Its first crossing follows ${g.orphanOf}, which is not in this log.`],
    ]),
    g.outcomes.length > 0 && [el('h2', {}, 'Outcomes'), g.outcomes.map(o => el('p', {}, link(o.n), ' ', reason(o)))],
    el('h2', {}, 'Crossings'),
    el('ul', { class: 'list' }, paged('g' + g.root, g.members, c => el('li', {}, link(c.n), fname(functionAt(c.f)), ' ', chip(c.x), '→', c.z ? chip(c.z) : el('span', { class: 'none' }, 'no output recorded')))),
  ];
}

function handlePanel(name) {
  const h = S.log.handles.get(name), G = S.graph;
  const made = G.makes.get(name) || [], used = G.uses.get(name) || [], acted = G.functions.find(f => f.handle === name);
  const places = (key, title, list) => list.length > 0 && [el('h2', {}, `${title} (${list.length})`),
    el('ul', { class: 'list' }, paged(key + name, list, m => el('li', {}, link(m.n), el('span', { class: 'cut' }, fname(functionAt(S.log.byN.get(m.n).f))), el('span', { class: 'mono quiet' }, m.where)), 15))];
  if (!h) return [el('h2', {}, 'Handle'), el('p', { class: 'mono' }, name), el('p', { class: 'note bad' }, 'The log names this handle, but does not hold it: the record that did is missing, damaged or was changed.'), places('m', 'Named in outputs', made), places('u', 'Named in inputs', used)];
  const json = pretty(h.value), key = 'json' + name, whole = S.more.has(key);
  const own = pictureOf(h.value), marks = own ? [own] : marksOf(name);
  const holders = G.holders.get(name) || [], deep = holding(G, name);
  const direct = new Set([name, ...holders]);
  const deeper = S.log.crossings.filter(c => ![c.x, c.z].some(z => direct.has(z)) && [c.x, c.z].some(z => deep.has(z))).length;
  return [
    el('h2', {}, 'Handle'),
    el('p', { class: 'mono', css: { 'overflow-wrap': 'anywhere' } }, name),
    el('p', { class: 'quiet small' }, `Name recomputed from its value and parts. First recorded in entry ${h.seq}, line ${h.line}.`),
    picture(marks, 'picture', 'The points in this handle, drawn'),
    !own && marks.length > 0 && el('p', { class: 'quiet small' }, `Drawn from ${plural(marks.length, 'handle')} with points under this one.`),
    el('h2', {}, 'Value'),
    h.value !== null && typeof h.value === 'object' && typeof h.value.source === 'string'
      ? [el('pre', {}, JSON.stringify({ ...h.value, source: '(below)' }, null, 2)), el('pre', {}, h.value.source)]
      : el('pre', {}, whole ? json : cut(json, 4000)),
    !whole && json.length > 4000 && el('button', { onclick: () => { S.more.set(key, 1); renderPanel(); } }, `Show all ${json.length} characters`),
    el('h2', {}, `Parts (${h.parts.length})`),
    h.parts.length ? el('ul', { class: 'list' }, paged('p' + name, h.parts.map((p, i) => [p, i]), ([p, i]) => el('li', {}, el('span', { class: 'quiet mono' }, i), chip(p), el('span', { class: 'cut quiet' }, describe(p))), 40)) : el('p', { class: 'quiet' }, 'None.'),
    places('m', 'Came out of', made), places('u', 'Was given to', used),
    acted && [el('h2', {}, 'Acted'), el('p', {}, `As the function of ${plural(acted.ns.length, 'crossing')}. `, el('button', { onclick: () => setFilter({ label: fname(acted), fs: new Set([name]) }) }, 'Show only these'))],
    holders.length > 0 && [el('h2', {}, `Is a part of (${holders.length})`), el('ul', { class: 'list' }, paged('h' + name, holders, p => el('li', {}, chip(p), el('span', { class: 'cut quiet' }, describe(p))), 15))],
    deeper > 0 && el('p', { class: 'note' }, `${plural(deeper, 'other crossing')} ${deeper === 1 ? 'has' : 'have'} it deeper inside. Walk up through what it is a part of to reach them.`),
  ];
}

function statePanel() {
  const s = stateAt(S.log, S.step);
  return [
    el('p', { class: 'small quiet' }, `Added up from the outputs of put recorded up to position ${S.step}. No function was run.`),
    s.problems.map(p => el('p', { class: 'note bad' }, p)),
    !s.cores.length && el('p', {}, 'No put has made a state yet.'),
    s.cores.map(c => el('div', { class: 'card' },
      el('h2', {}, c.core === null ? 'Unknown core' : c.core),
      el('p', { class: 'small' }, 'state ', chip(c.state), ' made at ', link(c.n), ` · ${plural(c.puts, 'put')}`),
      c.problems.slice(0, 8).map(p => el('p', { class: 'note bad' }, p)),
      c.problems.length > 8 && el('p', { class: 'note bad' }, `${c.problems.length - 8} more like these.`),
      picture(c.places.filter(p => !p.place.startsWith('lost/')).flatMap(p => marksOf(p.handle)), 'picture', 'What the places hold, drawn'),
      el('ul', { class: 'list' }, paged('s' + c.core, c.places, p => el('li', {},
        picture(marksOf(p.handle), 'thumb', 'Drawn') || el('span', { class: 'thumb' }), el('span', { class: 'mono cut', title: p.place }, p.place), chip(p.handle),
        el('span', { class: 'cut quiet small' }, 'left by act ', S.log.byN.has(p.act) ? link(p.act) : p.act)))),
      !c.places.length && el('p', { class: 'quiet' }, 'Every place is empty.'),
      c.emptied.length > 0 && el('p', { class: 'small quiet' }, 'Emptied: ', el('span', { class: 'mono' }, cut(c.emptied.join(', '), 300))))),
  ];
}

function indexPanel() {
  const list = S.graph.index.filter(e => !S.filter || S.filter.fs.has(e.f)).sort((a, b) => b.observed.length - a.observed.length || a.observed[0].n - b.observed[0].n);
  return [
    el('p', { class: 'small quiet' }, 'For each function and input, every output observed in the whole log. Worked out here, most repeated first. ', S.filter && `Only ${S.filter.label}.`),
    paged('index', list, e => el('div', { class: 'card' },
      el('div', {}, el('strong', {}, fname(functionAt(e.f))), ' ', chip(e.x), ' ', el('span', { class: 'cut quiet small' }, describe(e.x))),
      e.outputs > 1 && el('p', { class: 'note' }, `${e.outputs} different outputs for the same input.`),
      el('ul', { class: 'list' }, paged('i' + e.f + e.x, e.observed, o => el('li', {}, link(o.n), '→', o.z === null ? el('span', { class: 'none' }, 'no output recorded') : chip(o.z)), 8)))),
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
    if (!b) continue;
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
    c.source.length ? c.source.map(s => { const [path, line] = s.split('#'); return el('p', { class: 'mono' }, el('a', { href: '../../' + path + (line ? '#' + line : ''), target: '_blank', rel: 'noopener' }, path + (line ? ' line ' + line.replace(/^L/, '') : ''))); }) : el('p', { class: 'quiet' }, 'None: it is outside this repository.'),
    c.source.length > 0 && !map.sourcesChecked && el('p', { class: 'note' }, 'Paths were written from the specification and have not been compared with the repository.'),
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
  go(r.type === 'group' ? { type: 'group', root: r.g.root } : { type: 'crossing', n: r.c.n }, { follow: false });
  if (r.key !== S.cursor) { S.cursor = r.key; reveal(); renderRows(); }
}

$('to-dynamic').addEventListener('click', () => setView('dynamic'));
$('to-static').addEventListener('click', () => setView('static'));
$('slider').addEventListener('input', e => stepTo(Number(e.target.value)));
$('back-step').addEventListener('click', () => stepTo(S.step - 1));
$('next-step').addEventListener('click', () => stepTo(S.step + 1));
$('back').addEventListener('click', goBack);
$('search').addEventListener('input', e => { S.search = e.target.value; $('scroll').scrollTop = 0; layout(); renderHead(); renderRows(); });
for (const t of ['inspect', 'state', 'index']) $('tab-' + t).addEventListener('click', () => { S.tab = t; renderPanel(); });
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

// index.html#case=NAME&step=12&n=5&view=map&tab=state opens there directly.
const want = new URLSearchParams(location.hash.slice(1));
renderSide();
setView('dynamic');
if (S.logs.length) {
  const named = S.logs.findIndex(l => l.name === want.get('case')), tour = S.logs.findIndex(l => l.name === 'sample-tour');
  load(named >= 0 ? named : tour >= 0 ? tour : 0);
  if (want.has('step')) stepTo(Number(want.get('step')) || 0);
  if (want.has('n') && S.log.byN.has(Number(want.get('n')))) go({ type: 'crossing', n: Number(want.get('n')) });
  if (S.log.handles.has(want.get('handle'))) go({ type: 'handle', name: want.get('handle') });
  if (['state', 'index'].includes(want.get('tab'))) { S.tab = want.get('tab'); renderPanel(); }
  if (want.get('view') === 'map') setView('static');
} else renderPanel();
})();
