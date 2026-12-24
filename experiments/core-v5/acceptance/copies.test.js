'use strict'
const { suite, check, mark, ok, until, assert, fs, kids, plain, persist, create, sub, call, add, flush } = require('./lib/harness.js')
// One persisted mark, flushed.
const step = i => ({ do: [persist(mark(i))], end: flush })
const expect = n => ({ instance: 'canvas', program: 'tree', revision: n, changes: Array.from({ length: n }, (_, i) => mark(i)) })
async function draw(w, from, to) {
  const s = w.open(); await s.mount('canvas', 'tree')
  for (let i = from; i < to; i++) assert.equal(ok(await s.dispatch('canvas', 'run', step(i))).results[0].revision, i + 1)
  await s.close()
}

suite('project files', () => {
  check('an orderly close writes {instance, program, revision, changes} and nothing else', async w => {
    await draw(w, 0, 3); assert.deepEqual(plain(w.copy('canvas')), expect(3))
    assert.deepEqual(fs.readdirSync(w.project), ['canvas.skai.json'], 'no temporary files left')
    await draw(w, 3, 4); assert.deepEqual(plain(w.copy('canvas')), expect(4))
  })
  check('a missing file is written again on open', async w => {
    await draw(w, 0, 2); fs.rmSync(w.copyPath('canvas'))
    const s = w.open(); assert.deepEqual(await s.mount('canvas', 'tree'), { status: 'mounted', revision: 2, copy: 'ok' })
    await until(() => { assert.deepEqual(plain(w.copy('canvas')), expect(2)); return true }, 'the project file to return without waiting for close')
    await s.kill()
  })
  check('a file that is behind is refreshed on open, replaced by rename', async w => {
    await draw(w, 0, 1); const old = fs.readFileSync(w.copyPath('canvas')); await draw(w, 1, 3)
    fs.writeFileSync(w.copyPath('canvas'), old); const inode = fs.statSync(w.copyPath('canvas')).ino
    const s = w.open(); assert.deepEqual(await s.mount('canvas', 'tree'), { status: 'mounted', revision: 3, copy: 'ok' })
    await until(() => { assert.deepEqual(plain(w.copy('canvas')), expect(3)); return true }, 'the project file to catch up without waiting for close')
    assert.notEqual(fs.statSync(w.copyPath('canvas')).ino, inode, 'the file must be replaced, not rewritten in place')
    await s.kill()
  })
  check('a kill before close leaves the file behind, and the next open refreshes it', async w => {
    await draw(w, 0, 1); let s = w.open(); await s.mount('canvas', 'tree'); await s.dispatch('canvas', 'run', step(1)); await s.kill()
    s = w.open(); assert.deepEqual(await s.mount('canvas', 'tree'), { status: 'mounted', revision: 2, copy: 'ok' })
    await until(() => { assert.deepEqual(plain(w.copy('canvas')), expect(2)); return true }, 'the project file to catch up'); await s.close()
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
      const s = w.open(); assert.deepEqual(await s.mount('canvas', 'tree'), { status: 'mounted', revision: 2 + round, copy: 'conflict' }); same('after mount')
      const r = await s.dispatch('canvas', 'run', step(2 + round)); assert.equal(ok(r).results[0].revision, 3 + round, 'work continues from the journal'); assert.equal(r.saved, true)
      await s.close(); same('after close')
    }
    fs.rmSync(w.copyPath('canvas'))
    const s = w.open(); assert.deepEqual(await s.mount('canvas', 'tree'), { status: 'mounted', revision: 4, copy: 'ok' }, 'after the person removes their file'); await s.close()
    assert.deepEqual(plain(w.copy('canvas')), expect(4))
  })
  check('a file edited while Skai is running is left alone at close', async w => {
    await draw(w, 0, 1); const s = w.open(); await s.mount('canvas', 'tree'); await s.dispatch('canvas', 'run', step(1))
    fs.writeFileSync(w.copyPath('canvas'), 'typed while running'); await s.close()
    assert.equal(fs.readFileSync(w.copyPath('canvas'), 'utf8'), 'typed while running')
    const again = w.open(); assert.deepEqual(await again.mount('canvas', 'tree'), { status: 'mounted', revision: 2, copy: 'conflict' }); await again.close()
  })
  check('a conflict in one instance does not affect another', async w => {
    let s = w.open(); await s.mount('a', 'counter'); await s.mount('b', 'counter'); await s.dispatch('a', 'add', { by: 1 }); await s.dispatch('b', 'add', { by: 1 }); await s.close()
    fs.writeFileSync(w.copyPath('a'), 'x'); s = w.open()
    assert.equal((await s.mount('a', 'counter')).copy, 'conflict'); assert.equal((await s.mount('b', 'counter')).copy, 'ok')
    await s.dispatch('b', 'add', { by: 1 }); await s.close(); assert.equal(w.copy('b').revision, 2)
  })
  // A family: a child, a grandchild, and state in each.
  const family = async w => { const s = w.open(); await s.mount('t', 'tree'); ok(await s.run('t', [persist('t1'), create('a', 'tree'), sub('a', [persist('a1'), create('deep', 'counter'), call('deep', ...add(3))]), create('b', 'counter')])); await s.close() }
  check('a top-level file holds its children, in the same format, under children', async w => {
    await family(w); const c = w.copy('t'), k = kids(c); assert.deepEqual([c.instance, c.program, c.revision, c.changes], ['t', 'tree', 1, ['t1']]); assert.deepEqual(Object.keys(k).sort(), ['a', 'b'])
    assert.deepEqual([k.a.program, k.a.revision, k.a.changes], ['tree', 1, ['a1']]); assert.deepEqual([k.b.program, k.b.revision, k.b.changes], ['counter', 0, []]); const d = kids(k.a).deep; assert.deepEqual([d.program, d.revision, d.changes.length], ['counter', 1, 1]); assert.deepEqual(fs.readdirSync(w.project), ['t.skai.json'], 'children have no files of their own')
  })
  check('a file behind only in a child is refreshed; one edited only in a child is a conflict and left alone', async w => {
    await family(w); const old = fs.readFileSync(w.copyPath('t'), 'utf8'); let s = w.open(); await s.mount('t', 'tree'); ok(await s.run('t', [sub('a', [persist('a2'), call('deep', ...add(1))])])); await s.close(); const now = w.copy('t')
    fs.writeFileSync(w.copyPath('t'), old); s = w.open(); assert.equal((await s.mount('t', 'tree')).copy, 'ok', 'a file that is behind'); await until(() => { assert.deepEqual(w.copy('t'), now); return true }, 'the file to catch up'); await s.close()
    const edited = JSON.stringify(now).replace('"a1"', '"mine"'); assert.notEqual(edited, JSON.stringify(now)); fs.writeFileSync(w.copyPath('t'), edited)
    s = w.open(); assert.equal((await s.mount('t', 'tree')).copy, 'conflict', 'an edited child'); assert.deepEqual((await s.look('t/a'))['t/a'].values, ['a1', 'a2']); await s.close(); assert.equal(fs.readFileSync(w.copyPath('t'), 'utf8'), edited)
  })
  check('a journal cut back to an earlier flush: the newer project file is a conflict, is kept, and the journal opens', async w => {
    const file = `${w.dir}/stats`; let s = w.open({ stats: file }); await s.mount('canvas', 'tree'); await s.dispatch('canvas', 'run', step(0)); await s.close(); const cut = JSON.parse(fs.readFileSync(file)).flushed_bytes
    await draw(w, 1, 3); const text = fs.readFileSync(w.copyPath('canvas'), 'utf8'); fs.truncateSync(w.journal, cut); s = w.open(); assert.deepEqual(await s.mount('canvas', 'tree'), { status: 'mounted', revision: 1, copy: 'conflict' }); await s.close(); assert.equal(fs.readFileSync(w.copyPath('canvas'), 'utf8'), text)
  })
})
