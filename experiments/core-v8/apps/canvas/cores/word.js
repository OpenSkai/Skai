// Chars side by side. How wide one is comes from its marks.
const { places, isLetter } = require('../places')
const gap = 3

const isChar = ({ value, parts }) =>
  isLetter(value?.letter) && Array.isArray(value.at) && parts.length > 0 && value.at.length === parts.length

module.exports = {
  *make({ value, parts }) {
    const { text } = value ?? {}
    let { at } = value ?? {}
    const chars = []
    if (parts.length) {
      for (const read of parts) {
        const char = yield { read }
        if (!isChar(char)) return { refuse: 'a word is made from chars only' }
        chars.push(char)
      }
    } else {
      if (typeof text !== 'string' || !text || /\s/.test(text)) return { refuse: 'a word is letters without whitespace' }
      at = []
      let edge = 0
      for (const letter of text) {
        const char = yield { core: 'char', value: { letter }, parts: [] }
        const xs = []
        for (const [i, read] of char.parts.entries()) {
          for (const [x] of (yield { read }).value.path) xs.push(char.value.at[i].dx + x)
        }
        const left = Math.min(...xs), right = Math.max(...xs)
        at.push({ dx: edge - left })
        edge += right - left + gap
        chars.push(char)
      }
    }
    const spelled = chars.map(c => c.value.letter).join('')
    if (text !== undefined && text !== spelled) return { refuse: `these chars spell ${spelled}` }
    return { value: { text: spelled, at: places(chars, at) }, parts: chars.map(c => c.handle) }
  },
}
