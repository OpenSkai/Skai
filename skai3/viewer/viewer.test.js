// node --test viewer/viewer.test.js     What the page works out, and the text and elements it makes, in Node with test-dom.js.
// Real logs are taken from ../logs or SKAI3_LOGS, and the engine from ../skai3 or SKAI3. Without them those tests are skipped, and say so.
'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs'), os = require('node:os'), path = require('node:path');
const L = require('./log.js'), G = require('./graph.js');
const T = require('./test-writer.js'), { compare } = require('./test-slow.js'), D = require('./test-dom.js'), E = require('./test-engine.js');
const { bundle, script, LIMIT } = require('./bundle.js'), { titles, cases } = require('./cases.js');
const { Writer, lineOf, tour, damaged } = T;

const read = text => { const log = L.parse(text); return { log, graph: G.derive(log) }; };
const page = (text, hash = '') => D.open([{ name: 'a-log', bytes: Buffer.byteLength(text), text }], hash);
const real = fs.existsSync(E.LOGS) ? fs.readdirSync(E.LOGS).filter(f => f.endsWith('.log')).map(f => path.join(E.LOGS, f)) : [];
const needLogs = real.length ? {} : { skip: `no logs in ${E.LOGS}` }, needEngine = real.length && fs.existsSync(E.ENGINE) ? {} : { skip: `no logs in ${E.LOGS}, or no ${E.ENGINE}` };
// Rewrites one entry, with a right checksum again.
function rewrite(text, seq, change) {
  const lines = text.split('\n'), body = JSON.parse(lines[seq].slice(65));
  change(body);
  lines[seq] = lineOf(body).trimEnd();
  return lines.join('\n');
}
const PREPARED = 'prepared; the log does not say whether it was shown', STARTED = 'started; no outcome recorded';

// Reading the text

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

test('every crossing of the log is in the graph once with all its fields, and nothing else is', () => {
  for (const text of [tour().text, T.random(5, 80).text]) {
    const { log, graph } = read(text), recorded = text.trimEnd().split('\n').slice(1).flatMap(l => JSON.parse(l.slice(65)).crossings);
    assert.deepEqual([...log.problems, ...graph.problems], []);
    const outputs = new Map(recorded.filter(c => 'of' in c).map(c => [c.of, c]));
    const expected = recorded.filter(c => !('of' in c)).map(c => ({ n: c.n, f: c.f, x: c.x, z: c.z ?? outputs.get(c.n)?.z ?? null,
      after: c.after ?? null, id: c.id ?? null, session: c.session ?? null, delivery: c.delivery ?? null, base: c.base ?? null }));
    const drawn = graph.groups.flatMap(g => g.members).sort((a, b) => a.n - b.n)
      .map(({ n, f, x, z, after, id, session, delivery, base }) => ({ n, f, x, z, after, id, session, delivery, base }));
    assert.deepEqual(drawn, expected);
    assert.equal(log.positions.size, recorded.length);
  }
});

test('a changed byte anywhere in a line is noticed, and the page still opens', () => {
  const text = T.strokes(2, 2).text, start = text.indexOf('\n') + 1;
  for (let i = start; i < text.length; i += 7) {
    if (text[i] === '\n') continue;
    const other = text.slice(0, i) + (text[i] === 'a' ? 'b' : 'a') + text.slice(i + 1);
    assert.ok(L.parse(other).problems.length > 0, `byte ${i}`);
    if (i % 5 === 0) assert.match(page(other).words('problems'), /This log is not intact/);
  }
});

test('a torn last line and a changed byte are reported, nothing is taken from them, and the page has them whole', () => {
  const text = damaged(), { log } = read(text), lines = text.split('\n');
  assert.deepEqual(log.problems.filter(p => p.kind !== 'broken').map(p => [p.kind, p.line]), [['damaged', 7], ['torn', 43]]);
  assert.ok(!log.entries.some(e => e.line === 7 || e.line === 43));
  const p = page(text), rows = [...p.rows().values()];
  assert.equal(rows.filter(r => /not among the crossings/.test(r)).length, 2);
  for (const line of [7, 43]) {
    p.tab('unknown'); p.press('tab', `line ${line}`); p.all();
    assert.ok(p.$('tab').textContent.includes(lines[line - 1]), `line ${line}`);
    assert.ok(p.$('canvas').find(e => e.classList.contains('selected')).length === 1, 'and its row is in sight');
  }
  assert.equal(L.parse(tour().text.slice(0, -1)).problems[0].kind, 'torn', 'even when only the newline is missing');
});

