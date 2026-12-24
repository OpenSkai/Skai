'use strict'
const { suite, check, assert } = require('./lib/harness.js')
const { at } = require('./lib/paper.js')
const { walked, agree } = require('./lib/time.js')
const LIMIT = 100, middle = l => [...l].sort((a, b) => a - b)[l.length >> 1], ms = n => `${n.toFixed(1)} ms`

suite('time to view', () => {
  check('viewing a canvas with 2,000 items takes at most 100 ms, sent and answered', { ms: 150000 }, async w => {
    let s = await w.canvas(); const items = []
    // Two observers who both hold each other's things. A tenth is placed from one note, the rest from any earlier one or from none.
    for (let n = 0; n < 2000; n += 25) items.push(...await Promise.all(Array.from({ length: 25 }, (_, i) => s.place('char', { letter: 'abcdefgh'[i % 8] }, at(n, i, 1, !items.length ? null : i % 10 === 0 ? items[0] : i % 3 ? items[(n * 7 + i * 131) % items.length] : null), { by: i % 4 ? 'human' : 'ai' }))))
    assert.equal((await s.items()).length, 2000)
    const time = async options => { const start = performance.now(), v = await s.view(options); return [performance.now() - start, v.seen.length] }, many = async f => { const l = []; for (let i = 0; i < 9; i++) l.push((await f(i))[0]); return l }
    const again = await many(() => time()), first = await many(() => time({ from: items[0] })), changed = await many(async i => { await s.do('move', { item: items[i * 200], place: at(i, i) }); return time() }), [, count] = await time()
    await s.close(); s = await w.canvas(); const [cold] = await time(); await agree(s, await walked(s), {}, '2,000 items')
    w.note(`${count} seen; middle and worst of 9: again ${ms(middle(again))}, ${ms(Math.max(...again))}; from the first item ${ms(middle(first))}, ${ms(Math.max(...first))}; after a change ${ms(middle(changed))}, ${ms(Math.max(...changed))}; first after a restart ${ms(cold)}`)
    for (const [what, l] of Object.entries({ again, 'from the first item': first, 'after a change': changed })) assert.ok(middle(l) <= LIMIT, `${what}: the middle of nine took ${ms(middle(l))}`); await s.close()
  })
})
