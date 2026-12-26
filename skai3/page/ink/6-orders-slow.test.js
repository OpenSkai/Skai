'use strict'
// Some acts wait for a command, and later ones are answered first. All orders of the person's gestures, the lines that
// arrive, how much the supervisor has read, and when each command ends.
const test = require('node:test')
const { orders } = require('./lib/orders')
const plans = require('./lib/plans')
const spec = 'Answers carry the request\'s `id`, and may come in another order when a command is involved.'
for (const [p, pens] of [['slow1', ['du', 'duz', 'dudu', 'duduz']], ['slow2', ['dudu', 'duz', 'duduz']], ['slow failed1', ['dudu', 'duz', 'duduz']], ['slow refused2', ['dudu', 'duduz']], ['slow12', ['dudu', 'duz', 'duduz', 'duduzz']], ['slow13', ['dududu', 'dududuz']], ['slow1', ['dududu', 'duzdu', 'duzduz']], ['slow2', ['dududu', 'duzdu']]]) for (const pen of pens) {
  const name = 'Slow commands: ' + pen + ', ' + plans[p].name
  test(name, () => { orders({ name, spec, pen, plan: plans[p] }) })
}
