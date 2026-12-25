'use strict'
// Two restarts in a row, each at every place.
const test = require('node:test')
const { orders } = require('./lib/orders')
const plans = require('./lib/plans')
const spec = 'What is in the file and what the page makes anew are written together if things end again.'
for (const [pen, crash] of [['du', false], ['du', true], ['dudu', false], ['duz', false], ['duz', true]]) {
  const name = 'Two ends: ' + pen + (crash ? ', the page\'s process dies' : ', the pipes end')
  test(name, () => { orders({ name, spec, pen, kills: 2, crash }) })
}
for (const p of ['unresolved1', 'busy1', 'error1', 'failed1', 'unresolved2']) {
  const name = 'Two ends: duz, ' + plans[p].name
  test(name, () => { orders({ name, spec, pen: 'duz', kills: 2, plan: plans[p] }) })
}
for (const pen of ['du', 'duz']) {
  const name = 'Two ends: ' + pen + ', the first act waits for a command, and the page\'s process dies'
  test(name, () => { orders({ name, spec, pen, kills: 2, plan: plans.slow1, crash: true }) })
}
