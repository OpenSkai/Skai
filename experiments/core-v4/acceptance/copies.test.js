'use strict'
const { suite, check, val, mark, is, until, short, assert, fs } = require('./lib/harness.js')
const expect = n => ({ instance: 'canvas', program: 'pencils', revision: n, changes: Array.from({ length: n }, (_, i) => mark(i)) })
async function draw(w, from, to) {
  const s = w.open(); await s.mount('canvas', 'pencils')
  for (let i = from; i < to; i++) is(await s.dispatch('canvas', 'stroke/create', mark(i)), { status: 'committed', revision: i + 1 }, 'stroke')
  await s.close()
}

suite('project files', () => {
  check('an orderly close writes {instance, program, revision, changes} and nothing else', async w => {
    await draw(w, 0, 3); assert.deepEqual(w.copy('canvas'), expect(3))
    assert.deepEqual(fs.readdirSync(w.project), ['canvas.skai.json'], 'no temporary files left')
    await draw(w, 3, 4); assert.deepEqual(w.copy('canvas'), expect(4))
  })
  check('a missing file is written again on open', async w => {
    await draw(w, 0, 2); fs.rmSync(w.copyPath('canvas'))
    const s = w.open(); assert.deepEqual(await s.mount('canvas', 'pencils'), { status: 'mounted', revision: 2, copy: 'ok' })
    await until(() => { assert.deepEqual(w.copy('canvas'), expect(2)); return true }, 'the project file to return without waiting for close')
    await s.kill()
  })
  check('a file that is behind is refreshed on open, replaced by rename', async w => {
    await draw(w, 0, 1); const old = fs.readFileSync(w.copyPath('canvas')); await draw(w, 1, 3)
    fs.writeFileSync(w.copyPath('canvas'), old); const inode = fs.statSync(w.copyPath('canvas')).ino
    const s = w.open(); assert.deepEqual(await s.mount('canvas', 'pencils'), { status: 'mounted', revision: 3, copy: 'ok' })
    await until(() => { assert.deepEqual(w.copy('canvas'), expect(3)); return true }, 'the project file to catch up without waiting for close')
    assert.notEqual(fs.statSync(w.copyPath('canvas')).ino, inode, 'the file must be replaced, not rewritten in place')
    await s.kill()
  })
  check('a kill before close leaves the file behind, and the next open refreshes it', async w => {
    await draw(w, 0, 1); let s = w.open(); await s.mount('canvas', 'pencils'); await s.dispatch('canvas', 'stroke/create', mark(1)); await s.kill()
    s = w.open(); assert.deepEqual(await s.mount('canvas', 'pencils'), { status: 'mounted', revision: 2, copy: 'ok' })
    await until(() => { assert.deepEqual(w.copy('canvas'), expect(2)); return true }, 'the project file to catch up'); await s.close()
  })
  const edits = {
    'a changed value': c => { c.changes[0].size = 99; return JSON.stringify(c) },
    'an added change': c => { c.changes.push(mark(5)); c.revision++; return JSON.stringify(c) },
    'a changed value in a file that is behind': c => { c.changes = [{ ...c.changes[0], color: '#ca4244' }]; c.revision = 1; return JSON.stringify(c) },
    'reordered changes': c => { c.changes.reverse(); return JSON.stringify(c) },
    'an added field': c => JSON.stringify({ ...c, note: 'mine' }),
    'text that is not JSON': () => 'my own notes\n',
  }
  for (const [what, edit] of Object.entries(edits)) check(`edited by a person (${what}): copy is conflict, the file is left alone, the journal still opens`, async w => {
    await draw(w, 0, 2); const text = edit(w.copy('canvas')); fs.writeFileSync(w.copyPath('canvas'), text)
    const same = when => assert.equal(fs.readFileSync(w.copyPath('canvas'), 'utf8'), text, `the edited file must be untouched ${when}`)
    for (let round = 0; round < 2; round++) {
      const s = w.open(); assert.deepEqual(await s.mount('canvas', 'pencils'), { status: 'mounted', revision: 2 + round, copy: 'conflict' }); same('after mount')
      const r = await s.dispatch('canvas', 'stroke/create', mark(2 + round)); is(r, { status: 'committed', revision: 3 + round }, 'work continues from the journal'); assert.equal(r.saved, true)
      await s.close(); same('after close')
    }
    fs.rmSync(w.copyPath('canvas'))
    const s = w.open(); assert.deepEqual(await s.mount('canvas', 'pencils'), { status: 'mounted', revision: 4, copy: 'ok' }, 'after the person removes their file'); await s.close()
    assert.deepEqual(w.copy('canvas'), expect(4))
  })
  check('a file edited while Skai is running is left alone at close', async w => {
    await draw(w, 0, 1); const s = w.open(); await s.mount('canvas', 'pencils'); await s.dispatch('canvas', 'stroke/create', mark(1))
    fs.writeFileSync(w.copyPath('canvas'), 'typed while running'); await s.close()
    assert.equal(fs.readFileSync(w.copyPath('canvas'), 'utf8'), 'typed while running')
    const again = w.open(); assert.deepEqual(await again.mount('canvas', 'pencils'), { status: 'mounted', revision: 2, copy: 'conflict' }); await again.close()
  })
  check('a conflict in one instance does not affect another', async w => {
    let s = w.open(); await s.mount('a', 'counter'); await s.mount('b', 'counter'); await s.dispatch('a', 'add', { by: 1 }); await s.dispatch('b', 'add', { by: 1 }); await s.close()
    fs.writeFileSync(w.copyPath('a'), 'x'); s = w.open()
    assert.equal((await s.mount('a', 'counter')).copy, 'conflict'); assert.equal((await s.mount('b', 'counter')).copy, 'ok')
    await s.dispatch('b', 'add', { by: 1 }); await s.close(); assert.equal(w.copy('b').revision, 2)
  })
})
