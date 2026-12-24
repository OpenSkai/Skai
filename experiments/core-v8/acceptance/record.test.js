'use strict'
const { suite, check, fail, assert, short, hash, nameOf, actorHandle, coreHandle, runHandle, uuid } = require('./lib/harness.js')
const { mark, place, draw, word, move, remove, stem, arch, dot } = require('./lib/paper.js')
const nowhere = 'h/' + '0'.repeat(64), beginning = hash('canvas'), ai = { by: 'ai' }
// The journal's size once everything is flushed. Flushing may itself write something.
const size = async (s, w) => { await s.ask('flush', {}); const a = w.size(); await s.ask('flush', {}); return { at: w.size(), idle: w.size() - a } }

suite('names and beginnings', () => {
  check('the root begins as its name with no parts, an actor\'s work as the actor\'s own handle, and a history ends there', async w => {
    const s = await w.canvas(); assert.deepEqual(await s.state(), { handle: beginning, state: { items: [] } }); assert.deepEqual(await s.read(beginning), { handle: beginning, value: 'canvas', parts: [] })
    for (const by of ['human', 'ai', 'Zoë 日本']) { const f = await s.frame({ by }); assert.equal(f, hash({ frame: ['canvas', by] }, [actorHandle(by), beginning, actorHandle(by)])); assert.deepEqual((await s.read(actorHandle(by))).value, { actor: by }) }
    const versions = [beginning]; for (let i = 0; i < 4; i++) versions.push(await s.land(draw(stem, i), i % 2 ? ai : {})); assert.deepEqual(await s.chain((await s.state()).handle), versions)
    let h = await s.work('ai'), n = 0; while ((await s.read(h)).value === 'work') { const { parts } = await s.read(h); assert.equal(parts.length, 2); assert.equal(parts[1], versions[4 - 2 * n++]); h = parts[0] } assert.deepEqual([h, n], [actorHandle('ai'), 2]); await s.close()
  })
  check('`by` is human if left out', async w => { const s = await w.canvas(), r = await s.ask('frame', { target: 'c' }); assert.equal(r.value.handle, hash({ frame: ['canvas', 'human'] }, [actorHandle('human'), beginning, actorHandle('human')])); await s.close() })
  check('an actor may not have the root\'s name', async w => {
    const s = await w.canvas(), frame = await s.frame(); fail(await s.ask('frame', { target: 'c' }, { by: 'canvas' }), 'frame'); fail(await s.act(draw(stem), { frame, by: 'canvas' }), 'act'); assert.equal((await s.state()).handle, beginning); await s.close()
  })
  check('everything reachable from a frame is a handle that can be read and is the hash of its value and parts', async w => {
    const s = await w.canvas(), a = await s.land(word('hello')); await s.land(move(a, 3, 3), ai); await s.lose(move(a, 4, 4)); const all = await s.crawl([await s.frame(), await s.frame(ai)]); assert.ok(all.size > 20, `${all.size} handles`); await s.close()
  })
})

