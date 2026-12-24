'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs'), os = require('node:os'), path = require('node:path');
const L = require('./log.js'), G = require('./graph.js');
const { Writer, lineOf, tour, damaged, busy } = require('./test-writer.js');
const { bundle, script } = require('./bundle.js');

const read = text => { const log = L.parse(text); return { log, graph: G.derive(log) }; };
const plain = ({ log, graph }) => JSON.stringify([log.crossings, log.problems, graph.groups, graph.after, graph.flows, graph.index, G.stateAt(log, log.lastN)],
  (k, v) => v instanceof Map ? [...v] : v);
// Rewrites one entry, with a right checksum again.
function rewrite(text, seq, change) {
  const lines = text.split('\n'), body = JSON.parse(lines[seq].slice(65));
  change(body);
  lines[seq] = lineOf(body).trimEnd();
  return lines.join('\n');
}

test('SHA-256 agrees with node on every length around the block edges, and on UTF-8', () => {
  for (let i = 0; i < 200; i++) assert.equal(L.sha256('a'.repeat(i)), crypto.createHash('sha256').update('a'.repeat(i)).digest('hex'));
  for (const s of ['é', '漢字', '🖊️ pencil', 'x'.repeat(100000)]) assert.equal(L.sha256(s), crypto.createHash('sha256').update(s).digest('hex'));
});

test('canonical JSON: key order by UTF-16, numbers as ECMAScript, -0 as 0, no lone surrogates', () => {
  assert.equal(L.canonical({ '\u20ac': 1, '\r': 2, '\ufb33': 3, 1: 4, '\ud83d\ude00': 5, '\u0080': 6, 'ö': 7 }),
    '{"\\r":2,"1":4,"\u0080":6,"ö":7,"€":1,"😀":5,"\ufb33":3}');
  assert.equal(L.canonical([1e21, 1e-7, 0.1, -0, 333333333.33333329]), '[1e+21,1e-7,0.1,0,333333333.3333333]');
  assert.throws(() => L.canonical('\ud800'));
  assert.throws(() => L.canonical(Infinity));
  assert.equal(L.nameOf({ value: -0, parts: [] }), L.nameOf({ value: 0, parts: [] }));
});

test('the same log gives the same relations', () => {
  const text = tour().text;
  assert.equal(plain(read(text)), plain(read(text)));
  assert.equal(plain(read(damaged())), plain(read(damaged())));
});

test('every crossing of the log is in the graph once, and nothing else is', () => {
  for (const text of [tour().text, busy(100).text]) {
    const { log, graph } = read(text);
    assert.deepEqual(log.problems, []);
    // Read again here without the parser.
    const recorded = text.trimEnd().split('\n').slice(1).flatMap(l => JSON.parse(l.slice(65)).crossings);
    const outputs = new Map(recorded.filter(c => 'of' in c).map(c => [c.of, c]));
    const expected = recorded.filter(c => !('of' in c)).map(c => ({
      n: c.n, f: c.f, x: c.x, z: c.z ?? outputs.get(c.n)?.z ?? null, after: c.after ?? null, id: c.id ?? null }));
    const drawn = graph.groups.flatMap(g => g.members).sort((a, b) => a.n - b.n)
      .map(({ n, f, x, z, after, id }) => ({ n, f, x, z, after, id }));
    assert.deepEqual(drawn, expected);
    assert.deepEqual([...graph.nodes.keys()].sort((a, b) => a - b), expected.map(c => c.n));
    assert.deepEqual(graph.after, expected.filter(c => c.after !== null).map(c => ({ from: c.after, to: c.n })));
    assert.equal(log.positions.size, recorded.length);
  }
});

test('every handle line joins an output to a later input that has the same handle', () => {
  const { log, graph } = read(tour().text);
  const under = (name, where) => where.includes('parts') ? log.handles.get(name).parts[Number(where.match(/\d+/)[0])] : name;
  assert.ok(graph.flows.length > 0);
  for (const e of graph.flows) {
    const a = log.byN.get(e.from), b = log.byN.get(e.to);
    assert.ok(a.outN < b.n);
    for (const w of e.by) {
      assert.equal(under(a.z, w.out), w.handle);
      assert.equal(under(b.x, w.in), w.handle);
    }
  }
});

