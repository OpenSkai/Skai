// Where something sits inside a char or a word, in CSS pixels at 100% zoom.
const place = exports.place = ({ dx = 0, dy = 0 } = {}) => {
  if (![dx, dy].every(Number.isFinite)) throw Error('a place needs numbers')
  return { dx, dy }
}

// One place for each part.
exports.places = (parts, at) => {
  if (!Array.isArray(at) || at.length !== parts.length) throw Error('at must have a place for each part')
  return at.map(p => place(p ?? undefined))
}

// One character without whitespace. Some take two code units.
exports.isLetter = v => typeof v === 'string' && [...v].length === 1 && !/\s/.test(v)
