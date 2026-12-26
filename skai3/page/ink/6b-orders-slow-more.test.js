'use strict'
// Slow commands, with somebody else, and longer scripts.
const test = require('node:test')
const { orders } = require('./lib/orders')
const plans = require('./lib/plans')
const spec = 'Answers carry the request\'s `id`, and may come in another order when a command is involved.'
for (const [pen, ai, p] of [['du', 'A', 'slow1'], ['duz', 'A', 'slow1'], ['du', 'H', 'slow1'], ['duz', 'E', 'slow2'], ['duduzz', '', 'slow1'], ['duduzz', '', 'slow2'], ['dududu', '', 'slow13']]) {
  const name = 'Slow commands: ' + pen + (ai && ', ' + ai) + ', ' + plans[p].name
  test(name, () => { orders({ name, spec, pen, ai, plan: plans[p] }) })
}