test('repeated crossings are separate, and each says which others are the same', () => {
  const { graph } = read(tour().text);
  assert.deepEqual(graph.nodes.get(2).repeats, [5]);
  assert.deepEqual(graph.nodes.get(5).repeats, [2]);
  assert.deepEqual(graph.nodes.get(3).repeats, [6]);
  assert.deepEqual(graph.nodes.get(4).repeats, [], 'the two puts differ');
  const c = graph.nodes.get(3).crossing;
  assert.deepEqual(graph.index.find(e => e.f === c.f && e.x === c.x).observed.map(o => o.n), [3, 6]);
});

test('a crossing without output stays without one; a finished command has both positions', () => {
  const { log, graph } = read(tour().text);
  const commands = log.crossings.filter(c => G.functionOf(log, c.f).kind === 'command');
  assert.equal(commands.length, 2);
  const [done, open] = commands;
  assert.equal(done.form, 'started');
  assert.ok(done.outN > done.n + 1 && done.outSeq > done.seq);
  assert.equal(open.z, null);
  assert.equal(graph.nodes.get(open.n).outcome.status, 'open');
  assert.deepEqual(graph.index.find(e => e.x === open.x && e.f === open.f).observed, [{ n: open.n, z: null }]);
  const g = graph.groups.find(g => g.members.includes(open));
  assert.equal(g.ended, false);
  assert.equal(graph.groups.filter(g => !g.ended).length, 1);
  // What came out later is not known at an earlier step.
  assert.equal(G.stateAt(log, done.n).cores.some(c => c.core === 'outbox'), false);
});

test('outcomes name the field they were read from, and only where that field has a meaning', () => {
  const { log, graph } = read(tour().text);
  const seen = graph.groups.flatMap(g => g.outcomes.map(o => [o.status, o.field]));
  assert.deepEqual(seen, [['lost', 'value.done.lost'], ['refused', 'value.done.refused'], ['denied', 'value.denied'],
    ['refused', 'value.done.refused'], ['failed', 'value.failed'], ['open', null]]);
  const w = new Writer();
  w.cross(w.actor('ai'), w.look('ai'), w.h({ failed: 'an actor may say this', denied: 1, done: { lost: 1 } }));
  w.cross(w.sup('read'), w.h('now'), w.h({ failed: [null, 0] }), { after: 2 });
  w.sync();
  assert.deepEqual(read(w.text).graph.groups.flatMap(g => g.outcomes), []);
  assert.ok(log);
});

test('state is the puts added up, at every step', () => {
  const w = busy(30), { log } = read(w.text);
  let last = 0;
  for (let n = 0; n <= log.lastN; n++) {
    const s = G.stateAt(log, n), size = s.cores.length ? s.cores[0].places.length : 0;
    assert.ok(size === last || size === last + 1);
    last = size;
  }
  assert.equal(last, 30);
  const t = tour(), s = G.stateAt(read(t.text).log, 1e9);
  for (const c of s.cores) {
    assert.deepEqual(c.problems, []);
    const wrote = t.states.get(c.core);
    assert.equal(c.state, wrote.name);
    assert.deepEqual(c.places.map(p => [p.place, p.handle, p.act]), [...wrote.places].filter(([, [h]]) => h).map(([p, [h, a]]) => [p, h, a]));
  }
});

test('a torn last line and a changed byte are reported, and nothing is taken from them', () => {
  const { log } = read(damaged());
  assert.deepEqual(log.problems.filter(p => p.kind !== 'broken').map(p => [p.kind, p.line]), [['damaged', 7], ['torn', 23]]);
  assert.ok(!log.entries.some(e => e.line === 7 || e.line === 23));
  assert.ok(log.problems.some(p => /5 missing between/.test(p.message)));
  const whole = tour().text, cut = L.parse(whole.slice(0, -1));
  assert.equal(cut.problems[0].kind, 'torn', 'even when only the newline is missing');
  assert.equal(cut.entries.length, L.parse(whole).entries.length - 1);
});

test('a changed byte anywhere in a line is noticed', () => {
  const text = busy(2).text, start = text.indexOf('\n') + 1;
  for (let i = start; i < text.length; i += 7) {
    if (text[i] === '\n') continue;
    const other = text.slice(0, i) + (text[i] === 'a' ? 'b' : 'a') + text.slice(i + 1);
    assert.ok(L.parse(other).problems.length > 0, `byte ${i}`);
  }
});

test('a missing entry is reported, not filled in', () => {
  const lines = tour().text.split('\n');
  lines.splice(6, 1);
  const { log, graph } = read(lines.join('\n'));
  assert.ok(log.problems.some(p => /Entry 7 follows entry 5: 1 missing/.test(p.message)));
  assert.equal(log.byN.has(10), false);
  assert.equal(graph.nodes.has(10), false);
  assert.ok(G.stateAt(log, 1e9).cores.some(c => c.problems.length) || G.stateAt(log, 1e9).problems.length);
});

