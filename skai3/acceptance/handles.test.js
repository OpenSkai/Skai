'use strict'
// Handles, the log format, requests and errors, retries and stats.
const { check, assert, stroke, erase, undo, nameOf, hash, canonical, read, HEADER, fs, index, short, SCENE } = require('./lib/harness.js')
const text = (on, id, made, by = 'human') => `{"op":"act","id":${JSON.stringify(id)},"session":"${on.session}","delivery":${on.view},"core":"${on.core}","by":"${by}","scene":{"value":{"scene":{"view":null,"brush":null},"pending":[]},"parts":["${on.state}"]},"made":${made}}`

check('log-format', 'The log: header, checksums, canonical bodies, each handle in full once, names that we work out again', async w => {
  const s = w.open(), on = await s.look(), ai = await s.look('ai'); for (let i = 0; i < 4; i++) await s.done(i % 2 ? 'ai' : 'human', stroke(i % 3), { on: i % 2 ? ai : on }); await s.refused('ai', { value: { x: 1 } }, { on: ai }); await s.close()
  const b = w.bytes(); assert.ok(b.toString().startsWith(HEADER) && b.at(-1) === 10); const { log, actions, H } = w.audit(); assert.equal(log.entries.length, 10); assert.equal(actions.length, 5)
  // Wrong if something about what was supplied, what acted or what came out cannot be told from the log alone.
  for (const a of actions) for (const c of a.crossings) for (const k of ['f', 'x', 'z']) assert.ok(H(c[k]), 'what was supplied, what acted and what came out is in the log'); assert.ok(H(actions[0].coreHandle).value.source.includes('def run'), 'a core\'s handle holds its source'); w.sound()
})
check('canonical-numbers', 'Numbers and strings are written as JSON.stringify does, -0 is 0, keys are sorted by UTF-16 code units', async w => {
  const s = w.open(), on = await s.look(), buf = new DataView(new ArrayBuffer(8)); let x = 88172645463325252n
  const some = [0, -0, 1, -1, 0.1, 1 / 3, 1e20, 1e21, 123e19, 1e-6, 1e-7, 1.5e-7, 5e-324, 1.7976931348623157e308, 2 ** 53, 2 ** 53 + 2, 4.35, 100, 1e100, 2.2250738585072014e-308, 0.000001234, 333333333.33333329, 1e23, 9.5367431640625e-7]
  while (some.length < 1000) { x ^= x << 13n; x &= (1n << 64n) - 1n; x ^= x >> 7n; x ^= x << 17n; x &= (1n << 64n) - 1n; buf.setBigUint64(0, x); const n = buf.getFloat64(0); if (Number.isFinite(n)) some.push(n, Math.trunc(n % 1e6) / 100) }
  const v = { numbers: some, text: '\u0000\b\t\n\u000b\f\r\u001f"\\/\u007f\u0080\u2028\u2029é😀<>&', '\uFF5E': 1, '😀': 2, é: 3, a: 4, B: 5, '': 6, 10: 7, 9: 8, __proto_: 9 }; await s.refused('human', { value: v }, { on }); await s.refused('human', { value: Object.fromEntries(Object.entries(v).reverse()) }, { on })
  // As JSON.stringify spells it, and spelled otherwise: the same handle.
  let k = 0; const say = t => { const id = 'n' + ++k; return s.ask({ op: 'act', id, text: text(on, id, `{ "value":${t}, "parts":[]}`) }) }, same = [['[1,0,100,0.1,"é/"]', '[1.0,-0,1E2,0.10,"\\u00e9\\/"]', '[1e0,-0.0,1.00e+2,1e-1,"é/"]'], ['["😀"]', '["\\ud83d\\ude00"]'], ['{"a":1,"b":2}', '{ "b":2 , "a":1 }'], ['1.8446744073709552e19', '18446744073709552000']]
  const acts = []; for (const set of same) { const ns = []; for (const t of set) ns.push((await say(t)).act); acts.push(ns) } await s.close(); const { log } = w.audit(); for (const [i, ns] of acts.entries()) for (const n of ns) assert.equal(log.crossings[n - 1].z, nameOf({ value: JSON.parse(same[i][0]) }), same[i][0]); assert.ok(log.handles.has(hash(v)))
})
check('no-canonical-form', 'Text that is not valid Unicode, a number that a binary64 cannot give back, and values nested more than 1,000 deep, have no canonical form: an error from the host. A line that is not JSON, or is nested more than 10,000 deep, is answered with id null', async w => {
  const s = w.open(), on = await s.look(), before = w.size(); let i = 0; const say = t => { const id = 'v' + ++i; return s.ask({ op: 'act', id, text: text(on, id, `{"value":${t}}`) }) }, nest = n => '['.repeat(n) + ']'.repeat(n)
  for (const t of ['1e400', '-1e400', '9007199254740993', '-9007199254740993', '36893488147419103233', '"\\ud800"', '"x\\udc00"', '"\\ude00\\ud83d"', '{"\\ud800":1}', nest(1010), nest(9000), `{"a":${nest(1005)}}`]) { const r = await say(t); assert.ok('error' in r, short(t)); assert.equal(w.size(), before, `${short(t)} records nothing`) }
  for (const t of ['9007199254740992', '0.1', '1e23', '4.35', '1e-7', nest(990)]) assert.ok('done' in await say(t), short(t))
  for (const [t, spec] of [['0.1000000000000000055511151231257827', 'a number that a binary64 cannot give back'], ['1e-400', 'a number that a binary64 cannot give back'], ['18446744073709551616', 'a number that a binary64 cannot give back'], [nest(1000), 'values nested more than 1,000 deep'], [nest(1001), 'values nested more than 1,000 deep']]) { const r = await say(t); w.note(`${short(t, 40)} is ${'error' in r ? 'an error' : 'taken'}`); w.readings(spec, t, r, { taken: { done: { refused: 'why' } }, 'an error': { error: 'why' } }) }
  // What is not JSON, or is nested more than 10,000 deep, is answered with id null.
  for (const t of [text(on, 'far', `{"value":${nest(12000)}}`), text(on, 'far', `{"value":${nest(200000)}}`), text(on, 'cut', '{"value":1}').slice(0, -1), text(on, 'bad', '{"value":tru}'), 'not json']) { const was = w.size(), n = s.orphans.length; s.raw(t); await s.stats(); assert.equal(s.orphans.length, n + 1, short(t)); assert.deepEqual([s.orphans.at(-1).id, typeof s.orphans.at(-1).error], [null, 'string'], short(t)); assert.equal(w.size(), was) }
  // Bytes that are not UTF-8.
  const was = w.size(), n = s.orphans.length, p = s.next('raw'); s.sent.set('raw', [{ op: 'act', id: 'raw' }]); p.catch(() => {}); const [a, b] = text(on, 'raw', '{"value":"|"}').split('|'); s.raw(Buffer.concat([Buffer.from(a), Buffer.from([0xff, 0xc3]), Buffer.from(b)])); await s.stats(); assert.ok(s.orphans.length > n || 'error' in (await p)); assert.equal(w.size(), was); await s.close(); w.sound()
})
check('errors', 'Anything it cannot do is an error, and nothing is recorded', async w => {
  const s = w.open(), on = await s.look(), m = stroke(), no = hash('nothing like it'), q = (more, made = m) => ({ ...s.request('human', made, { on }), ...more }), look = o => ({ op: 'look', session: on.session, core: 'canvas', ...o })
  const bad = [{ op: 'nope' }, {}, { op: 5 }, look({ core: undefined }), look({ session: undefined }), look({ core: 'nope' }), look({ core: 5 }), look({ state: no }), look({ state: nameOf(m) }), look({ follow: true, state: on.state }), { op: 'close' },
    ...[undefined, {}, { parts: [] }, 'x', null, { value: 1, parts: [no] }, { value: 1, parts: ['x'] }, { value: 1, parts: [5] }, { value: 1, parts: 'x' }, { value: 1, parts: [{ value: 1, parts: [] }] }].map(made => q({ made })), q({ by: undefined }), q({ by: '' }), q({ by: '😀'.repeat(101) }), q({ by: 5 }), q({ core: 'nope' }), q({ core: undefined }), q({ scene: undefined }), q({ scene: { value: { scene: SCENE, pending: [] } } }), q({ delivery: undefined }), q({ id: 'i'.repeat(201) }), q({ id: '😀'.repeat(201) }), look({ id: 'i'.repeat(201) })]
  for (const o of bad) await s.refuse(o)
  for (const t of ['not json', '[]', '5', '{"op":"look"', JSON.stringify(look({})), JSON.stringify(look({ id: '' })), JSON.stringify(look({ id: 7 })), JSON.stringify({ ...q({}), id: undefined }), text(on, '', '{"value":1}')]) { const was = w.size(), n = s.orphans.length; s.raw(t); await s.stats(); assert.ok(s.orphans.length === n + 1 && 'error' in s.orphans.at(-1), `${short(t)} is an error`); assert.equal(w.size(), was) }
  // Up to the limits. A character is a Unicode code point.
  await s.lands('😀'.repeat(100), m, { id: '😀'.repeat(200) }); await s.lands('human', m, { on, id: ' ' }); await s.close(); w.sound()
})
check('retries', 'A retry gives the same answer and nothing runs. If anything differs, it is an error', async w => {
  let s = w.use('odd').editors('human', 'ai').open(); const on = await s.look(), ai = await s.look('ai'), odd = await s.look('human', 'odd'), sent = [], P = nameOf(stroke(1)), go = async (by, made, o) => { const q = s.request(by, made, o), r = await s.good(q); sent.push([q, r]); return r }
  const a = await go('human', stroke(1), { on, id: 'land' }), two = await s.look(), third = await s.look('ai'); await go('human', erase(['#' + a.act], [P]), { on: two, id: 'erase' }); await go('ai', erase(['#' + a.act], [P]), { on: third, id: 'lose' }); await go('human', { value: 'no sense' }, { on, id: 'refuse' }); await go('human', { value: { odd: 'throw' } }, { on: odd, id: 'fail' })
  const again = async () => { const st = await s.stats(), size = w.size(); for (const [q, r] of sent) assert.deepEqual(await s.good(q), r, q.id); assert.equal(w.size(), size); const e = await s.stats(); assert.deepEqual([e.syncs, e.entries, e.crossings], [st.syncs, st.entries, st.crossings]) }
  await again(); await s.lands('human', stroke(5)); await again(); const q = sent[0][0]; assert.deepEqual(await s.good({ ...q, made: { parts: [], value: Object.fromEntries(Object.entries(q.made.value).reverse()) } }), sent[0][1], 'the same made, spelled otherwise')
  const wrong = [{ ...q, made: stroke(2) }, { ...q, delivery: two.view }, { ...q, scene: { ...q.scene, parts: [two.state] } }, { ...q, by: 'ai' }, { ...q, core: 'odd' }, { ...q, made: { ...q.made, parts: [P] } }, s.request('ai', stroke(1), { on: ai, id: 'land' }), s.request('human', stroke(1), { on: odd, id: 'land' })]; for (const y of wrong) await s.refuse(y); await s.close()
  s = w.open(); await s.session('human'); await s.session('ai'); await again(); for (const y of wrong) await s.refuse(y); await s.close(); w.sound()
})
check('same-id-at-once', 'The same act sent twice without waiting is one act', async w => {
  const s = w.open(), on = await s.look(), x = s.request('human', stroke(), { on, id: 'twice' }), [a, b] = await Promise.all([s.good(x), s.good(x)]); assert.deepEqual(a, b); assert.equal((await s.look()).places.length, 1); await s.close()
})
check('one-sync-an-entry', 'Every entry is one line and one sync, however many crossings it has; a session and a view too', async w => {
  const s = w.open(); let was = await s.stats(), size = w.size(); const first = was, step = async (f, why) => { const r = await f(), st = await s.stats(); assert.deepEqual([st.syncs - was.syncs, st.entries - was.entries], [1, 1], why); assert.equal(st.bytes - was.bytes, w.size() - size, 'bytes'); was = st; size = w.size(); return r }
  await step(() => s.session('human'), 'open'); const on = await step(() => s.look(), 'look'), a = await step(() => s.act('human', stroke(), { on }), 'stroke'), two = await step(() => s.look(), 'look'); await step(() => s.act('human', erase(['#' + a.act], [nameOf(stroke())]), { on: two }), 'erase'); await step(() => s.act('human', undo(a.act), { on }), 'lost undo'); await step(() => s.act('human', { value: 0 }, { on }), 'refused')
  assert.deepEqual(was.open, []); assert.equal(was.entries - first.entries, 7); await s.close(); assert.equal(was.crossings, read(w.bytes()).crossings.length); assert.equal(was.entries, read(w.bytes()).entries.length)
})
check('stdin-close', 'Closing stdin answers what was sent, then exits 0', async w => {
  const s = w.open(), on = await s.look(), all = Array.from({ length: 20 }, (_, i) => s.send(s.request('human', stroke(i), { on, id: 'c' + i }))); await s.close(); const r = await Promise.all(all); assert.ok(r.every(x => x?.state)); assert.equal(new Set(r.map(x => x.act)).size, 20)
})
check('index', 'index prints, for each function and input, the occurrences and their outputs. It is worked out and never kept', async w => {
  const s = w.open(), on = await s.look(), ai = await s.look('ai'); for (const by of ['human', 'human', 'ai']) await s.done(by, stroke(), { on: by === 'ai' ? ai : on }); await s.done('human', { value: 5 }, { on }); await s.close(); const was = w.bytes(), beside = fs.readdirSync(w.dir), r = w.tool('index'), got = r.lines(); assert.equal(r.code, 0); assert.ok(w.bytes().equals(was)); assert.deepEqual(fs.readdirSync(w.dir), beside)
  const sorted = l => l.map(x => canonical({ ...x, observed: [...x.observed].sort((a, b) => a.n - b.n) })).sort(); assert.deepEqual(sorted(got), sorted(index(read(was)))); assert.ok(got.some(x => new Set(x.observed.map(o => o.z)).size > 1), 'one scene and actor, two outputs')
})
