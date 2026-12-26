'use strict'
// All orders of the person's gestures, somebody else's acts, how much the supervisor has read by then, and the lines that arrive.
const test = require('node:test')
const { orders } = require('./lib/orders')
const plans = require('./lib/plans')
const spec = 'What is drawn is `installed`, then the marks of `pending` in order, less what undos in `pending` take away, then `live`.'
// A another actor draws, E erases the person's newest mark, B erases it and takes that back, C combines the newest two,
// H the same person on another connection draws
for (const [pen, ai] of [['dudu', 'A'], ['duz', 'AE'], ['duz', 'E'], ['duduz', 'E'], ['duz', 'B'], ['dudu', 'C'], ['duduz', 'C'], ['duz', 'H'], ['du', 'AB'], ['du', 'HE'], ['dduz', 'B'], ['', 'AAH']]) {
  const name = 'All orders with others: ' + (pen || 'the page does nothing') + ', ' + ai
  test(name, () => { orders({ name, spec, pen, ai }) })
}
for (const [pen, ai, p] of [['duz', 'E', 'busy1'], ['duz', 'E', 'busy2'], ['dudu', 'A', 'failed1'], ['duz', 'A', 'error2'], ['duz', 'A', 'refused2'], ['duz', 'H', 'unresolved2'], ['dudu', 'E', 'unresolved1']]) {
  const name = 'All orders with others: ' + pen + ', ' + ai + ', ' + plans[p].name
  test(name, () => { orders({ name, spec, pen, ai, plan: plans[p] }) })
}
