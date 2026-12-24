// Chars side by side. How wide one is comes from its marks.
const { places } = require('../places')
const gap = 3

module.exports = {
  *make(state, { args: { text, at }, parts }) {
    const chars = []
    if (parts.length) {
      for (const read of parts) chars.push(yield { read })
    } else {
      if (typeof text !== 'string' || !text || /\s/.test(text)) return { refuse: 'a word is letters without whitespace' }
      at = []
      let edge = 0
      for (const letter of text) {
        const char = yield { core: 'char', op: 'make', args: { letter } }
        const xs = []
        for (const [i, read] of char.definition.dependencies.entries()) {
          const { dx, scale } = char.value.at[i]
          for (const [x] of (yield { read }).value.path) xs.push(dx + scale * x)
        }
        at.push({ dx: edge - Math.min(...xs) })
        edge += Math.max(...xs) - Math.min(...xs) + gap
        chars.push(char)
      }
    }
    at = places('char', chars, at)
    const spelled = chars.map(c => c.value.letter).join('')
    if (text !== undefined && text !== spelled) return { refuse: `these chars spell ${spelled}` }
    return { value: { text: spelled, at }, parts: chars.map(c => c.handle) }
  },
}
