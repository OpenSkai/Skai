'use strict'
const { suite, check, ok, assert, fs, path } = require('./lib/harness.js')
const { paper, scenario } = require('./lib/paper.js')
// Wraps an installed core, whatever it contains, and changes what new requests do.
const wrap = (w, name, change) => {
  const file = path.join(w.programs, name, 'core.js'), old = fs.readFileSync(file, 'utf8'), manifest = path.join(w.programs, name, 'program.json')
  fs.writeFileSync(file, `const old = { exports: {} };\n(function (module, exports) {\n${old}\n})(old, old.exports);\nmodule.exports = { initial: () => old.exports.initial(), step(state, event) { if (event.kind === 'request') event = (${change})(event); return old.exports.step(state, event) } }\n`)
  fs.writeFileSync(manifest, JSON.stringify({ ...JSON.parse(fs.readFileSync(manifest)), version: 2 }))
}

suite('upgrades', () => {
  check('after core.js changes, nothing already placed moves and only new requests follow the new rules', async w => {
    let s = w.open(); await s.mount('n', 'notes'); let p = paper(s, 'n'); for (const [op, v] of scenario(9, 25)) await p.do(op, v); await s.close(); const before = w.copy('n'), notes = p.notes
    wrap(w, 'notes', `e => e.op === 'add' && e.value.near === undefined ? { ...e, value: { ...e.value, x: (e.value.x || 0) + 5000 } } : e`)
    s = w.open(); assert.equal((await s.mount('n', 'notes')).copy, 'ok', 'an upgrade is not an edit'); await s.close(); assert.deepEqual(w.copy('n'), before, 'reopening with new rules must not touch what is recorded')
    s = w.open(); await s.mount('n', 'notes'); p = paper(s, 'n'); p.notes = notes; const m = ok(await p.send('add', { id: 'new', text: '', width: 10, height: 10, x: 0, y: 0 })).moved; assert.deepEqual(m, { new: { x: 5000, y: 0 } }, 'a new request follows the new rule'); await p.verify('after the upgrade'); await s.close()
  })
  check('the same holds for a conversation inside pencils', async w => {
    let s = w.open(); await s.canvas(); await s.dispatch('canvas', 'open', { conversation: 'talk' }); let p = paper(s, 'canvas', 'talk'); for (const [op, v] of scenario(5, 15)) await p.do(op, v); await s.close(); const before = w.copy('canvas'), notes = p.notes
    wrap(w, 'notes', `e => e.op === 'add' && e.value.near === undefined ? { ...e, value: { ...e.value, y: (e.value.y || 0) + 7000 } } : e`); s = w.open(); assert.equal((await s.canvas()).copy, 'ok'); await s.close(); assert.deepEqual(w.copy('canvas'), before)
    s = w.open(); await s.canvas(); p = paper(s, 'canvas', 'talk'); p.notes = notes; await p.verify('after the upgrade'); assert.deepEqual(ok(await p.send('add', { id: 'new', text: '', width: 10, height: 10 })).moved, { new: { x: 0, y: 7000 } }); await s.close()
  })
  check('a program of our own that stores outcomes keeps them under a new rule', { programs: ['shelf'] }, async w => {
    let s = w.open(); await s.mount('s', 'shelf'); for (const at of [10, 20]) assert.equal(ok(await s.dispatch('s', 'add')).at, at); await s.close(); const f = path.join(w.programs, 'shelf/core.js'); fs.writeFileSync(f, fs.readFileSync(f, 'utf8').replace('STEP = 10', 'STEP = 7'))
    s = w.open(); await s.mount('s', 'shelf'); assert.equal(ok(await s.dispatch('s', 'add')).at, 27); assert.deepEqual((await s.look('s')).s.values, [{ at: 10 }, { at: 20 }, { at: 27 }]); await s.close()
  })
})
