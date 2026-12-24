'use strict'
// Applications of our own, unlike the shipped one.
//
// `lab` is scripted: its root and its `node` core both run the steps in args.do.
//   {core, op?, args?, parts?}   yield for another core. `catch` keeps going if that throws into us.
//   {read}                       yield a read
//   {refuse} {throw} {exit}      end badly
//   {needs: n}                   refuse unless the holder has at least n changes
// Then args.value is returned as the value, args.parts as the parts and args.hold as hold.
// A number names an earlier result, "input" the request, anything else is taken literally.
const script = `
function* run(state, event) {
  const a = event.args || {}, got = []
  const pick = x => typeof x === 'number' ? got[x].handle : x === 'input' ? event.input : x
  for (const s of a.do || []) {
    if (s.refuse) return { refuse: s.refuse }
    if (s.throw) throw Error(s.throw)
    if (s.exit) process.exit(3)
    if (s.needs !== undefined) { if (((state && state.log) || []).length < s.needs) return { refuse: 'too few changes' }; continue }
    const ask = s.read !== undefined ? { read: pick(s.read) } : { core: s.core, op: s.op || 'run', args: s.args || {}, parts: (s.parts || []).map(pick) }
    if (s.catch) { try { got.push(yield ask) } catch (e) { got.push({ caught: true }) } } else got.push(yield ask)
  }
  const value = a.strange ? { undefined, nan: { v: NaN }, function: { v() {} }, minus: { v: -0 } }[a.strange] : a.value === undefined ? {} : a.value
  const out = { value: a.echo ? { op: event.op, args: a, parts: event.parts, input: event.input, state: state === undefined ? null : state, got } : value, parts: (a.parts || []).map(pick) }
  if (a.hold) out.hold = a.hold.map(pick)
  return out
}
`
const lab = {
  files: {
    'cores/lab.js': `${script}
module.exports = { make: run, add(state, made) { const log = (state && state.log) || []; return { log: [...log, made.value] } } }`,
    'cores/node.js': `${script}
module.exports = { make: run }`,
    // Has \`add\`, but is not the root, so nothing may treat it as an instance.
    'cores/tally.js': `module.exports = { *make(state, { args }) { return { value: { n: args.n }, parts: [] } }, add(state, made) { return ((state && state.n) || 0) + made.value.n } }`,
    // Reads a file beside itself.
    'cores/menu.js': `const menu = require('./menu.json')
module.exports = { *make(state, { args }) { if (!Object.hasOwn(menu, args.name)) return { refuse: 'not on the menu' }; return { value: { name: args.name, price: menu[args.name] }, parts: [] } } }`,
    'cores/menu.json': '{"tea":3,"cake":5}'
  }
}
const broken = { files: { 'cores/broken.js': 'module.exports = {' } }
const rootless = { root: 'missing', files: { 'cores/other.js': 'module.exports = { *make() { return { value: {}, parts: [] } } }' } }
module.exports = { lab, broken, rootless }
