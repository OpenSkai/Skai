'use strict'
// Situation 13 for an act with a command, and "Wrong if a command runs before its request is synced, or runs again for the same crossing".
const { check, assert, everyStep } = require('./lib/harness.js')
const { killed } = require('./lib/killed.js')
for (const lose of [false, true]) check('kill-command' + (lose ? '-lose' : ''), `13. A kill at every step of an act with a command, ${lose ? 'losing what was not synced' : 'keeping all that was written'}: it is run at most once, and only after its request was synced. Wrong if a command runs before its request is synced, or runs again for the same crossing`, async w => {
  let stuck = 0; const n = await everyStep(k => killed(w, k, lose, { core: 'outbox', job: true, made: () => ({ value: { send: 1, to: 'job' } }), after: (v, y, open, x) => { if (x.stuck) stuck++ } })); assert.ok(stuck > 0, 'some kill fell between the start and the output'); w.note(`${n} steps, ${stuck} left open`)
})
