'use strict'
// Questions the spec leaves open. Each check prints what it saw and fails only if the
// answer is inconsistent. The questions are listed in AMBIGUOUS.md.
const { suite, check, refused, assert, short, uuid } = require('./lib/harness.js')
const { stem, arch, dot, at, strokes, unmoved } = require('./lib/paper.js')
const { walked, agree } = require('./lib/time.js')
const said = r => refused(r) ? `refused (${short(r.value.error, 90)})` : short(r.value, 160)

suite('open questions', () => {
  check('note: holding a revision since undone, and the same one twice', async w => {
    const s = await w.canvas(), a = await s.place('word', { text: 'a' }, at()), b = await s.place('word', { text: 'b' }, at()); await s.undo(); const r = await s.ask('hold', { target: 'c', handles: [b] }); w.note(`undone: ${said(r)}`); if (!refused(r)) assert.deepEqual((await s.view()).seen.map(e => e.handle), [a], 'an undone revision is not walked'); const t = await s.ask('hold', { target: 'c', handles: [a, a] }); w.note(`twice: ${refused(t) ? said(t) : `held ${(await s.observer()).holds.length} times`}`); await s.close()
  })
  check('note: a core that still returns hold', async w => {
    w.file('lab', 'cores/lab.js', 'module.exports = { *make(state, { args }) { return { value: { n: args.n }, parts: [], ...(args.hold && { hold: args.hold }) } }, add(s, m) { return m.value } }'); const s = await w.lab(), a = await s.do('run', { n: 1 }), r = await s.dispatch('c', 'run', { n: 2, hold: [a] }); w.note(said(r)); assert.deepEqual((await s.observer()).holds, [refused(r) ? a : r.value.handle], 'the root\'s current revision, whatever a core says'); await s.close()
  })
  check('note: state of a new canvas and of an observer that never acted', async w => {
    const s = await w.canvas(), r = await s.ask('state', { target: 'c' }), o = await s.ask('state', { target: 'c', name: 'ai' }); assert.equal(r.value.handle, null, short(r)); assert.ok(!(r.value.state?.items?.length)); w.note(`root ${said(r)}; observer ${said(o)}`); await s.place('word', { text: 'hi' }, at()); w.note(`an observer's state looks like ${short((await s.state('human')).state)}, made by ${(await s.read((await s.observer()).handle)).definition.producer}`); await s.close()
  })
  check('note: undo before the first revision', async w => {
    const s = await w.canvas(), r = await s.ask('undo', { target: 'c' }); if (!refused(r)) assert.deepEqual(r.value, { status: 'ok', handle: null }); w.note(said(r)); assert.equal((await s.state()).handle, null); w.note(`the observer then ${(await s.observer()).handle ? 'has a revision holding nothing' : 'has no revision'}`); await s.close()
  })
  check('note: whether hold and undo are flushed, and changes of an application of our own', async w => {
    const s = await w.lab(), a = await s.dispatch('c', 'run', { value: { n: 1 } }), b = await s.ask('hold', { target: 'c', handles: [] }), c = await s.ask('undo', { target: 'c' }); w.note(`saved: our dispatch ${a.saved}, hold ${b.saved}, undo ${c.saved}`); await s.close()
  })
  check('note: a canvas placed on a canvas, as its first revision', async w => {
    let s = await w.canvas(); const r = await s.dispatch('c', 'place', { core: 'canvas', op: 'place', args: { core: 'word', args: { text: 'hi' }, place: at() }, place: at() }); w.note(said(r)); const live = await s.state(); if (refused(r)) assert.equal(live.handle, null); await s.close(); s = await w.canvas(); assert.deepEqual(await s.state(), live, 'the first dependency looks like a revision before it, but is not'); await s.close()
  })
  check('note: a name mounted but never used, then mounted as another app after a restart', async w => {
    let s = await w.canvas(); await s.close(); s = w.open(); const r = await s.ask('mount', { name: 'c', app: 'lab' }); w.note(`${said(r)}. Mounts are said not to be recorded, yet a name always belongs to the same app`); await s.close()
  })
  check('note: an id reused with other content, and for another target', async w => {
    const s = await w.canvas(); await s.mount('d'); const id = uuid(), a = await s.dispatch('c', 'place', { core: 'word', args: { text: 'a' }, place: at() }, { id }), b = await s.dispatch('c', 'place', { core: 'word', args: { text: 'b' }, place: at() }, { id }), d = await s.dispatch('d', 'place', { core: 'word', args: { text: 'a' }, place: at() }, { id }), tell = r => refused(r) ? said(r) : r.value.handle === a.value.handle ? 'the original reply' : 'run again'
    assert.equal((await s.items()).length, 1, 'one id is one request'); w.note(`other content: ${tell(b)}; other target: ${tell(d)}, which then has ${(await s.items('d')).length} items`); await s.close()
  })
  check('note: reading a handle made by another mounted application', async w => {
    const s = await w.canvas(); await s.mount('l', 'lab'); const a = await s.place('word', { text: 'a' }, at()); w.note(`read ${said(await s.ask('read', { target: 'l', handle: a }))}; hold ${said(await s.ask('hold', { target: 'l', handles: [a] }))}`); await s.close()
  })
  check('note: something else placed from a part that is combined away', async w => {
    const s = await w.canvas(), a = await s.place('mark', { path: stem }, at(1, 1)), b = await s.place('mark', { path: arch }, at(1, 8, 1, a)), c = await s.place('mark', { path: dot }, at(3, 3, 1, b)), was = await strokes(s, await s.items()), n = await s.place('char', { letter: 'h' }, undefined, { items: [a, b] }); unmoved(was, await strokes(s, await s.items()), 'combined'); const { from } = await s.item(c); w.note(`it is then placed from ${from === n ? 'the new item' : from === null ? 'the center' : from}`); await s.close()
  })
  check('note: items together with a place, items listed twice, and text that does not match its chars', async w => {
    const s = await w.canvas(), a = await s.place('char', { letter: 'a' }, at(5, 5)), b = await s.place('char', { letter: 'b' }, at(20, 5)), go = async (args, more) => { const r = await s.dispatch('c', 'place', { core: 'word', args, items: [a, b], ...more }); const out = refused(r) ? said(r) : 'accepted, ' + short((({ item, thing, ...p }) => p)((await s.items()).at(-1))) + ' text ' + short((await s.read((await s.items()).at(-1).thing)).value.text); if (!refused(r)) await s.undo(); return out }
    w.note(`with a place: ${await go({ text: 'ab' }, { place: at(90, 90) })}; twice: ${await go({ text: 'aa' }, { items: [a, a] })}; mismatch: ${await go({ text: 'xyz' })}; no text: ${await go({})}`); assert.equal((await s.items()).length, 2); await s.close()
  })
  check('note: a char made from chars, and a word made from marks', async w => {
    const s = await w.canvas(), a = await s.place('char', { letter: 'a' }, at()), b = await s.place('mark', { path: stem }, at()); w.note(`char from a char: ${said(await s.dispatch('c', 'place', { core: 'char', args: { letter: 'a' }, items: [a] }))}; word from a mark: ${said(await s.dispatch('c', 'place', { core: 'word', args: { text: 'l' }, items: [b] }))}`); await s.close()
  })
  check('note: a place with parts left out', async w => {
    const s = await w.canvas(); for (const p of [{ dx: 5 }, { from: null, dx: 1, dy: 2 }]) { const r = await s.dispatch('c', 'place', { core: 'mark', args: { path: stem }, place: p }); w.note(`${short(p)}: ${refused(r) ? said(r) : short((({ item, thing, ...q }) => q)((await s.items()).at(-1)))}`) } await s.items().then(i => strokes(s, i)); await s.close()
  })
  check('note: values that are not JSON', async w => {
    let s = await w.lab(); for (const strange of ['undefined', 'nan', 'function']) { const r = await s.dispatch('c', 'run', { do: [{ core: 'node', args: { strange } }], parts: [0] }); if (!refused(r)) await s.crawl([r.value.handle]); w.note(`${strange}: ${said(r)}`) } const live = await s.state(); await s.close(); s = await w.lab(); assert.deepEqual(await s.state(), live); await s.close()
  })
  check('note: a core calling the root of its own application', async w => {
    let s = await w.lab(); const r = await s.dispatch('c', 'run', { do: [{ core: 'lab', args: { value: { inner: 1 } } }], parts: [0], value: { outer: 1 } }), live = await s.state(); w.note(`${said(r)}, state ${short(live.state)}`); if (!refused(r)) assert.equal(live.handle, r.value.handle); await s.close(); s = await w.lab(); assert.deepEqual(await s.state(), live, 'after a restart'); await s.close()
  })
})

