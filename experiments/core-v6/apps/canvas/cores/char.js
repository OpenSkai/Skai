// One letter: marks, and where each one sits.
const strokes = require('../alphabet')
const { places } = require('../places')

module.exports = {
  *make(state, { args: { letter, at }, parts }) {
    if (typeof letter !== 'string' || [...letter].length !== 1 || /\s/.test(letter)) return { refuse: 'a char is one letter' }
    const marks = []
    if (parts.length) {
      for (const read of parts) marks.push(yield { read })
    } else {
      const paths = strokes(letter)
      if (!paths) return { refuse: `the alphabet has no ${letter}` }
      for (const path of paths) marks.push(yield { core: 'mark', op: 'letter', args: { path } })
      at = marks.map(({ shift: [dx, dy] }) => ({ dx, dy }))
    }
    return { value: { letter, at: places('mark', marks, at) }, parts: marks.map(m => m.handle) }
  },
}