test('a missing entry is reported, not filled in', () => {
  const lines = tour().text.split('\n');
  lines.splice(6, 1);
  const { log, graph } = read(lines.join('\n'));
  assert.ok(log.problems.some(p => /Entry 7 follows entry 5: 1 missing/.test(p.message)));
  assert.equal(graph.nodes.has(11), false);
});

test('with any one line taken out, the page says so, and answers what it still can', () => {
  const lines = tour().text.split('\n'), { log } = read(lines.join('\n'));
  for (let i = 1; i < lines.length - 2; i++) {
    const text = lines.filter((l, k) => k !== i).join('\n'), { log: left, graph } = read(text), p = page(text);
    assert.match(p.words('problems'), new RegExp(`Entry ${i + 1} follows entry ${i - 1}: 1 missing`));
    assert.deepEqual(left.crossings.map(c => c.n), log.crossings.filter(c => c.seq !== i).map(c => c.n));
    for (const tab of ['who', 'paper', 'unknown', 'index']) { p.tab(tab); assert.ok(p.words('tab').length > 0); }
    for (const g of graph.groups) if (g.kind === 'act') G.story(left, graph, g.root);
    p.press('head', 'Collapse');
    for (const row of p.$('canvas').find(e => e.classList.contains('group'))) { p.click(row); assert.match(p.words('tab'), /^(Act|Part of an action)/); }
  }
  // The act that drew #8 is gone: what was there before stays on the paper, and the page says what it cannot know.
  const t = tour(), at = read(t.text).log.byN.get(t.at.pending).seq, text = lines.filter((l, k) => k !== at).join('\n'), { graph } = read(text);
  assert.deepEqual([...graph.history.cores.keys()], ['canvas', 'outbox']);
  assert.ok(graph.problems.some(p => /follows a state that this log does not show the making of/.test(p.message)));
  assert.ok(G.paper(graph, 'canvas', 1).places.some(p => p.place === `#${t.at.draw}`));
});

test('crossings that cannot be placed have rows of their own', () => {
  const w = tour(), z = 'h/' + '0'.repeat(64);
  w.crossings = []; w.fresh = [];
  w.crossings.push({ n: ++w.n, of: 9999, z }, { n: ++w.n, of: w.at.kill, z }, { n: 2, f: z, x: z, z }, { n: 'x' }, { n: ++w.n, f: z, x: z, id: 'started, with an id' });
  w.sync();
  const p = page(w.text), rows = [...p.rows().values()].filter(r => /not among the crossings/.test(r));
  assert.equal(rows.length, 5);
  assert.equal(p.$('head').textContent.includes('103 crossings'), true);
});

test('odd files do not throw', () => {
  const H = 'skai3-log-v2\n';
  for (const t of ['', '\n', 'x', 'skai3-log-v2', H, H + '\n', H + lineOf('null'), H + lineOf('{"seq":1,"handles":[null,{"value":1}],"crossings":[null,{"n":1},{"n":"1"}]}'),
    H + lineOf('{"crossings":[{"after":1,"f":"h/x","n":1,"x":"__proto__"}],"handles":[],"seq":1}'), H + lineOf('{"crossings":[{"delivery":7,"f":"h/x","id":"i","n":1,"session":"__proto__","x":"h/x","z":"h/z"}],"handles":[],"seq":1}'),
    H + lineOf(`{"crossings":[],"handles":[{"parts":[],"value":${'['.repeat(20000)}${']'.repeat(20000)}}],"seq":1}`)]) {
    const p = page(t);
    for (const tab of ['who', 'paper', 'unknown', 'index']) p.tab(tab);
    if (t !== H) assert.match(p.words('problems'), /not intact/, JSON.stringify(t.slice(0, 60)));
  }
});

