'use strict'
// Situation 13 with a Studio whose page follows.
const { check, assert, stroke, everyStep } = require('./lib/harness.js')
const { killed, filled } = require('./lib/killed.js')
for (const lose of [false, true]) check('kill-studio' + (lose ? '-lose' : ''), `13. A kill at every step of a Studio that follows, draws and closes, ${lose ? 'losing what was not synced' : 'keeping all that was written'}: every answered act is there, nothing is partly there, a retry gives the same answer`, async w => {
  let running = 0; const n = await everyStep(k => killed(w, k, lose, { studio: true, follow: true, made: () => stroke(), after: (v, y, open) => { filled(1)(v); if (open.length) running++ } })); assert.ok(n >= 20, `only ${n} steps`); assert.ok(running > 0); w.note(`${n} steps, ${running} with a Studio of which no exit is known`)
}, { ms: 50000 })