suite('frame', () => {
  check('if nothing has changed it is the same handle and nothing is written; any act of the actor or on the root changes it', async w => {
    const s = await w.canvas(); await s.land(draw(stem)); const f = await s.frame(), g = await s.frame(ai), was = await size(s, w); for (let i = 0; i < 20; i++) { assert.equal(await s.frame(), f); assert.equal(await s.frame(ai), g) } const now = await size(s, w); assert.equal(now.at - was.at, 2 * was.idle, `the journal grew by ${now.at - was.at} bytes`)
    // A frame is not a version, so this is certain to be lost.
    await s.lose(move(f, 1, 1)); assert.notEqual(await s.frame(), f, 'its own lost act is in its work'); assert.equal(await s.frame(ai), g, 'but is nothing to the AI'); await s.land(draw(dot)); assert.notEqual(await s.frame(ai), g); await s.close()
  })
  check('`of` lists what the actor subscribes to, in that order', async w => {
    const s = await w.canvas(); await s.frame(ai); await s.land(draw(stem)); const v = (await s.state()).handle, mine = await s.work(), its = await s.work('ai')
    for (const [of, parts] of [[['canvas'], [v]], [['human', 'canvas'], [mine, v]], [['canvas', 'human', 'ai'], [v, mine, its]]]) assert.equal(await s.frame({ of }), hash({ frame: of }, [actorHandle('human'), ...parts])); await s.land(draw(arch), { frame: await s.frame({ of: ['canvas', 'human', 'ai'] }) }); fail(await s.ask('frame', { target: 'c', of: ['canvas', 'nobody'] }), 'a name that does not exist'); await s.close()
  })
  check('what an actor reaches for must be in its own frame: a frame without the root shows it nothing', async w => {
    const s = await w.canvas(), a = await s.land(draw(stem)), frame = await s.frame({ of: ['human'] }); await s.lose(move(a, 1, 1), { frame }); await s.lose(draw(arch, 0, 0, a), { frame }); await s.land(draw(arch), { frame }); await s.close()
  })
})

suite('whose frame it is', () => {
  check('the same names asked for by two actors are two frames, and an old frame of one\'s own is good after a restart', async w => {
    let s = await w.canvas(); const of = ['canvas'], mine = await s.frame({ of }), its = await s.frame({ ...ai, of }); assert.notEqual(mine, its); await s.refuse(draw(stem), { frame: its }); await s.refuse(draw(stem), { ...ai, frame: mine }); await s.land(draw(stem), { frame: mine }); await s.land(draw(arch), { ...ai, frame: its }); await s.close()
    s = await w.canvas(); await s.refuse(draw(stem), { frame: its }); await s.land(draw(stem, 1), { frame: mine }); await s.land(draw(arch, 1), { ...ai, frame: its }); await s.close()
  })
})