test('a log of version 1 gets one sentence that says which version it is, and nothing else is shown of it', async () => {
  const text = 'skai3-log-v1\n' + lineOf('{"crossings":[],"handles":[{"parts":[],"value":"a secret of version 1"}],"seq":1}');
  const p = D.open([{ name: 'old', bytes: text.length, text }, { name: 'new', bytes: 1, text: tour().text }]);
  assert.equal(p.words('old'), 'old is a log of version 1 (skai3-log-v1), and this page reads version 2.');
  assert.ok(p.document.body.classList.contains('old'));
  for (const id of ['tab', 'functions', 'canvas', 'head', 'problems', 'what', 'position']) assert.equal(p.words(id), '', id);
  p.click(p.$('cases').children[1]);
  assert.equal(p.$('old').hidden, true);
  assert.ok(p.rows().size > 100);
  await p.openFile('old again.log', new TextEncoder().encode(text));
  assert.match(p.words('old'), /^old again\.log is a log of version 1/);
  assert.ok(!p.document.body.textContent.includes('secret'));
});

// The second versions

test('the page agrees with the slow version and with the writer on logs made by chance', () => {
  for (let seed = 1; seed <= 12; seed++) {
    const w = T.random(seed, 100), { graph } = read(w.text);
    assert.deepEqual(compare(w.text).differ, [], `seed ${seed}`);
    for (const v of w.views.values()) assert.deepEqual(G.told(graph, graph.views.get(v.n)).map(p => [p.place, p.handle, p.rank]), v.places, `seed ${seed}, view ${v.n}`);
  }
});

// The slow version takes minutes on the longest logs. Those are compared with the engine instead, and named.
test('the page agrees with the slow version on every real log, or with the engine on one of over 3,000 crossings', needEngine, t => {
  for (const f of real) {
    const text = fs.readFileSync(f, 'utf8'), long = L.parse(text).crossings.length > 3000;
    if (!long) { assert.deepEqual(compare(text).differ, [], f); continue; }
    t.diagnostic(`compared with the engine only: ${path.basename(f)}`);
    assert.deepEqual(E.compareIndex(f).differ, [], f);
    assert.deepEqual(E.comparePaper(f, 5).differ, [], f);
  }
});

test('the page agrees with what the engine prints: index, what is open, and the places of every state in order of rank', needEngine, () => {
  for (const f of real.filter(f => /studio-(situations|launcher)|undo-and-back|erase-race|two-cores-apart|command-interrupted|parts-by-name/.test(f))) {
    assert.deepEqual(E.compareIndex(f).differ, [], f);
    assert.deepEqual(E.comparePaper(f, 40).differ, [], f);
  }
});

// The relations

test('every handle line joins an output to a later input that has the same handle', () => {
  const { log, graph } = read(tour().text);
  const under = (name, where) => where.includes('parts') ? log.handles.get(name).parts[Number(where.match(/\d+/)[0])] : name;
  assert.ok(graph.flows.length > 0);
  for (const e of graph.flows) {
    const a = log.byN.get(e.from), b = log.byN.get(e.to);
    assert.ok(a.outN < b.n);
    for (const w of e.by) { assert.equal(under(a.z, w.out), w.handle); assert.equal(under(b.x, w.in), w.handle); }
  }
});

