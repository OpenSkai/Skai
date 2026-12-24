'use strict'
// Time and mass. Each situation is asserted exactly as SPEC.md words it, even where the
// formula beside it gives something else: AMBIGUOUS.md says which, with the numbers.
const { suite, check, heavy, fail, refused, assert, short, uuid } = require('./lib/harness.js')
const { stem, at } = require('./lib/paper.js')
const { walked, agree } = require('./lib/time.js')
const nowhere = 'h/' + '0'.repeat(64)
const note = (s, text, by = 'human', place = at()) => s.place('word', { text }, place, { by })
const find = (v, h) => v.seen.find(e => e.handle === h)
const tell = e => e ? `time ${e.time} mass ${e.mass.toFixed(4)}` : 'no time'
const heavier = (v, a, b, why) => assert.ok((find(v, a)?.mass ?? -1) > (find(v, b)?.mass ?? -1), `${why}: expected heavier, received ${tell(find(v, a))} against ${tell(find(v, b))}`)
const sooner = (v, a, b, why) => assert.ok((find(v, a)?.time ?? Infinity) < (find(v, b)?.time ?? Infinity), `${why}: expected sooner, received ${tell(find(v, a))} against ${tell(find(v, b))}`)

suite('situations', () => {
  check('1. what you just made is heavier than something equal you made before it', async w => {
    const s = await w.canvas(), all = []; for (let i = 0; i < 6; i++) { all.push(await note(s, 'same')); const v = await s.view(); for (const old of all.slice(0, -1)) heavier(v, all.at(-1), old, `note ${i + 1}`) } await s.close()
  })
  check('1. what you just picked up is heavier than something equal you made before it', async w => {
    const s = await w.canvas(), a = await note(s, 'same'), b = await note(s, 'same'), c = await note(s, 'same'); await s.hold([a]); let v = await s.view(); heavier(v, a, b, 'picked up'); heavier(v, a, c, 'picked up'); const other = await note(s, 'same', 'ai'); await s.hold([other]); v = await s.view(); heavier(v, other, c, 'another observer\'s, picked up'); await s.close()
  })
  // One observer makes everything, which is the plain reading.
  const crowd = async (s, unrelated, author = 'human') => { const n = await note(s, 'n'), rest = []; for (let i = 0; i < 10; i++) await note(s, 'p', author, at(i, 9, 1, n)); for (let i = 0; i < unrelated; i++) rest.push(await note(s, 'u')); return { n, rest } }
  check('2. a note ten others were placed from, followed by nine unrelated notes, is heavier than the newest of the nine', async w => {
    const s = await w.canvas(), { n, rest } = await crowd(s, 9); heavier(await s.view(), n, rest.at(-1), 'the note ten others were placed from'); await s.close()
  })
  check('2. one unrelated note from the middle is lighter than both', async w => {
    const s = await w.canvas(), { n, rest } = await crowd(s, 9), v = await s.view(); heavier(v, n, rest[4], 'the note ten others were placed from'); heavier(v, rest.at(-1), rest[4], 'the newest'); await s.close()
  })
  check('note: how many unrelated notes it takes to outweigh the note ten others were placed from', async w => {
    for (const author of ['human', 'ai']) { const s = await w.child().canvas(), { n } = await crowd(s, 0, author); let i = 0, v; do { const u = await note(s, 'u'); i++; v = await s.view(); if (find(v, u).mass >= find(v, n).mass) break } while (i < 30); w.note(`the ten placed by the ${author}: ${i} unrelated notes, then it has ${tell(find(v, n))}`); await s.close() }
  })
  check('3. picking an old note up again makes it sooner, and heavier than it was', async w => {
    for (const how of ['hold', 'move']) { const s = await w.child().canvas(), old = await note(s, 'old'); for (let i = 0; i < 8; i++) await note(s, 'new'); const was = find(await s.view(), old); await (how === 'hold' ? s.hold([old]) : s.do('move', { item: old, place: at(3, 3) })); const now = find(await s.view(), old); assert.ok(now.time < was.time && now.mass > was.mass, `${how}: was ${tell(was)}, now ${tell(now)}`); await s.close() }
  })
  check('4. while the AI makes fifty things of its own, nothing changes for the human: the same handles, times and masses', async w => {
    const s = await w.canvas(), a = await note(s, 'a'); await note(s, 'b', 'human', at(1, 1, 1, a)); const was = await s.view(); for (let i = 0; i < 50; i++) await note(s, 'x', 'ai'); assert.deepEqual(await s.view(), was); await s.close()
  })
  check('4. an AI that has held something of the human\'s adds its own things, but changes none of the times and masses already there', async w => {
    const s = await w.canvas(), a = await note(s, 'a'); await note(s, 'b', 'human', at(1, 1, 1, a)); await note(s, 'first', 'ai'); await s.hold([a], { by: 'ai' }); await note(s, 'answer', 'ai'); const was = await s.view(); for (let i = 0; i < 50; i++) await note(s, 'x', 'ai')
    const now = await s.view(); for (const e of was.seen) { const n = find(now, e.handle); assert.ok(n && n.time === e.time && Math.abs(n.mass - e.mass) < 1e-9, `${short(e)} became ${short(n)}`) } w.note(`the human then sees ${now.seen.length - was.seen.length} of the fifty`); await s.close()
  })
  // The human asks. `before` and `after` are what the AI made without holding anything of the human's at the time.
  const asked = async (s, before) => { const x = []; for (let i = 0; i < before; i++) x.push(await note(s, 'before', 'ai')); const q = await note(s, 'why?'); await s.hold([q], { by: 'ai' }); const answer = await note(s, 'because', 'ai'), later = [await note(s, 'later', 'ai'), await note(s, 'later', 'ai')]; return { before: x, answer, later, v: await s.view() } }
  check('5. the human sees the answer without searching, though it names nothing', async w => {
    for (const before of [0, 3]) { const s = await w.child().canvas(), { answer, v } = await asked(s, before); assert.ok(find(v, answer), `the answer has no time, received ${short(v)}`); await s.close() }
  })
  check('5. the answer is sooner than what the AI went on to make after it', async w => {
    for (const before of [0, 3]) { const s = await w.child().canvas(), { answer, later, v } = await asked(s, before); for (const x of later) sooner(v, answer, x, 'the answer'); await s.close() }
  })
  check('5. the answer is sooner than what the AI had made before it held the question', async w => {
    const s = await w.canvas(), { answer, before, v } = await asked(s, 3); for (const x of before) sooner(v, answer, x, 'the answer'); await s.close()
  })
  check('6. two notes that share letters, by observers who never held anything of each other\'s, have no time between them', async w => {
    const s = await w.canvas(), a = await note(s, 'hello'), b = await note(s, 'hello', 'ai'), things = [(await s.item(a)).thing, (await s.item(b)).thing]; assert.equal(things[0], things[1], 'the very same word'); await note(s, 'hell'); await note(s, 'hell', 'ai')
    assert.ok(!find(await s.view(), b)); assert.ok(!find(await s.view({ by: 'ai' }), a)); assert.ok(!find(await s.view({ from: a }), b)); assert.ok(!find(await s.view({ from: b }), a)); await s.close()
  })
  check('6. the same when both observers began by holding nothing', async w => {
    const s = await w.canvas(); await s.hold([]); await s.hold([], { by: 'ai' }); const a = await note(s, 'mine'), b = await note(s, 'yours', 'ai'); const v = await s.view(); assert.ok(find(v, a)); assert.ok(!find(v, b), `the human sees the other's note, ${tell(find(v, b))}: are their first revisions one handle?`); await s.close()
  })
})

