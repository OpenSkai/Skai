// One letter: marks, and where each one sits.
const strokes = require('../alphabet')
const { places, isLetter } = require('../places')

const isPoint = p => Array.isArray(p) && p.length === 2 && p.every(Number.isFinite)

// Whoever draws a mark makes it, so this is where one is first looked at.
function isMark({ value }) {
  const path = value?.path
  return Array.isArray(path) && path.length > 0 && path.every(isPoint) && path[0].every(n => n === 0)
}

module.exports = {
  *make({ value, parts }) {
    const { letter, at } = value ?? {}
    if (!isLetter(letter)) return { refuse: 'a char is one letter' }
    if (parts.length) {
      for (const read of parts) {
        if (!isMark(yield { read })) return { refuse: 'a char is made from marks only, and a mark is a path of [x, y] points from [0, 0]' }
      }
      return { value: { letter, at: places(parts, at) }, parts }
    }
    const paths = strokes(letter)
    if (!paths) return { refuse: `the alphabet has no ${letter}` }
    return {
      value: { letter, at: paths.map(([[dx, dy]]) => ({ dx, dy })) },
      parts: paths.map(path => ({ value: { path: path.map(([x, y]) => [x - path[0][0], y - path[0][1]]) }, parts: [] })),
    }
  },
}
