'use strict'
// One end at every place the supervisor can have stopped: after any number of the lines it was sent, with what it said
// delivered or not. The pipes end (a live mark ends as with `up`) or the page's process dies.
const test = require('node:test')
const { orders } = require('./lib/orders')
const plans = require('./lib/plans')
const spec = 'The next start draws it once, whether it had been committed or not.'
for (const pen of ['du', 'dmu', 'dudu', 'duz', 'duduz', 'duzdu', 'duduzz']) for (const crash of [false, true]) {
  if (crash && pen.length > 5) continue
  const name = 'One end: ' + pen + (crash ? ', the page\'s process dies' : ', the pipes end')
  test(name, () => { orders({ name, spec, pen, kills: 1, crash }) })
}
for (const p of ['failed1', 'error1', 'refused1', 'unresolved1', 'busy1', 'busy2', 'unresolved2', 'error2']) for (const pen of ['duz', 'dudu', 'duzdu']) {
  const name = 'One end: ' + pen + ', ' + plans[p].name
  test(name, () => { orders({ name, spec, pen, kills: 1, plan: plans[p] }) })
}
for (const pen of ['du', 'duz']) {
  const name = 'One end: ' + pen + ', the first act waits for a command, and the page\'s process dies'
  test(name, () => { orders({ name, spec: 'Once the command ends, the answer is the final one.', pen, kills: 1, plan: plans.slow1, crash: true }) })
}
for (const p of ['slow1', 'slow2']) for (const pen of ['duz', 'dudu']) {
  const name = 'One end: ' + pen + ', ' + plans[p].name + ', the supervisor ends'
  test(name, () => { orders({ name, spec: 'Whether a command ran is unknown, and nobody can say later.', pen, kills: 1, plan: plans[p] }) })
}
for (const [pen, ai] of [['du', 'A'], ['du', 'E'], ['duz', 'E']]) {
  const name = 'One end, with others: ' + pen + ', ' + ai
  test(name, () => { orders({ name, spec, pen, ai, kills: 1 }) })
}