suite('the projection, one rule at a time', () => {
  check('without a revision of the observer, from is null and seen is empty', async w => {
    const s = await w.canvas(), none = { from: null, seen: [] }; assert.deepEqual(await s.view(), none); await note(s, 'a'); assert.deepEqual(await s.view({ by: 'nobody' }), none); assert.equal((await s.observer('nobody')).handle, null, 'viewing did not make an observer'); await s.close()
  })
  check('from left out is the current revision of the observer in by, "human" if that is left out too', async w => {
    const s = await w.canvas(); await note(s, 'a'); await note(s, 'b', 'ai'); for (const by of [undefined, 'human', 'ai']) { const v = await s.view({ by }), { handle } = await s.observer(by); assert.equal(v.from, handle); assert.deepEqual(await s.view({ from: handle, by: 'nobody' }), v) } await s.close()
  })
  check('the root\'s previous is not a step, and an observer\'s is', async w => {
    const s = await w.canvas(), a = await note(s, 'a'), b = await note(s, 'b', 'ai'), c = await note(s, 'c'), v = await s.view(); assert.deepEqual(v.seen.map(e => [e.handle, e.time, e.mass]), [[c, 1, 1], [a, 2, 0.5]]); assert.ok(!find(v, b)); await s.close()
  })
  check('a revision of the root that has been undone is not walked, and refers to nothing', async w => {
    const s = await w.canvas(), a = await note(s, 'a'); for (let i = 0; i < 3; i++) await note(s, 'b', 'human', at(1, 1, 1, a)); const gone = [(await s.state()).handle]; for (let i = 0; i < 3; i++) gone.push(await s.undo()); gone.pop()
    const v = await agree(s, await walked(s, { made: gone }), {}); assert.deepEqual(v.seen.map(e => e.handle), [a]); await s.close()
  })
  check('a reference counts once, however often it lists the handle', async w => {
    const s = await w.lab(), a = await s.do('run', { value: { n: 1 } }), b = await s.do('run', { value: { n: 2 }, parts: [a, 'input', a, a] }), v = await agree(s, await walked(s), {}); assert.deepEqual(find(v, b), { handle: b, time: 1, mass: 1 }); await s.close()
  })
  check('what a thing is made of is never a step, even when it is made of a revision', async w => {
    const s = await w.lab(), a = await s.do('run', { value: { n: 1 } }, { by: 'ai' }), b = await s.do('run', { do: [{ core: 'node', args: { value: { on: 1 }, parts: [a] } }], parts: [0], value: { n: 2 } }), v = await agree(s, await walked(s), {}); assert.deepEqual(v.seen.map(e => e.handle), [b]); await s.close()
  })
  check('from any walked handle: a revision, an input, also of what was undone, and an observer\'s earlier revision', async w => {
    const s = await w.canvas(), a = await note(s, 'a'), b = await note(s, 'b', 'ai', at(1, 1, 1, a)), c = await note(s, 'c'); await s.undo(); const all = await walked(s, { made: [c] }); for (const from of all.keys()) await agree(s, all, { from }); assert.ok(all.size >= 9, `${all.size}`); assert.ok(find(await s.view({ from: a }), b)); await s.close()
  })
  check('from anything else shows nothing', async w => {
    const s = await w.canvas(); await s.mount('d'); const a = await note(s, 'a'), gone = await note(s, 'b'), d = await s.place('word', { text: 'd' }, at(), { target: 'd' }); await s.undo(); const { thing } = await s.item(a)
    for (const [what, from] of Object.entries({ 'a thing': thing, 'an undone revision': gone, 'an unknown handle': nowhere, 'another canvas\'s revision': d, text: 'x', 'a number': 7 })) { const r = await s.ask('view', { target: 'c', from }); if (!refused(r)) assert.deepEqual(r.value?.seen, [], `${what}: ${short(r)}`); w.note(`${what} is ${refused(r) ? 'refused' : 'answered with nothing'}`) } await s.close()
  })
  check('the same after a restart', async w => {
    let s = await w.canvas(); const a = await note(s, 'a'); await note(s, 'b', 'ai', at(1, 1, 1, a)); await s.do('move', { item: a, place: at(2, 2) }); await note(s, 'c'); await s.undo(); const views = async () => { const all = await walked(s); return [await agree(s, all, {}), await agree(s, all, { by: 'ai' })].map(v => [v.from, v.seen.map(e => [e.handle, e.time, e.mass.toFixed(9)]).sort()]) }, was = await views(); await s.close(); s = await w.canvas(); assert.deepEqual(await views(), was); await s.close()
  })
})

