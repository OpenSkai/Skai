'use strict'
// Questions the spec leaves open. Each check prints what it saw and fails only if the
// answer is inconsistent. The questions are listed in AMBIGUOUS.md.
const { suite, check, refused, assert, short, uuid } = require('./lib/harness.js')
const { stem, arch, dot, at, strokes, unmoved } = require('./lib/paper.js')
const said = r => refused(r) ? `refused (${short(r.value.error, 90)})` : short(r.value, 160)

suite('open questions', () => {
  check('note: a path given elsewhere together with a place', async w => {
    const s = await w.canvas(), i = await s.item(await s.place('mark', { path: [[10, 20], [11, 21]] }, at(3, 4))), got = `${i.dx},${i.dy}`; assert.ok(['3,4', '13,24', '10,20'].includes(got), short(i)); w.note(`placed at ${got}: ${{ '3,4': 'the place wins', '13,24': 'both are added', '10,20': 'the path wins' }[got]}`); await s.close()
  })
  check('note: state of a new canvas and of an observer that never acted', async w => {
    const s = await w.canvas(), r = await s.ask('state', { target: 'c' }), o = await s.ask('state', { target: 'c', name: 'ai' }); assert.equal(r.value.handle, null, short(r)); assert.ok(!(r.value.state?.items?.length)); w.note(`root ${said(r)}; observer ${said(o)}`); await s.place('word', { text: 'hi' }, at()); w.note(`an observer's state looks like ${short((await s.state('human')).state)}, made by ${(await s.read((await s.observer()).handle)).definition.producer}`); await s.close()
  })
  check('note: undo before the first revision', async w => {
    const s = await w.canvas(), r = await s.ask('undo', { target: 'c' }); if (!refused(r)) assert.deepEqual(r.value, { status: 'ok', handle: null }); w.note(said(r)); assert.equal((await s.state()).handle, null); await s.close()
  })
  check('note: whether hold and undo are flushed, and changes of an application of our own', async w => {
    const s = await w.lab(), a = await s.dispatch('c', 'run', { do: [{ core: 'node', args: { value: { n: 1 } } }], hold: [0] }), b = await s.ask('hold', { target: 'c', handles: [] }), c = await s.ask('undo', { target: 'c' }); w.note(`saved: our dispatch ${a.saved}, hold ${b.saved}, undo ${c.saved}`); await s.close()
  })
  check('note: an observer named like the root', async w => {
    let s = await w.canvas(); const root = 'canvas', a = await s.place('word', { text: 'hi' }, at()), r = await s.dispatch('c', 'place', { core: 'word', args: { text: 'yo' }, place: at() }, { by: root }); w.note(`acting as "${root}" is ${refused(r) ? said(r) : 'allowed'}`)
    const st = await s.state(), want = refused(r) ? [a] : [a, r.value.handle]; assert.deepEqual(st.state.items.map(i => i.item), want, 'the root must keep its own state'); await s.close(); s = await w.canvas(); assert.deepEqual(await s.state(), st, 'after a restart'); await s.close()
  })
  check('note: a canvas placed on a canvas, as its first revision', async w => {
    let s = await w.canvas(); const r = await s.dispatch('c', 'place', { core: 'canvas', op: 'place', args: { core: 'word', args: { text: 'hi' }, place: at() }, place: at() }); w.note(said(r)); const live = await s.state(); if (refused(r)) assert.equal(live.handle, null); await s.close(); s = await w.canvas(); assert.deepEqual(await s.state(), live, 'the first dependency looks like a revision before it, but is not'); await s.close()
  })
  check('note: a first revision whose first part is an older revision of the same holder', async w => {
    let s = await w.lab(); const old = await s.do('run', { value: { n: 1 } }); await s.undo(); const r = await s.dispatch('c', 'run', { do: [{ read: old }], parts: [0], value: { n: 2 } }), live = await s.state(); w.note(`${said(r)}, state ${short(live.state)}`); await s.close(); s = await w.lab(); assert.deepEqual(await s.state(), live, 'state live and after a restart'); await s.close()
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
  check('note: what an observer holds after the thing is removed', async w => {
    const s = await w.canvas(), a = await s.place('word', { text: 'a' }, at()), { thing } = await s.item(a); await s.do('remove', { item: a }); w.note((await s.observer()).holds.includes(thing) ? 'it still holds it' : `it holds ${short((await s.observer()).holds)}`); await s.close()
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
  check('note: nested hold', async w => {
    const s = await w.lab(); await s.do('run', { do: [{ core: 'node', args: { do: [{ core: 'node', args: { value: { n: 1 } } }], hold: [0] } }], value: {} }); w.note(`hold returned by an inner core ${(await s.observer()).holds.length ? 'counts' : 'is ignored'}`); await s.close()
  })
})