test('a handle altered under a right checksum no longer has the name others use', () => {
  const text = rewrite(tour().text, 2, b => { b.handles.find(h => h.value && h.value.points).value.points[0][0] = 21; });
  const { log } = read(text);
  assert.ok(log.problems.some(p => /does not hold|not recorded before/.test(p.message)));
  assert.equal(log.byN.get(2).z, L.parse(tour().text).byN.get(2).z, 'the crossing still shows the name it recorded');
  assert.equal(log.handles.has(log.byN.get(2).z), false);
});

test('an output for nothing, a second output, and a number used twice are not drawn', () => {
  const base = tour().text;
  const w = new Writer(); w.text = ''; w.seq = 22; w.n = 53;
  const z = w.h('late'); w.output(9999, z); w.output(38, z); w.sync();
  const { log, graph } = read(base + w.text);
  assert.equal(log.unplaced.length, 2);
  assert.equal(graph.nodes.size, read(base).graph.nodes.size);
  assert.equal(L.parse(rewrite(base, 3, b => { b.crossings[0].n = 2; })).unplaced.length, 1);
});

test('a put that contradicts the puts before it is said to', () => {
  const text = rewrite(tour().text, 3, b => {
    const s = b.handles.find(h => h.value && h.value.put && h.value.act === 5), old = L.nameOf(s);
    s.value.put['#5'][0] = [0, 2];
    const now = L.nameOf(s);
    b.crossings.forEach(c => { if (c.z === old) c.z = now; });
  });
  assert.ok(G.stateAt(L.parse(text), 7).cores[0].problems.some(p => /held something other/.test(p)));
});

test('pictures take only finite points and a plain color', () => {
  assert.equal(G.pictureOf({ points: [[0, 0], ['x', 1]] }), null);
  assert.equal(G.pictureOf({ points: [[0, 0], [1, 1]], color: 'url(x)' }).color, null);
});

test('odd files do not throw', () => {
  for (const t of ['', '\n', 'x', 'skai3-log-v1', 'skai3-log-v1\n', 'skai3-log-v1\n\n', 'skai3-log-v1\n' + lineOf('null'), 'skai3-log-v1\n' + lineOf('{"seq":1,"handles":[null,{"value":1}],"crossings":[null,{"n":1},{"n":"1"}]}'),
    'skai3-log-v1\n' + lineOf('{"crossings":[{"after":1,"f":"h/x","n":1,"x":"__proto__"}],"handles":[],"seq":1}')]) {
    const { log, graph } = read(t);
    for (const n of graph.nodes.keys()) G.flowsOf(log, graph, n);
    G.stateAt(log, 10);
    if (t !== 'skai3-log-v1\n') assert.ok(log.problems.length > 0, JSON.stringify(t));
  }
});

test('bundle keeps each text as it is, sorted by name', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'viewer-'));
  try {
    fs.writeFileSync(path.join(dir, 'b.log'), tour().text);
    fs.writeFileSync(path.join(dir, 'a.log'), '\ufeffodd </script>\u2028\r\n');
    fs.writeFileSync(path.join(dir, 'cases.json'), '{"b":"about b"}');
    const js = script(bundle([dir], path.join(dir, 'cases.json')));
    const logs = new Function('const globalThis = {};' + js + 'return globalThis.SkaiLogs')();
    assert.deepEqual(logs.map(l => [l.name, l.about]), [['a', undefined], ['b', 'about b']]);
    assert.equal(logs[1].text, tour().text);
    assert.equal(logs[0].text, '\ufeffodd </script>\u2028\r\n');
  } finally { fs.rmSync(dir, { recursive: true }); }
});

test('the map names only components that exist', () => {
  const g = {}; new Function('globalThis', fs.readFileSync(path.join(__dirname, 'architecture.js'), 'utf8'))(g);
  const map = g.SkaiArchitecture, ids = new Set(map.components.map(c => c.id));
  assert.equal(ids.size, map.components.length);
  for (const c of map.components) {
    assert.ok(map.groups.some(x => x.id === c.group));
    for (const to of c.calls) assert.ok(ids.has(to), `${c.id} calls ${to}`);
  }
  for (const b of map.boundaries) for (const s of b.sides) for (const m of s.members) assert.ok(ids.has(m), m);
});