suite('viewing changes nothing', () => {
  check('view is not recorded: the same id gives a new answer', async w => {
    const s = await w.canvas(), id = uuid(), a = await note(s, 'a'); assert.deepEqual((await s.view({ id })).seen.map(e => e.handle), [a]); const b = await note(s, 'b'); assert.deepEqual((await s.view({ id })).seen.map(e => e.handle), [b, a]); const r = await s.dispatch('c', 'place', { core: 'word', args: { text: 'c' }, place: at() }, { id }); assert.equal(r.value.status, 'ok', 'an id only used to view is still free'); assert.equal((await s.items()).length, 3); await s.close()
  })
  check('the same work with and without views gives the same replies, states and journal, also after a restart', async w => {
    const run = async views => {
      const x = w.child(), out = []; let s = await x.canvas(), n = 0; const id = () => `00000000-0000-4000-8000-${String(++n).padStart(12, '0')}`, look = async () => { if (views) for (const by of ['human', 'ai', 'nobody']) { const v = await s.view({ by }); for (const e of v.seen.slice(0, 3)) await s.view({ from: e.handle, by }) } }
      const go = async f => { out.push(await f()); await look() }; let a; await go(async () => a = await s.place('word', { text: 'a' }, at(), { id: id() })); await go(() => s.place('mark', { path: stem }, at(3, 3, 1, a), { id: id(), by: 'ai' })); await go(() => s.do('move', { item: a, place: at(9, 9) }, { id: id() })); await go(() => s.hold([a], { id: id(), by: 'ai' })); await go(() => s.undo({ id: id() })); await s.close(); s = await x.canvas(); await look(); await go(() => s.place('word', { text: 'z' }, at(), { id: id() }))
      out.push(await s.state(), await s.observer(), await s.observer('ai'), await s.observer('nobody')); await s.ask('flush', {}); out.push(x.size()); await s.close(); return out
    }
    assert.deepEqual(await run(true), await run(false))
  })
})

