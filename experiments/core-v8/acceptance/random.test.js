'use strict'
const { suite, check, assert, short } = require('./lib/harness.js')
const { center, place, mark, draw, word, char, copy, combine, move, remove, undo, strokes, unmoved, origins, stem, arch, dot } = require('./lib/paper.js')
const { Model, list } = require('./lib/model.js')
const dice = seed => () => (seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648  // so a failure can be run again
const steps = Number(process.env.SKAI_STEPS || 260), seeds = (process.env.SKAI_SEEDS || '1,2,3,4').split(',').map(Number)

// The model and the build side by side, and what is needed to choose acts that mean something.
async function table(s, seed) {
  const next = dice(seed * 7919), pick = l => l[Math.floor(next() * l.length)], num = () => Math.round((next() * 200 - 100) * 4) / 4 + 0
  const model = new Model((await s.state()).handle), counts = {}, kinds = new Map(), byAct = new Map(), count = k => { counts[k] = (counts[k] || 0) + 1 }
  const step = async (output, by, { frame, version }, why) => {
    const judged = model.judge(output, by, version), was = output.value.op === 'combine' && await strokes(s, list(model.items)), r = await s.step(output, { by, frame })
    why = `${why}, ${by} from version ${model.versions.get(version)?.chain} of ${model.versions.size - 1}: ${short(output)}`
    assert.equal(r.status, { land: 'landed', lost: 'lost' }[judged.verdict], `${why}: ${judged.why ?? 'nothing it reached for had changed'}; received ${short(r.reply)}`)
    const state = await s.items()
    if (r.status === 'lost') {
      count(judged.why); const told = new Set(r.now), extra = judged.now && [...judged.now].filter(h => !told.has(h))
      if (judged.now) { assert.ok([...told].every(h => judged.now.has(h)), `${why}: \`now\` has something else: ${short(r.now)}`); assert.ok(extra.every(h => h === judged.copied), `${why}: \`now\` lacks ${extra}`); if (extra.length) model.note('`now` leaves out what was to be copied') }
      if (judged.undo) { assert.ok([...told].every(h => judged.may.has(h)), `${why}: \`now\` of an undo`); model.note(told.size ? 'a lost undo says what is there now' : 'a lost undo says nothing of what is there') }
      assert.deepEqual(state, list(model.items), why); return r
    }
    count(`${output.value.op} landed`); byAct.set(r.act, { by, frame: r.frame })
    try { model.landed(judged, { by, act: r.act, frame: r.frame, version: r.handle, state, parts: (await s.read(r.handle)).parts }) } catch (e) { e.message = `${why}: ${e.message}`; throw e }
    for (const i of state) if (!kinds.has(i.thing)) { const { value } = await s.read(i.thing); kinds.set(i.thing, { kind: value.path ? 'mark' : value.letter !== undefined ? 'char' : 'word', letter: value.letter }) }
    if (was) unmoved(was, await strokes(s, state), why); return r
  }
  // From each item there, by its `last` alone.
  const provenance = async () => { for (const i of model.items.values()) if (!i.gone) { const found = await origins(s, [i.last]); for (const act of i.acts) { const v = byAct.get(act), f = found.get(act); assert.ok(f, `an act of ${v.by} cannot be found from item ${short(i)}`); assert.deepEqual([f.actor, f.frame], [v.by, v.frame]) } } }
  // Something to send, chosen from what this actor was given. `undoing` is how often it undoes.
  const choose = (by, version, undoing) => {
    const all = list(model.versions.get(version).items), items = all.filter(i => !i.gone), i = pick(items), roll = next(), from = () => { const r = next(); return all.length && r < 0.05 ? pick(all).item : items.length && r < 0.5 ? pick(items).item : r < 0.6 ? center : undefined }
    const own = [...model.versions].filter(([, v]) => v.changes && v.by === by).map(([h]) => h)
    if (next() < undoing && own.length) { const r = next(); return undo(r < 0.05 ? pick([...model.versions.keys()]) : r < 0.4 ? own.at(-1) : r < 0.7 ? pick(own.slice(-8)) : own.findLast(h => model.versions.get(h).op !== 'undo' && model.judge(undo(h), by, version).verdict === 'land') ?? own.at(-1)) }
    const newer = i && model.items.get(i.item), last = i && (next() < 0.12 && !newer.gone ? newer.last : next() < 0.03 ? pick(all).last : i.last)
    if (!i || roll < (items.length > 7 ? 0.1 : 0.4)) return pick([() => draw(pick([stem, arch, dot]), num(), num(), from()), () => char(pick([...'hix']), num(), num(), from()), () => word(pick(['hi', 'ax']), num(), num(), from())])()
    if (roll < 0.62) return move(last, num(), num(), from()); if (roll < 0.76) return remove(last); if (roll < 0.86) return copy(newer.gone ? i.last : last === newer.last ? last : i.last, num(), num(), from())
    const kind = pick(['mark', 'char']), some = items.filter(i => kinds.get(i.thing).kind === kind).sort(() => next() - 0.5).slice(0, 1 + Math.floor(next() * 3))
    if (!some.length) return remove(i.last); return combine(...kind === 'mark' ? ['char', { letter: 'h' }] : ['word', { text: some.map(i => kinds.get(i.thing).letter).join('') }], some.map(i => i.last))
  }
  return { model, counts, next, pick, step, choose, provenance }
}

suite('several actors holding old frames, undoing often, against a second implementation', () => {
  for (const seed of seeds) check(`${steps} random acts, seed ${seed}: each lands or is lost as it must, every item agrees exactly, and every act and frame behind each is found`, { ms: 120000 }, async w => {
    let s = await w.canvas(); const t = await table(s, seed), { model } = t, people = ['human', 'ai', 'third'], held = {}
    for (let n = 0; n < steps; n++) {
      const by = t.pick(people); if (!held[by] || t.next() < 0.45) held[by] = { frame: await s.frame({ by }), version: model.now }
      await t.step(t.choose(by, held[by].version, 0.4), by, held[by], `seed ${seed}, step ${n}`); if (n % 40 === 39) await t.provenance()
    }
    await t.provenance(); const work = {}; for (const by of people) work[by] = await s.frame({ by }); await s.crawl(Object.values(work)); await s.close(); s = await w.canvas(); for (const by of people) assert.equal(await s.frame({ by }), work[by])
    for (const [h, v] of model.versions) assert.deepEqual(await s.items(h), list(v.items), 'every state is the same after a restart'); await s.close()
    w.note(`seed ${seed}: ${JSON.stringify(t.counts)}; where the spec is open: ${JSON.stringify(model.readings)}`); const lost = Object.entries(t.counts).filter(([k]) => !/landed/.test(k)).reduce((n, [, c]) => n + c, 0); assert.ok(lost >= steps / 10 && lost < steps * 0.8, `the random work should both land and lose, ${lost} of ${steps} were lost`)
  })
  for (const seed of [11, 12]) check(`pressing undo repeatedly walks back through everything an actor did, and undoing the undos brings it all back exactly, seed ${seed}`, { ms: 60000 }, async w => {
    const s = await w.canvas(), t = await table(s, seed), { model } = t, by = 'human', now = async () => ({ frame: await s.frame({ by }), version: model.now }), done = [], live = items => list(items).filter(i => !i.gone)
    while (done.length < 40) { const before = model.items, r = await t.step(t.choose(by, model.now, 0), by, await now(), 'making'); if (r.status === 'landed') done.push({ version: r.handle, before }) }
    const end = list(model.items), undone = []; for (const { version, before } of [...done].reverse()) { const r = await t.step(undo(version), by, await now(), 'walking back'); assert.equal(r.status, 'landed', r.why); undone.push(r.handle); assert.deepEqual((await s.live()), live(before), 'what is there is exactly what was, `last` included') }
    assert.deepEqual(await s.live(), []); for (const u of undone.reverse()) assert.equal((await t.step(undo(u), by, await now(), 'and forward')).status, 'landed'); assert.deepEqual(await s.items(), end); await s.close()
  })
  check('two actors each walk back through their own things, in turn, without getting in each other\'s way', { ms: 60000 }, async w => {
    const s = await w.canvas(), t = await table(s, 21), done = { human: [], ai: [] }, go = async (o, by) => { const r = await t.step(o, by, { frame: await s.frame({ by }), version: t.model.now }, 'in turn'); assert.equal(r.status, 'landed', r.why); return r.handle }
    const last = {}; for (let i = 0; i < 12; i++) for (const by of ['human', 'ai']) done[by].push(last[by] = await go(i % 4 === 0 ? draw(stem, i, i) : move(last[by], i, 0), by))
    for (let i = 11; i >= 0; i--) for (const by of ['ai', 'human']) await go(undo(done[by][i]), by); assert.deepEqual(await s.live(), []); await s.close()
  })
})