// Each is what the formula gives, compared with our own implementation of it, and is
// printed because a person would find it wrong. AMBIGUOUS.md explains them.
suite('answers a person would find wrong', () => {
  const word = (s, text, by = 'human', place = at()) => s.place('word', { text }, place, { by })
  const surprise = (name, act) => check(`note: ${name}`, async w => {
    const s = await w.canvas(), names = await act(s), v = await agree(s, await walked(s), {}); w.note(Object.entries(names).map(([n, h]) => { const e = v.seen.find(x => x.handle === h); return `${n}: ${e ? `time ${e.time}, mass ${e.mass.toFixed(3)}` : 'no time'}` }).join('; ')); await s.close()
  })
  surprise('undoing your own note picks up somebody else\'s', async s => { const x = await word(s, 'x', 'ai'); await word(s, 'y'); await s.undo(); return { 'the AI\'s note, never touched': x } })
  surprise('a removed note outweighs one still there', async s => { const a = await word(s, 'a'), b = await word(s, 'b'); await s.do('remove', { item: a }); return { 'removed a': a, 'b, newer and still there': b } })
  surprise('the AI\'s newest answer is the farthest', async s => { await word(s, 'x', 'ai'); const q = await word(s, 'q'); await s.hold([q], { by: 'ai' }); const l = {}; for (const n of ['first', 'second', 'third']) l[`${n} answer`] = await word(s, n, 'ai'); return l })
  surprise('what the AI made before it saw the question looks the same as the answer', async s => { const x = await word(s, 'x', 'ai'), q = await word(s, 'q'); await s.hold([q], { by: 'ai' }); return { 'made before': x, 'the answer': await word(s, 'answer', 'ai') } })
  surprise('notes placed from one note are all equally long ago', async s => { const n = await word(s, 'n'), l = {}; for (let i = 1; i <= 6; i++) l[`note ${i}`] = await word(s, 'p', 'human', at(i, 1, 1, n)); return l })
  surprise('nudging a note makes it important', async s => { const a = await word(s, 'a'); for (let i = 1; i <= 4; i++) await s.do('move', { item: a, place: at(i, 0) }); const b = await word(s, 'b'); return { 'nudged four times': a, 'just made': b } })
  surprise('two observers who both first hold the question become one', async s => { const q = await word(s, 'q'), h = await s.hold([q], { by: 'ai' }); return { [`the question, with the AI's revision ${h === (await s.observer()).handle ? 'the same handle as' : 'different from'} the human's`]: q, 'the answer': await word(s, 'answer', 'ai') } })
})