suite('act', () => {
  check('every handle of an act that lands, and of one that is lost, is exactly as described', async w => {
    // `step` recomputes and reads back all of them. Here they are spelled out once more, without it.
    const s = await w.canvas(), frame = await s.frame(), out = draw(stem, 4, 5), r = await s.act(out, { frame }), output = hash({ op: 'place', dx: 4, dy: 5 }, [hash({ path: stem })]), act = hash('run', [hash({ actor: 'human' }), frame, output]), input = hash('act', [beginning, act]); assert.equal(r.value.status, 'landed')
    for (const h of [output, act, input, hash('run', [coreHandle('canvas'), input, r.value.handle])]) await s.read(h); const v = await s.read(r.value.handle); assert.equal(v.parts[0], beginning); assert.deepEqual([...v.parts.slice(1)].sort(), [act, hash({ path: stem })].sort()); assert.equal(await s.work(), hash('work', [actorHandle('human'), r.value.handle]))
    const gone = await s.step(move(beginning, 1, 1)); assert.equal(gone.status, 'lost'); assert.equal(gone.handle, hash({ lost: gone.why }, [gone.act, ...gone.now])); await s.close()
  })
  check('a part is a name, or another {value, parts} to record along with it, to any depth', async w => {
    const s = await w.canvas(), l = { value: { letter: 'l', at: [{ dx: 0, dy: 0 }] }, parts: [mark(stem)] }, both = { value: { text: 'll', at: [{ dx: 0, dy: 0 }, { dx: 9, dy: 0 }] }, parts: [l, nameOf(l)] }
    const c = await s.land(place(l)); assert.equal((await s.item(c)).thing, nameOf(l)); const v = await s.land(place(both)); assert.equal((await s.item(v)).thing, nameOf(both)); await s.crawl([nameOf(both)]); await s.land(place(nameOf(both), 5, 5)); await s.close()
  })
  check('malformed, naming a handle that is not recorded, or something other than a frame of this actor: refused, and leaves nothing behind', async w => {
    let s = await w.canvas(); const a = await s.land(draw(stem)), frame = await s.frame(), its = await s.frame(ai), shared = await s.frame({ of: ['canvas', 'human', 'ai'] }), state = await s.state(), fresh = { path: [[0, 0], [77, 77]] }, kept = await size(s, w), root = (await s.state()).handle
    const never = hash({ frame: ['canvas', 'human'] }, [actorHandle('human'), beginning, hash('work', [actorHandle('human'), nowhere])])
    const good = place(mark(fresh.path)), cases = [
      ['no output', undefined, frame], ['text', 'h', frame], ['a name as output', a, frame], ['no parts', { value: 1 }, frame], ['no value', { parts: [mark(fresh.path)] }, frame], ['parts not a list', { value: 1, parts: 'x' }, frame], ['a part that is a number', { value: 1, parts: [mark(fresh.path), 7] }, frame], ['a part that is null', { value: 1, parts: [null] }, frame], ['a part without parts', { value: 1, parts: [{ value: fresh }] }, frame], ['a part that is no name', { value: 1, parts: ['nonsense'] }, frame],
      ['an unknown part', { value: 1, parts: [mark(fresh.path), nowhere] }, frame], ['an unknown part inside a part', place({ value: { letter: 'l', at: [] }, parts: [mark(fresh.path), nowhere] }), frame],
      ['no frame', good, undefined], ['an unknown frame', good, nowhere], ['a frame of its own that never was', good, never], ['its own work', good, hash({ actor: 'human' })], ['the AI\'s frame', good, its], ['something that is not a frame', good, root], ['a mark as a frame', good, hash({ path: stem })]]
    for (const [why, output, f] of cases) { const r = await s.ask('act', { target: 'c', ...(f && { frame: f }), ...(output !== undefined && { output }) }); fail(r, why); assert.equal(await s.frame(), frame, `${why}: the actor's work is as it was`) }
    const theirs = await s.act(good, { ...ai, frame: shared }); fail(theirs, 'a frame that shows the AI\'s work, but is the human\'s'); await s.unreadable(hash(fresh), 'a part of a refused act'); await s.unreadable(nameOf(good), 'the output of a refused act'); assert.deepEqual(await s.state(), state)
    const now = await size(s, w); assert.equal(now.at - kept.at, 2 * kept.idle, `refused acts added ${now.at - kept.at} bytes`); await s.close(); s = await w.canvas(); await s.unreadable(hash(fresh), 'after a restart'); assert.deepEqual(await s.state(), state); await s.close()
  })
  check('an actor may not make a handle the supervisor makes, as the output or inside it', async w => {
    const s = await w.canvas(), a = actorHandle('human'), f = await s.frame(), forged = [[{ actor: 'boss' }], [{ core: 'canvas', app: 'x', version: 1 }], [{ frame: ['canvas'] }, [beginning]], ['run', [a, f, beginning]], ['work', [a, beginning]], [{ lost: 'never' }, [beginning]]].map(([value, parts = []]) => ({ value, parts }))
    for (const x of forged) { await s.refuse(x, {}, short(x)); await s.refuse(place(x), {}, short(x)); await s.refuse(place({ value: { any: 1 }, parts: [x] }), {}, short(x)); await s.unreadable(nameOf(x), short(x)) } await s.land(draw(stem)); await s.close()
  })
  check('an act the canvas cannot make sense of is not malformed: it is recorded and lost', async w => {
    const s = await w.canvas(); for (const value of [{ op: 'paint' }, null, 7, 'text', [], {}, { op: 'constructor' }, { op: '__proto__' }]) await s.lose({ value, parts: [] }, {}, short(value)); await s.close()
  })
  check('a lost act is kept: all it was made of, and what was there, also after a restart', async w => {
    let s = await w.canvas(); const a = await s.land(draw(stem)), frame = await s.frame(), v = await s.land(move(a, 1, 1), ai), r = await s.lose(move(a, 2, 2), { frame }); await s.close(); s = await w.canvas(); for (const h of [r.act, r.input, r.landing, r.handle]) await s.crawl([h]); assert.deepEqual((await s.read(r.handle)).parts, [r.act, v]); await s.close()
  })
  check('one frame can be used for several acts, and the frame says what its actor had seen', async w => {
    const s = await w.canvas(), frame = await s.frame(), vs = []; for (let i = 0; i < 3; i++) vs.push(await s.land(draw(stem, i), { frame })); assert.deepEqual((await s.items()).map(i => i.item), vs); await s.close()
  })
  check('acts that arrive at once land one at a time, in the order they arrive, and nobody waits for a slow actor', async w => {
    const s = await w.canvas(); await s.frame({ by: 'slow' }); const people = ['human', 'ai', 'third'], frames = []; for (const by of people) frames.push(await s.frame({ by }))
    const rs = await Promise.all(Array.from({ length: 30 }, (_, i) => s.act(draw(stem, i), { by: people[i % 3], frame: frames[i % 3] }))); assert.deepEqual((await s.items()).map(i => [i.item, i.dx]), rs.map((r, i) => [r.value.handle, i])); assert.deepEqual((await s.chain((await s.state()).handle)).slice(1), rs.map(r => r.value.handle))
    const a = rs[0].value.handle, race = await Promise.all(people.map(async (by, i) => s.act(move(a, i, 100), { by, frame: await s.frame({ by }) }))); assert.equal(race.filter(r => r.value.status === 'landed').length, 1, 'one of three wins'); await s.close()
  })
})

