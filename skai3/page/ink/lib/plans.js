'use strict'
// What the supervisor makes of the nth act it is given (counted from 1), by the request's id. Everything else goes well.
// `look` says how often the first looks are answered `busy`.
function plan(name, what) {
  const f = () => {
    const nth = new Map()
    let looks = what.look || 0
    return (o, seen) => {
      if (o.op === 'look') return looks > 0 ? (looks--, 'busy') : 'ok'
      if (!nth.has(o.id)) nth.set(o.id, nth.size + 1)
      const l = [].concat(what[nth.get(o.id)] || 'ok')
      return seen < l.length ? l[seen] : l[l.length - 1] === 'busy' ? 'ok' : l[l.length - 1]
    }
  }
  Object.defineProperty(f, 'name', { value: name })
  return f
}
const all = { plan }
const words = { failed: 'fails', error: 'is an error', refused: 'is refused', unresolved: 'is unresolved', busy: 'is busy',
  slow: 'waits for a slow command', 'slow failed': 'waits for a slow command and fails', 'slow refused': 'waits for a slow command and is refused' }
for (const [w, text] of Object.entries(words)) {
  all[w + 1] = plan('the first act ' + text, { 1: w })
  all[w + 2] = plan('the second act ' + text, { 2: w })
}
all.busy12 = plan('the first act is busy twice, the second once', { 1: ['busy', 'busy'], 2: ['busy'] })
all.slow12 = plan('the first two acts wait for slow commands', { 1: 'slow', 2: 'slow' })
all.slow13 = plan('the first and the third act wait for slow commands', { 1: 'slow', 3: 'slow' })
module.exports = all
