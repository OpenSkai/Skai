'use strict'
// All orders of the person's gestures and the lines that arrive, in the order the supervisor says them. Nobody else, no ends.
const test = require('node:test')
const { orders } = require('./lib/orders')
const plans = require('./lib/plans')
const spec = 'What is drawn is `installed`, then the marks of `pending` in order, less what undos in `pending` take away, then `live`.'
// d down, m move, u up, c cancel, z undo, q quit
for (const pen of ['dududuzzz', 'dududuzduz', 'duduzdqzdu']) {
  test('All orders: ' + pen, () => { orders({ name: 'All orders: ' + pen, spec, pen }) })
}
