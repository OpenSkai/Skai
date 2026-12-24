// Holds things and where they are. It does not know what they are.
const { place } = require('../places')
const empty = { items: [] }

function get(items, item) {
  const found = items.find(i => i.item === item)
  if (!found) throw Error(`no item ${item}`)
  return found
}

// Where something is, measured from the center.
function position(items, { from, dx, dy }) {
  if (from === null) return [dx, dy]
  const [x, y] = position(items, get(items, from))
  return [x + dx, y + dy]
}

// Whatever was placed from the item is attached to what the item was placed from.
function without(items, item) {
  const gone = get(items, item)
  return items.filter(i => i !== gone).map(i =>
    i.from === item ? { ...i, from: gone.from, dx: i.dx + gone.dx, dy: i.dy + gone.dy } : i)
}

function placed(items, given = {}, item) {
  const { from = null } = given
  for (let at = from; at !== null; at = get(items, at).from) {
    if (at === item) throw Error('that would place it from itself')
  }
  return { from, ...place(given) }
}

// How several items sit, measured from the first, and the place of the first
// once the others are gone.
function combine(items, names) {
  if (new Set(names).size !== names.length) throw Error('an item is listed twice')
  const all = names.map(name => get(items, name))
  const [[x, y], ...rest] = all.map(i => position(items, i))
  const { from, dx, dy, scale } = get(names.slice(1).reduce(without, items), names[0])
  const at = [[x, y], ...rest].map((p, i) =>
    ({ dx: (p[0] - x) / scale, dy: (p[1] - y) / scale, scale: all[i].scale / scale }))
  return { parts: all.map(i => i.thing), at, place: { from, dx, dy, scale } }
}

// `from` is a dependency when it is an item. The value holds the rest of a place.
const reference = from => from === null ? [] : [from]

const operations = {
  *place({ items }, { core, args = {}, items: names, place: given }, input) {
    names = names ?? []
    let place, parts = []
    if (names.length) {
      if (given) return { refuse: 'combined items stay where they are, so they take no place' }
      let at
      ({ parts, at, place } = combine(items, names))
      args = { ...args, at }
    } else {
      place = placed(items, given)
    }
    const { handle } = yield { core, op: 'make', args, parts }
    const { from, ...rest } = place
    // How many items were combined tells them from a `from` after them.
    return { value: { op: 'place', items: names.length, ...rest }, parts: [handle, input, ...names, ...reference(from)] }
  },
  *move({ items }, { item, place }, input) {
    get(items, item)
    if (!place) return { refuse: 'a move needs a place' }
    const { from, ...rest } = placed(items, place, item)
    return { value: { op: 'move', ...rest }, parts: [item, input, ...reference(from)] }
  },
  *remove({ items }, { item }, input) {
    get(items, item)
    return { value: { op: 'remove' }, parts: [item, input] }
  },
}

module.exports = {
  *make(state = empty, { op, args, input }) {
    if (!Object.hasOwn(operations, op)) return { refuse: `the canvas cannot ${op}` }
    return yield* operations[op](state, args, input)
  },
  add({ items } = empty, { handle, definition, value: { op, items: combined = 0, ...rest } }) {
    const [subject, , ...others] = definition.dependencies // the input is second
    if (op === 'remove') return { items: without(items, subject) }
    const place = { from: others[combined] ?? null, ...rest }
    if (op === 'move') return { items: items.map(i => i.item === subject ? { ...i, ...place } : i) }
    return { items: [...others.slice(0, combined).reduce(without, items), { item: handle, thing: subject, ...place }] }
  },
}
