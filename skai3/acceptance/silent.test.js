'use strict'
// What takes five seconds of silence: situation 32, and "Wrong if a timeout is called a death". They run beside each other.
const { describe } = require('node:test')
const { check, assert, stroke, sleep, until, short } = require('./lib/harness.js')
const saw = w => w.audit().watches.map(x => x.saw), PINGED = 30000

describe('silence', { concurrency: 3 }, () => {
  check('studio-silent', '32. Studio does not answer pings: silent is recorded and it is left alone. It answers: back. Wrong if a timeout is called a death', async w => {
    const s = await w.openStudio({ pong: false }), t = await s.studio(); await until(() => t.pings.length > 0, 'a ping', PINGED); const at = Date.now(); await until(() => saw(w).includes('silent'), 'silent to be recorded', 12000); const took = Date.now() - at; assert.ok(took >= 4500, `silent after ${took} ms`); assert.ok(/silen/i.test(s.stderr), 'it is also said on stderr'); w.note(`silent ${took} ms after a ping`)
    // It is left alone: it runs, and is told things.
    await sleep(3000); assert.equal(s.exit, null); assert.ok(!t.gone); assert.deepEqual(saw(w), ['silent']); assert.equal((await s.stats()).open.length, 1); await s.lands('ai', stroke()); t.order({ pong: true }); t.tell({ op: 'pong', ping: t.pings.at(-1) }); await until(() => saw(w).includes('back'), 'back to be recorded', 5000)
    await t.lands('human', stroke()); await s.leave(t); const a = w.audit(); assert.deepEqual(a.studios[0].events, ['silent', 'back', 'disconnected', 'exit'], short(a.studios[0].events)); assert.equal(a.studios.length, 1); w.sound()
  }, { ms: 55000 })
  check('studio-back-by-an-act', 'back: it was silent, and something came from it again, whatever that is', async w => {
    const s = await w.openStudio({ pong: false }), t = await s.studio(); await until(() => saw(w).includes('silent'), 'silent to be recorded', PINGED + 12000); await t.lands('human', stroke()); await until(() => saw(w).includes('back'), 'back to be recorded', 5000); t.order({ pong: true }); await s.leave(t); w.sound()
  }, { ms: 55000 })
  check('studio-answers-pings', 'A Studio that answers its pings is never silent, however little else it says', async w => {
    const s = await w.openStudio(), t = await s.studio(); await until(() => t.pings.length > 0, 'a ping', PINGED); await sleep(9000); assert.deepEqual(saw(w), []); await s.leave(t); assert.deepEqual(w.audit().studios[0].events, ['disconnected', 'exit'])
  }, { ms: 55000 })
})