suite('random histories against a second implementation', () => {
  const dice = seed => () => (seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648
  const people = ['human', 'ai', 'guest']
  // Compares every observer and some other starting points now and then, and every one at the end.
  const history = (w, open, act, steps) => Promise.all([1, 2, 3].map(seed => heavy(async () => {
    const x = w.child(); let s = await open(x); const next = dice(seed * 6151), pick = l => l[Math.floor(next() * l.length)], made = []; let all = new Map()
    const compare = async (why, starts) => { all = await walked(s, { people, made }); for (const by of people) await agree(s, all, { by }, why); for (const from of starts([...all.keys()])) await agree(s, all, { from }, why) }
    for (let n = 1; n <= steps; n++) { const h = await act({ s, next, pick, made, all, by: pick(people), n }); if (h && !made.includes(h)) made.push(h); if (n % 5 === 0) await compare(`seed ${seed}, step ${n}`, l => [pick(l), pick(l), pick(l)]) }
    await compare(`seed ${seed}, at the end`, l => l); await s.close(); s = await open(x); await compare(`seed ${seed}, after a restart`, l => l.slice(0, 10)); w.note(`seed ${seed}: ${all.size} walked handles`); await s.close()
  })))
  check('on the canvas: placing, moving, combining, removing, undoing and holding by three observers', { ms: 90000 }, w => history(w, x => x.canvas(), async ({ s, next, pick, by }) => {
    const items = await s.items(), roll = next(), some = l => l.filter(() => next() < 0.3).slice(0, 3), from = () => items.length && next() < 0.5 ? pick(items).item : null
    if (roll < 0.45 || !items.length) return next() < 0.5 ? s.place('mark', { path: stem }, at(1, 1, 1, from()), { by }) : note(s, pick(['hi', 'a', 'ah']), by, at(2, 2, 1, from()))
    if (roll < 0.57) { const r = await s.dispatch('c', 'move', { item: pick(items).item, place: at(3, 3, 1, from()) }, { by }); return r.value.handle }
    if (roll < 0.65) return s.do('remove', { item: pick(items).item }, { by })
    if (roll < 0.75) { const marks = []; for (const i of items) if (/^mark@/.test((await s.read(i.thing)).definition.producer)) marks.push(i.item); const l = some(marks); if (l.length) return s.place('char', { letter: 'h' }, undefined, { by, items: l }) }
    if (roll < 0.83) { await s.undo({ by }); return }
    await s.hold(some(await s.chain((await s.state()).handle)), { by })
  }, 70))
  // Here a revision can be made from anything at all, so this one knows no canvas.
  check('in an application of our own, where revisions depend on any handle and undone ones can come back', { ms: 90000 }, w => history(w, x => x.lab(), async ({ s, next, pick, made, all, by, n }) => {
    const roll = next(), any = [...all.keys(), ...made], some = () => Array.from({ length: Math.floor(next() * 4) }, () => any.length ? pick(any) : 'input')
    if (roll < 0.6 || !made.length) return s.do('run', { do: [{ core: 'node', args: { value: { n: n % 3 }, parts: some() } }], parts: [...some(), ...(next() < 0.5 ? [0] : []), ...(next() < 0.7 ? ['input'] : [])], value: { n } }, { by })
    if (roll < 0.75) { const { handle } = await s.state(); if (!handle) return; await s.undo({ by }); if (next() < 0.5) return; const v = await s.read(handle), again = await s.do('run', { parts: v.definition.dependencies, value: v.value }, { by }); assert.equal(again, handle, 'the same change to the same revision is the same handle'); return again }
    const l = await s.chain((await s.state()).handle); await s.hold(l.filter(() => next() < 0.2).slice(0, 4), { by })
  }, 70))
})