suite('exact retries', () => {
  check('a retry of an act that landed, and of one that was lost, gives the original reply, though it would come out differently now', async w => {
    let s = await w.canvas(); const a = await s.land(draw(stem)), frame = await s.frame(), v = await s.land(move(a, 1, 1), ai), ids = [uuid(), uuid()], lost = await s.act(move(a, 2, 2), { frame, id: ids[0] }), next = await s.frame(), won = await s.act(move(v, 3, 3), { frame: next, id: ids[1] }); assert.deepEqual([lost.value.status, won.value.status], ['lost', 'landed'])
    for (let round = 0; round < 3; round++) { const was = [await s.state(), await s.frame()]; for (let i = 0; i < 2; i++) { const r = await s.act([move(a, 2, 2), move(v, 3, 3)][i], { frame: [frame, next][i], id: ids[i] }); assert.deepEqual(r.value, [lost, won][i].value) } assert.deepEqual([await s.state(), await s.frame()], was); await s.land(draw(dot, round)); if (round) { await s.close(); s = await w.canvas() } } await s.close()
  })
  check('a refused act runs again if retried', async w => {
    const s = await w.canvas(), id = uuid(), frame = hash({ frame: ['canvas', 'human'] }, [actorHandle('human'), beginning, actorHandle('human')]); fail(await s.act(draw(stem), { frame, id }), 'before the frame was asked for'); assert.equal(await s.frame(), frame); assert.equal((await s.act(draw(stem), { frame, id })).value.status, 'landed'); await s.close()
  })
})

suite('state', () => {
  check('the root\'s state at any version is as it was then, also after a restart; anything else is refused', async w => {
    let s = await w.canvas(); const a = await s.land(draw(stem)), kept = [[beginning, { items: [] }]]; const add = async () => { const { handle, state } = await s.state(); kept.push([handle, state]) }; await add(); const b = await s.land(word('hi', 1, 1, a), ai); await add(); const m = await s.land(move(a, 5, 5)); await add(); await s.land(remove(m)); await add(); assert.equal((await s.item(b)).from, a)
    for (let round = 0; round < 2; round++) { for (const [h, state] of kept) assert.deepEqual(await s.state(h), { handle: h, state }); for (const h of [nowhere, 'x', 7, hash({ path: stem }), actorHandle('human'), await s.frame()]) fail(await s.ask('state', { target: 'c', handle: h }), `state at ${h}`); await s.close(); s = await w.canvas() } await s.close()
  })
})
