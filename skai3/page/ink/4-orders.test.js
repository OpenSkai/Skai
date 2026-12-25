'use strict'
// All orders of the person's gestures and the lines that arrive, in the order the supervisor says them. Nobody else, no ends.
const test = require('node:test')
const { orders } = require('./lib/orders')
const plans = require('./lib/plans')
const spec = 'What is drawn is `installed`, then the marks of `pending` in order, less what undos in `pending` take away, then `live`.'
// d down, m move, u up, c cancel, z undo, q quit
for (const pen of ['dududu', 'duduzz', 'duzduz', 'dmuzdmu', 'duzzdu', 'dzudu', 'dcduzdu', 'dudmq', 'dudududu']) {
  test('All orders: ' + pen, () => { orders({ name: 'All orders: ' + pen, spec, pen }) })
}
for (const p of ['failed1', 'error1', 'refused1', 'unresolved1', 'busy1', 'failed2', 'error2', 'refused2', 'unresolved2', 'busy2', 'busy12']) {
  for (const pen of ['dududu', 'duduzz', 'duzduz', 'duzdudu', 'dudzuq']) {
    test('All orders: ' + pen + ', ' + plans[p].name, () => { orders({ name: 'All orders: ' + pen + ', ' + plans[p].name, spec: 'An answer other than success is told to the person, in the page, and what it was about leaves the paper.', pen, plan: plans[p] }) })
  }
}
