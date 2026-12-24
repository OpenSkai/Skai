// A place inside a char or word. `from` is left out: it is always the center.
exports.place = ({ dx = 0, dy = 0, scale = 1 } = {}) => {
  if (![dx, dy, scale].every(Number.isFinite) || scale <= 0) throw Error('a place needs numbers, and a scale above 0')
  return { dx, dy, scale }
}

// One place for each part, all of them made by `core`.
exports.places = (core, parts, at) => {
  if (!parts.every(p => p.definition.producer.split('@')[0] === core)) throw Error(`this is made from ${core}s only`)
  if (!Array.isArray(at) || at.length !== parts.length) throw Error(`at must have a place for each ${core}`)
  return at.map(exports.place)
}
