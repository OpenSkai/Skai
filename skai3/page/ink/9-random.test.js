'use strict'
// Long random runs with other actors, answers that are no success, old, foreign and bent lines, and ends.
const test = require('node:test')
const { chance } = require('./lib/chance')
const spec = 'What is drawn is `installed`, then the marks of `pending` in order, less what undos in `pending` take away, then `live`.'
const kinds = {
  'the page alone': {},
  'others': { people: .3 },
  'others and failures': { people: .25, wrong: .15 },
  'old, foreign and bent lines': { people: .3, bent: .3 },
  'ends': { people: .15, ends: .05 },
  'everything': { people: .25, wrong: .12, bent: .2, ends: .03 },
  'slow commands': { slow: .25, people: .2 },
  'slow commands and everything': { slow: .2, people: .2, wrong: .1, bent: .15, ends: .03 }
}
let base = 0
for (const [kind, o] of Object.entries(kinds)) {
  base += 1000
  const first = base
  test('Random: ' + kind, () => { for (let i = 0; i < 24; i++) chance({ name: 'Random: ' + kind + ', seed ' + (first + i), spec, seed: first + i, steps: 1200, ...o }) })
}
