'use strict'
// Handles, the log format, the host's requests and errors, retries and stats.
const { check, assert, stroke, nameOf, places, hash, canonical, read, line, HEADER, fs, tool, index, isHandle, L } = require('./lib/harness.js')
const draw = (made, frame, id, more) => ({ op: 'act', by: 'human', core: 'canvas', frame, made, ...(id && { id }), ...more })

check('log-format', 'The log: header, checksums, canonical bodies, each handle in full once, hashes that we work out again', async w => {
  const s = w.open(), f = (await s.look()).state; for (let i = 0; i < 4; i++) await s.done(i % 2 ? 'ai' : 'human', stroke(i % 3)); await s.refused('ai', { value: { x: 1 } }); await s.close()
  const b = w.bytes(); assert.ok(b.toString().startsWith(HEADER) && b.at(-1) === 10)
  const { log, actions, H } = w.audit(); assert.equal(log.entries.length, 11); assert.ok(isHandle(f)); assert.equal(actions.length, 5)
  for (const a of actions) for (const c of a.crossings) for (const k of ['f', 'x', 'z']) assert.ok(H(c[k]), 'what was supplied, what acted and what came out is in the log')
  const core = H(actions[0].coreHandle).value; assert.ok(core.source.includes('def run'), 'a core\'s handle holds its source')
})
check('canonical-numbers', 'Numbers and strings are written as JSON.stringify does, -0 is 0, keys are sorted by UTF-16 code units', async w => {
  const s = w.open(), f = (await s.look()).state, buf = new DataView(new ArrayBuffer(8)); let x = 88172645463325252n
  const some = [0, -0, 1, -1, 0.1, 1 / 3, 1e20, 1e21, 123e19, 1e-6, 1e-7, 1.5e-7, 5e-324, 1.7976931348623157e308, 2 ** 53, 2 ** 53 + 2, 4.35, 100, 1e100, 2.2250738585072014e-308, 0.000001234, 333333333.33333329, 1e23, 9.5367431640625e-7]
  while (some.length < 1000) { x ^= x << 13n; x &= (1n << 64n) - 1n; x ^= x >> 7n; x ^= x << 17n; x &= (1n << 64n) - 1n; buf.setBigUint64(0, x); const n = buf.getFloat64(0); if (Number.isFinite(n)) some.push(n, Math.trunc(n % 1e6) / 100) }
  const v = { numbers: some, text: '\u0000\b\t\n\u000b\f\r\u001f"\\/\u007f\u0080\u2028\u2029é😀<>&', '\uFF5E': 1, '😀': 2, é: 3, a: 4, B: 5, '': 6, 10: 7, 9: 8, __proto_: 9 }
  // As JSON.stringify spells it, and spelled otherwise: the same handle.
  const r = await s.refused('human', { value: v }, { frame: f }); void r; await s.refused('human', { value: Object.fromEntries(Object.entries(v).reverse()) }, { frame: f })
  const say = t => s.ask({ op: 'act', id: 'n' + ++say.n, text: `{ "op":"act","id":"n${say.n}","by":"human","core":"canvas","frame":"${f}","made":{"value":${t}, "parts":[]}}` }); say.n = 0
  const same = [['[1,0,100,0.1,"é/"]', '[1.0,-0,1E2,0.10,"\\u00e9\\/"]', '[1e0,-0.0,1.00e+2,1e-1,"é/"]'], ['["😀"]', '["\\ud83d\\ude00"]'], ['{"a":1,"b":2}', '{ "b":2 , "a":1 }']]
  const acts = []; for (const set of same) { const ns = []; for (const t of set) ns.push((await say(t)).act); acts.push(ns) }
  await s.close(); const { log, byN } = w.audit()
  for (const [i, ns] of acts.entries()) for (const n of ns) assert.equal(log.crossings[n - 1].z, nameOf({ value: JSON.parse(same[i][0]) }), same[i][0])
  assert.equal(byN.size, 9); assert.ok(log.handles.has(hash(v)))
})
check('no-canonical-form', 'Text that is not valid Unicode, and a number that is not a binary64: an error, and nothing is recorded', async w => {
  const s = w.open(), f = (await s.look()).state, before = w.size(); let i = 0
  const say = t => { const id = 'v' + ++i; return s.ask({ op: 'act', id, text: `{"op":"act","id":"${id}","by":"human","core":"canvas","frame":"${f}","made":{"value":${t}}}` }) }
  for (const t of ['1e400', '-1e400', '9007199254740993', '-9007199254740993', '36893488147419103233', '"\\ud800"', '"x\\udc00"', '"\\ude00\\ud83d"', '{"\\ud800":1}']) { assert.ok('error' in await say(t), t); assert.equal(w.size(), before, `${t} records nothing`) }
  // Open to reading: see AMBIGUOUS.md. Either an error, or the nearest number.
  for (const t of ['0.1000000000000000055511151231257827', '1e-400', '18446744073709552000', '100000000000000000000000']) { const r = await say(t); w.note(`${t} is ${'error' in r ? 'an error' : 'taken'}`) }
  for (const t of ['18446744073709551616', '1180591620717411303424', '9007199254740992', '0.1', '1e23', '4.35', '1e-7']) assert.ok('done' in await say(t), t)
  // Bytes that are not UTF-8.
  const was = w.size(); s.kinds.set('raw', 'act'); const p = s.next('raw'), n = s.orphans.length
  s.raw(Buffer.concat([Buffer.from(`{"op":"act","id":"raw","by":"human","core":"canvas","frame":"${f}","made":{"value":"`), Buffer.from([0xff, 0xc3]), Buffer.from('"}}')])); p.catch(() => {})
  await s.stats(); assert.ok(s.orphans.length > n || 'error' in (await p)); assert.equal(w.size(), was); await s.close()
})
check('errors', 'Anything it cannot do is an error, and nothing is recorded', async w => {
  const s = w.open(), f = (await s.look()).state, m = stroke(), a = await s.lands('human', m, { frame: f }), no = hash('nothing like it')
  const bad = [{ op: 'nope' }, {}, { op: 'look', core: 'canvas' }, { op: 'look', by: 'human' }, { op: 'look', by: '', core: 'canvas' }, { op: 'look', by: 5, core: 'canvas' }, { op: 'look', by: 'x'.repeat(101), core: 'canvas' }, { op: 'look', by: '😀'.repeat(101), core: 'canvas' },
    { op: 'look', by: 'human', core: 'nope' }, { op: 'look', by: 'human', core: 'canvas', state: no }, { op: 'look', by: 'human', core: 'canvas', state: nameOf(m) }, { op: 'look', by: 'human', core: 'canvas', state: 'x' },
    draw(m), draw(m, no), draw(m, nameOf(m)), draw(m, 5), draw(undefined, f), draw({}, f), draw({ parts: [] }, f), draw('x', f), draw({ value: 1, parts: [no] }, f), draw({ value: 1, parts: ['x'] }, f), draw({ value: 1, parts: [5] }, f), draw({ value: 1, parts: 'x' }, f), draw({ value: 1, parts: [{ value: 1, parts: [] }] }, f),
    draw(m, f, null, { by: undefined }), draw(m, f, null, { by: '' }), draw(m, f, null, { by: '😀'.repeat(101) }), draw(m, f, null, { core: 'nope' }), draw(m, f, 'i'.repeat(201)), draw(m, f, '😀'.repeat(201))]
  for (const o of bad) await s.refuse(o)
  for (const t of ['not json', '[]', '5', '{"op":"look"', '{"op":"look","by":"human","core":"canvas"}', `{"op":"act","id":"","by":"human","core":"canvas","frame":"${f}","made":{"value":1}}`, `{"op":"act","by":"human","core":"canvas","frame":"${f}","made":{"value":1}}`]) {
    const was = w.size(), n = s.orphans.length; s.raw(t); await s.stats(); assert.ok(s.orphans.length === n + 1 && 'error' in s.orphans.at(-1), `${t} is an error`); assert.equal(w.size(), was)
  }
  // Up to the limits.
  await s.look('😀'.repeat(100)); await s.lands('😀'.repeat(100), m, { id: '😀'.repeat(200) }); await s.lands('human', m, { frame: a.frame, id: ' ' }); await s.close()
})
check('retries', 'A retry gives the same answer and records nothing. With anything else changed it is an error', async w => {
  let s = w.use('odd').open(); const f = (await s.look()).state, g = (await s.look('ai')).state, o = (await s.look('human', 'odd')).state, sent = [], P = nameOf(stroke(1))
  const go = async x => { const r = await s.good(x); sent.push([x, r]); return r }
  const a = await go(draw(stroke(1), f, 'land')); await go(draw({ value: { erase: ['#' + a.act] }, parts: [P] }, f, 'erase')); await go({ ...draw({ value: { erase: ['#' + a.act] }, parts: [P] }, g, 'lose'), by: 'ai' })
  await go(draw({ value: 'no sense' }, f, 'refuse')); await go({ ...draw({ value: { odd: 'throw' } }, o, 'fail'), core: 'odd' })
  const again = async () => { const st = await s.stats(), size = w.size(); for (const [x, r] of sent) assert.deepEqual(await s.good(x), r, x.id); assert.equal(w.size(), size); const e = await s.stats(); assert.deepEqual([e.syncs, e.entries, e.crossings], [st.syncs, st.entries, st.crossings]) }
  await again(); await s.lands('human', stroke(5)); await again()
  const x = sent[0][0]; assert.deepEqual(await s.good({ ...x, made: { parts: [], value: Object.fromEntries(Object.entries(x.made.value).reverse()) } }), sent[0][1], 'the same made, spelled otherwise')
  const wrong = [{ ...x, made: stroke(2) }, { ...x, frame: a.state }, { ...x, by: 'ai', frame: f }, { ...x, core: 'odd', frame: o }, { ...x, made: { ...x.made, parts: [P] } }]
  for (const y of wrong) await s.refuse(y); await s.close()
  s = w.open(); await again(); for (const y of wrong) await s.refuse(y); await s.close()
})
check('same-id-at-once', 'The same act sent twice without waiting is one act', async w => {
  const s = w.open(), f = (await s.look()).state, x = draw(stroke(), f, 'twice'), [a, b] = await Promise.all([s.good(x), s.good(x)]); assert.deepEqual(a, b); assert.equal((await s.look()).places.length, 1); await s.close()
})
check('one-sync-an-entry', 'Every entry is one line and one sync, however many crossings it has; a look too', async w => {
  const s = w.open(); let was = await s.stats(), size = w.size()
  const step = async (f, why) => { const r = await f(), st = await s.stats(); assert.deepEqual([st.syncs - was.syncs, st.entries - was.entries], [1, 1], why); assert.equal(st.bytes - was.bytes, w.size() - size, 'bytes'); was = st; size = w.size(); return r }
  const f = (await step(() => s.look(), 'look')).state, a = await step(() => s.act('human', stroke(), { frame: f }), 'stroke')
  await step(() => s.act('human', { value: { erase: ['#' + a.act] }, parts: [nameOf(stroke())] }, { frame: f }), 'erase'); await step(() => s.act('human', { value: { undo: a.act } }, { frame: f }), 'lost undo'); await step(() => s.act('human', { value: 0 }, { frame: f }), 'refused')
  assert.deepEqual(was.open, []); assert.equal(was.entries, 5); await s.close(); assert.equal(was.crossings, read(w.bytes()).crossings.length)
})
check('stdin-close', 'Closing stdin answers what was sent, then exits 0', async w => {
  const s = w.open(), f = (await s.look()).state, all = Array.from({ length: 20 }, (_, i) => s.send(draw(stroke(i), f, 'c' + i))); await s.close(); const r = await Promise.all(all)
  assert.ok(r.every(x => x?.state)); assert.equal(new Set(r.map(x => x.act)).size, 20)
})
check('index', 'index prints, for each function and input, the occurrences and their outputs', async w => {
  const s = w.open(), f = (await s.look()).state; for (const by of ['human', 'human', 'ai']) { await s.look(by, 'canvas', f); await s.done(by, stroke(), { frame: f }) }; await s.done('human', { value: 5 }, { frame: f }); await s.close()
  const was = w.bytes(), beside = fs.readdirSync(w.dir), r = tool('index', w.log), got = r.lines(); assert.equal(r.code, 0); assert.ok(w.bytes().equals(was)); assert.deepEqual(fs.readdirSync(w.dir), beside)
  const sorted = l => l.map(x => canonical({ ...x, observed: [...x.observed].sort((a, b) => a.n - b.n) })).sort(), log = read(was)
  assert.deepEqual(sorted(got), sorted(index(log))); assert.ok(got.some(x => new Set(x.observed.map(o => o.z)).size > 1), 'one frame and actor, two outputs')
})
void places; void line; void L