test('outcomes say which they are, in whose words, and only where the field has a meaning', () => {
  const t = tour(), { graph } = read(t.text), of = n => graph.groupOf.get(n).outcomes.map(o => [o.status, o.field, o.by]);
  assert.deepEqual(of(t.at.lost), [['lost', 'value.done.lost', 'core canvas']]);
  assert.deepEqual(of(t.at.barred), [['failed', 'value.failed', 'the supervisor’s authority']]);
  assert.deepEqual(of(t.at.refused), [['refused', 'value.done.refused', 'core canvas']]);
  assert.deepEqual(of(t.at.failed), [['failed', 'value.failed', 'the worker that ran core canvas']]);
  assert.deepEqual(of(t.at.stopped), [['stopped', 'value.stopped', 'the supervisor, which stopped core canvas']]);
  assert.deepEqual(of(t.at.command), [['exit', 'value.exit', 'command post, by its exit status']]);
  assert.deepEqual(of(t.at.denied), [['denied', 'value.denied', 'the supervisor’s authority'], ['refused', 'value.done.refused', 'core outbox']]);
  assert.deepEqual(of(t.at.putFailed), [['failed', 'value.failed', 'the supervisor’s put']]);
  assert.deepEqual(of(t.at.cut), [['open', null, null]]);
  const w = new Writer(); w.boot(); const s = w.start(), v = w.look(s); w.sync();
  const a = w.begin(v, { failed: 'an actor may say this', denied: 1, done: { lost: 1 }, stopped: 'time' }); w.holds(a, 'read', ['failed']); w.sync();
  assert.deepEqual(read(w.text).graph.groupOf.get(a.act).outcomes, []);
});

test('what lines say that others contradict is said', () => {
  const t = tour(), { at } = t, says = (seq, change, re) => { const { log, graph } = read(rewrite(t.text, seq, change)); assert.ok([...log.problems, ...graph.problems].some(p => re.test(p.message)), String(re)); };
  const { log } = read(t.text), seq = n => log.byN.get(n).seq, c = (b, n) => b.crossings.find(c => c.n === n);
  says(seq(at.pending), b => { c(b, at.pending).session = 's9999'; }, /does not hold what opened it/);
  says(seq(at.lost), b => { c(b, at.lost).session = `s${at.studio}`; }, /its session s2 is of "human"/);
  says(seq(at.pending), b => { c(b, at.pending).delivery = at.patch; }, /says that view 7 was of state/);
  says(seq(at.pending), b => { c(b, at.pending).delivery = at.pending - 2; }, /names view \d+, which this log does not hold/);
  says(seq(at.pending), b => { c(b, at.pending).id = 'h-1'; }, /is that of act 4 already/);
  says(seq(at.named), b => { c(b, at.named).base = at.first; }, /says its base was of state/);
  says(seq(at.barred), b => { b.crossings.at(-1).x = c(b, at.barred).x; }, /another configuration than the start/);
  says(seq(at.lost), b => { b.crossings[1].x = c(b, at.lost).x; }, /was told at \d+ of something else/);
  says(seq(at.silent), b => { delete b.crossings[0].z; }, /written as about to be run, and is of supervisor watch/);
  says(seq(at.pending), b => { b.crossings.find(c => c.n === at.pending + 2).z = read(t.text).log.byN.get(at.draw + 2).z; }, /follows a state that is not/);
});

test('repeated crossings are separate, and each says which others are the same', () => {
  const t = tour(), { graph } = read(t.text);
  assert.deepEqual(graph.nodes.get(t.at.boot).repeats, [t.at.boot2]);
  assert.deepEqual(graph.nodes.get(t.at.draw).repeats, []);
});

// The questions of VIEWER.md, on the page

