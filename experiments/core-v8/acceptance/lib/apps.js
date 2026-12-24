'use strict'
// Applications of our own, unlike the shipped one.
//
// `lab` is scripted. Its root runs the steps in `do` of whatever the actor sent, and its
// `node` core the steps in its own input's value:
//   {core, value?, parts?}  yield for another core. `catch` goes on if that throws into us
//   {read} {state}          yield these
//   {refuse, now?} {throw} {exit}   end badly
// Then `value` is returned with `parts`. A number names an earlier result, "before" and
// "act" the root's two parts, anything else is taken literally. `first` replaces the
// root's first part. `echo` returns what the core was given instead of `value`.
const script = `
function* run(a, input, before, act) {
  const got = [], pick = x => typeof x === 'number' ? got[x].handle : x === 'before' ? before : x === 'act' ? act : x
  for (const s of a.do || []) {
    if (s.refuse) return { refuse: s.refuse, ...(s.now && { now: s.now.map(pick) }) }
    if (s.throw) throw Error(s.throw)
    if (s.exit) process.exit(3)
    const ask = 'read' in s ? { read: pick(s.read) } : 'state' in s ? { state: pick(s.state) } : { core: s.core, value: s.value === undefined ? {} : s.value, parts: (s.parts || []).map(pick) }
    if (s.catch) { try { got.push(yield ask) } catch (e) { got.push({ caught: true }) } } else got.push(yield ask)
  }
  const strange = { undefined, nan: { v: NaN }, function: { v() {} }, minus: { v: -0 } }
  return { value: a.strange ? strange[a.strange] : a.echo ? { input, got } : a.value === undefined ? {} : a.value, parts: (a.parts || []).map(pick) }
}
`
const lab = { files: {
  'cores/lab.js': `${script}
module.exports = {
  *make(input) {
    const [before, act] = input.parts, use = yield { read: act }, output = yield { read: use.parts[2] }
    const out = yield* run(output.value, input, before, act)
    return out.refuse ? out : { value: out.value, parts: [output.value.first || before, act, ...out.parts] }
  },
  add(state, made) { return state === undefined ? { first: made, log: [] } : { first: state.first, log: [...state.log, made.value] } }
}`,
  'cores/node.js': `${script}
module.exports = { *make(input) { return yield* run(input.value, input) } }`,
  // Not pure: says how often it was run.
  'cores/count.js': `let n = 0
module.exports = { *make() { return { value: { n: ++n }, parts: [] } } }`,
  // Reads a file beside itself.
  'cores/menu.js': `const menu = require('./menu.json')
module.exports = { *make({ value }) { return Object.hasOwn(menu, value.name) ? { value: { name: value.name, price: menu[value.name] }, parts: [] } : { refuse: 'not on the menu' } } }`,
  'cores/menu.json': '{"tea":3,"cake":5}'
} }
const broken = { files: { 'cores/broken.js': 'module.exports = {' } }
const rootless = { root: 'missing', files: { 'cores/other.js': 'module.exports = { *make() { return { value: {}, parts: [] } } }' } }
module.exports = { lab, broken, rootless }