test('1. what became of a gesture, forwards and backwards', () => {
  const t = tour(), { at } = t, said = n => page(t.text, `#act=${n}`).all();
  const drawn = said(at.draw);
  assert.match(drawn, /It made a state at \[n 6\]/);
  assert.match(drawn, /View \[n 3\], full, of state/);
  assert.match(drawn, /\[n 5\]canvas was done: \{"landed":"\*"\}, and puts something/);
  assert.match(drawn, /Authority was not asked in this action/);
  assert.match(drawn, /#4empty→\[[0-9a-f]{8}\]left so by \[act 4\] of human/);
  assert.match(drawn, /\[n 7\]to human, s2: patch of \[n 3\]\. installed, as the page’s report at n 11 says/);
  assert.match(drawn, new RegExp(`\\[act ${at.erase}\\]of human→empty`));
  assert.match(said(at.pending), /h-1\[act 4\]\nh-gonenot in this log: refused, or never arrived/);
  assert.match(said(at.barred), /Whether ai may change what others left in canvas: failed "ai was not granted[^\n]+\nDecided from the configuration \[[0-9a-f]{8}\], read at the start at \[n 1\]/);
  assert.match(said(at.barred), /Nothing: authority ended it/);
  assert.match(said(at.combine), /Whether human may change what others left in canvas: granted \["#\d+"\]/);
  assert.match(said(at.denied), /Ask 1, for "post" by ai: denied "ai was not granted post"/);
  assert.match(said(at.command), /Ask 1, for "post" by human: granted "post"/);
  assert.match(said(at.late), new RegExp(`recorded after the supervisor had started again at \\[n ${at.boot2}\\]`));
  assert.match(said(at.late), new RegExp(`\\[n ${at.prepared}\\]to human, s${at.last}: patch of \\[n \\d+\\]\\. ${PREPARED}`));
});

test('2. who was there, and how each session ended if the log says', () => {
  const t = tour(), { at } = t, p = page(t.text); p.tab('who');
  const cards = p.$('tab').find(e => e.className === 'card').map(p.wordsOf);
  assert.equal(cards.length, 5);
  const [first, ai, second, third, last] = cards;
  for (const re of [/^s2: human, in Studio/, /silent: ping 1 was not answered in 5s/, /back: something came from it/, /disconnected: its pipe ended/, /The supervisor sent the signal\. That is not its exit/, /ended by a signal "SIGKILL"/, /Studio was started again as \[s\d+\]/]) assert.match(first, re);
  assert.match(ai, /the log does not say\. It never does for a session opened on stdin/);
  assert.match(second, /exit not 0 "1"/);
  assert.match(third, new RegExp(`${STARTED}\\.\nended\n: the log does not say\\. The supervisor started again at \\[n ${at.boot2}\\], so it was over by then`));
  assert.match(last, new RegExp(`The supervisor was about to kill it: ${STARTED}`));
  assert.match(last, new RegExp(`2: 1 installed, 1 ${PREPARED}`));
});

test('3. what was on the paper at any state, in order of rank, and by whose act', () => {
  const t = tour(), p = page(t.text); p.tab('paper');
  const places = () => p.$('tab').find(e => e.className === 'card')[0].find(e => e.tagName === 'UL')[0].find(e => e.tagName === 'LI').map(p.wordsOf);
  assert.deepEqual(places().map(r => r.replace(/\[[0-9a-f]{8}\]/, ' ')), t.states.get('canvas').ranks.filter(r => t.states.get('canvas').places.get(r)[0] !== null)
    .map(r => `${r} left so by [act ${t.states.get('canvas').places.get(r)[1]}] of ${t.acts.get(t.states.get('canvas').places.get(r)[1])}`));
  const label = l => p.$('tab').find(e => e.getAttribute('aria-label') === l)[0];
  let back = 0;
  while (!label('State before').disabled) { p.click(label('State before')); back++; }
  assert.equal(back, 8);
  assert.match(p.words('tab'), /state 0 of 8 \[›\] \[[0-9a-f]{8}\], before any put\nEvery place is empty/);
  p.click(label('State after'));
  assert.equal(places().length, 1);
});

test('4. what is not known is not said to have failed, nor the other way round', () => {
  const t = tour(), { at } = t, p = page(t.text), { log, graph } = read(t.text), u = G.unknowns(log, graph); p.tab('unknown');
  const said = p.all(), [open, known] = said.split('What this log does say');
  assert.deepEqual(u.open, [at.cut + 3, at.unended, at.last, at.killing]);
  assert.deepEqual(u.views, [at.prepared]);
  for (const n of [...u.open, ...u.views]) { assert.ok(open.includes(`[n ${n}]`)); assert.ok(!known.includes(`[n ${n}]`)); }
  assert.ok(!/failed "|lost "|refused "|denied "|stopped "|not shown/.test(open));
  assert.equal(u.wrong.length, known.split('\n').filter(l => /^\[n \d+\]/.test(l)).length);
  assert.ok(!known.includes(STARTED));
});

test('every crossing is to be found in the page, by its number and as it was recorded', () => {
  for (const text of [tour().text, damaged()]) {
    const p = page(text), { log } = read(text), recorded = text.split('\n').filter(l => log.entries.some(e => l && e.line === text.split('\n').indexOf(l) + 1)).flatMap(l => JSON.parse(l.slice(65)).crossings);
    const by = [...p.rows().keys()]; p.press('head', 'In log order'); const flat = [...p.rows().keys()];
    for (const c of recorded) {
      assert.ok(flat.includes(('of' in c ? 'row-o' : 'row-c') + c.n), `n ${c.n}`);
      if ('of' in c) continue;
      assert.ok(by.includes('row-c' + c.n));
      const at = page(text, `#n=${c.n}`); at.all();
      assert.ok(at.$('tab').textContent.includes(L.canonical(c)) || at.$('tab').textContent.includes(JSON.stringify(c)), `n ${c.n} as recorded`);
    }
  }
});

test('text from a log is text, wherever it stands', () => {
  const evil = '<img src=x onerror=alert(1)></script><script>alert(2)</script>', w = new Writer({ commands: [[evil, evil]], edits: [[evil, evil]] });
  w.boot(); const s = w.start(evil), v = w.look(s, { follow: true, core: '__proto__' }); w.sync();
  const a = w.begin(v, { [evil]: evil, points: [[0, 0], [1, 1]], color: '"/><script>', size: 'x' }, [], { id: evil, pending: ['__proto__', evil + 1], scene: { view: evil, brush: evil } });
  w.step(a, { done: { landed: evil }, put: { [evil]: 0, constructor: 0 } }, [a.made]); w.put(a, { [evil]: a.made, constructor: a.made }); w.look(s, { follow: true, core: '__proto__', base: v });
  w.watch(s, evil, evil); w.sync();
  // Every element is one that index.html or view.js names.
  const source = f => fs.readFileSync(path.join(__dirname, f), 'utf8');
  const known = new Set([...source('index.html').matchAll(/<([a-z0-9]+)/g), ...source('view.js').matchAll(/(?:el|svg)\('([a-z0-9]+)'/g)].map(m => m[1].toUpperCase()));
  const scripts = source('index.html').match(/<script /g).length;
  for (const hash of [`#act=${a.act}`, `#n=${v.n}`, `#n=${s.n}`, '#n=1', `#handle=${a.made}`, '#tab=who', '#tab=paper', '#tab=unknown', '#tab=index', '#view=map']) {
    const p = page(w.text, hash);
    assert.equal(p.document.body.find(e => e.tagName === 'SCRIPT').length, scripts, hash);
    for (const e of p.document.body.find(() => true)) {
      assert.ok(known.has(e.tagName), `${hash}: ${e.tagName}`);
      for (const [k, x] of e.attributes) assert.ok(!(k.startsWith('on') || (k !== 'title' && x.includes('<'))), `${hash}: ${k}=${x}`);
    }
  }
  assert.ok(page(w.text, `#act=${a.act}`).all().includes(evil));
});

test('a log of 2,000 strokes opens in under three seconds here, and what is left out says so', () => {
  const text = T.strokes(2000).text, start = performance.now(), p = page(text), took = performance.now() - start;
  assert.ok(took < 3000, `${took} ms`);
  assert.ok(p.$('canvas').children.length < 60, 'only the rows in sight are made');
  p.tab('paper');
  assert.match(p.words('tab'), /Show more \(1940 not shown\)/);
  p.press('head', 'Expand');
  p.press('head', 'In log order');
  assert.equal(p.rows().size, 8003);
  const last = page(text, '#act=4');
  assert.match(last.words('tab'), /It made a state at \[n 6\]\. 2000 later views had it, 1999 of them known to be installed/);
  assert.match(last.words('tab'), /Show more \(1991 not shown\)/);
});

// What the page is shipped with

test('bundle keeps each text as it is, in the order given, and has a limit', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'viewer-')), at = n => path.join(dir, n);
  try {
    fs.writeFileSync(at('b.log'), tour().text);
    fs.writeFileSync(at('a.log'), '\ufeffodd </script>\u2028\r\n');
    const js = script(bundle([at('b.log'), at('a.log')], { b: 'about b' })), logs = new Function('const globalThis = {};' + js + 'return globalThis.SkaiLogs')();
    assert.deepEqual(logs.map(l => [l.name, l.about, l.text]), [['b', 'about b', tour().text], ['a', undefined, '\ufeffodd </script>\u2028\r\n']]);
    assert.throws(() => bundle([at('a.log'), at('a.log')], {}), /two logs/);
    fs.writeFileSync(at('c.log'), 'x'.repeat(LIMIT));
    assert.throws(() => bundle([at('a.log'), at('c.log')], {}), /more than/);
  } finally { fs.rmSync(dir, { recursive: true }); }
});

test('logs.js has the two of Studio first, is within the limit, and each of its logs opens', () => {
  const logs = new Function('const globalThis = {};' + fs.readFileSync(path.join(__dirname, 'logs.js'), 'utf8') + 'return globalThis.SkaiLogs')();
  assert.deepEqual(logs.slice(0, 2).map(l => l.name), ['studio-situations', 'studio-launcher']);
  assert.ok(logs.reduce((n, l) => n + l.bytes, 0) <= LIMIT);
  const p = D.open(logs);
  logs.forEach((l, i) => { p.click(p.$('cases').children[i]); assert.ok(p.words('what').startsWith(l.name)); assert.equal(p.$('problems').hidden, true, l.name); });
  assert.match(p.words('side'), /Open any other log\nChoose a \.log file\nor drop one anywhere on this page/);
});

test('cases takes the titles of checks by the names of their logs', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'viewer-'));
  try {
    fs.writeFileSync(path.join(dir, 'x.test.js'), "check('erase-race', 'Two erase it: one\\'s lost', async () => {\n  check('inner', 'b', { a: 1 }, f)\n// check('no', 'c')\n");
    fs.writeFileSync(path.join(dir, 'other.js'), "check('other', 'not a test file')");
    assert.deepEqual(cases({ mine: 'by hand' }, dir), { mine: 'by hand', 'erase-race': "Two erase it: one's lost", inner: 'b' });
    assert.throws(() => cases({ inner: 'by hand' }, dir), /inner is described twice: in about\.json and in x\.test\.js/);
    assert.deepEqual(titles(''), []);
  } finally { fs.rmSync(dir, { recursive: true }); }
});

test('the map says that it is drawn by hand, names only parts that exist, and has a place for all that can act', () => {
  const g = {}; new Function('globalThis', fs.readFileSync(path.join(__dirname, 'architecture.js'), 'utf8'))(g);
  const map = g.SkaiArchitecture, ids = new Set(map.components.map(c => c.id)), where = new Set(map.components.map(c => c.col + ' ' + c.row));
  assert.equal(ids.size, map.components.length);
  assert.equal(where.size, map.components.length, 'no two in one place');
  for (const c of map.components) {
    const box = map.groups.find(x => x.id === c.group);
    assert.ok(box && c.col >= box.cols[0] && c.col <= box.cols[1] && c.row >= box.rows[0] && c.row <= box.rows[1], c.id);
    for (const to of c.calls) assert.ok(ids.has(to), `${c.id} calls ${to}`);
  }
  for (const b of map.boundaries) for (const s of b.sides) for (const m of s.members) assert.ok(ids.has(m), m);
  const p = page(tour().text, '#view=map');
  assert.match(p.words('map'), /^Drawn by hand, explains, proves nothing\./);
  assert.equal(p.words('stamp'), 'Drawn by hand, explains, proves nothing');
  assert.ok(!p.words('map').includes('is not on the map'));
  for (const op of ['look', 'read', 'seen', 'change', 'put', 'authority', 'session', 'boot', 'watch', 'terminate']) assert.ok(map.components.some(c => (c.acts || []).some(a => a.kind === 'supervisor' && a.name === op)), op);
});
