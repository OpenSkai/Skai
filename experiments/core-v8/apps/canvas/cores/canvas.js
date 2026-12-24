// Holds things and where they are. It does not know what they are.
//
// A version sets some items to exact values, and leaves the rest alone:
//   {"set":[{"item","last","thing","from","dx","dy","gone"}]}
// Items, versions and things are parts of it, given here by their number. `item`
// is left out for the one this version creates, `last` when it is this version,
// `thing` when the item already has one, and `gone` when it is not.
const own = 'canvas'

// Why an act is lost. Thrown, so that every helper can say it.
class Lost extends Error {}
const lose = why => { throw new Lost(why) }

const find = (items, item) => items.find(i => i.item === item)
const there = (items, item) => find(items, item)?.gone === false

function write(before, act, set) {
  const parts = [before, act]
  const refer = name => {
    if (name === undefined) return undefined
    if (!parts.includes(name)) parts.push(name)
    return parts.indexOf(name)
  }
  const value = {
    set: set.map(({ item, last, thing, from, dx, dy, gone }) =>
      ({ thing: refer(thing), from: refer(from), item: refer(item), last: refer(last), dx, dy, gone: gone || undefined })),
  }
  return { value, parts }
}

// What a version set, by name.
const read = ({ handle, value, parts }) => value.set.map(({ item, last, thing, from, dx, dy, gone = false }) =>
  ({ item: parts[item] ?? handle, last: parts[last] ?? handle, thing: parts[thing], from: parts[from], dx, dy, gone }))

function apply(items, set) {
  const next = [...items]
  for (const i of set) {
    const at = items.findIndex(({ item }) => item === i.item)
    if (at < 0) next.push(i)
    else next[at] = { ...i, thing: items[at].thing }
  }
  return next
}

// The canvas's beginning. Nothing ever leaves, so only the beginning has no items.
function center(items, current) {
  if (!items.length) return current
  let at = items[0].item
  for (let i; (i = find(items, at));) at = i.from
  return at
}

// Where something is, measured from the center.
function position(items, item) {
  let x = 0, y = 0
  for (let i = find(items, item); i; i = find(items, i.from)) {
    x += i.dx
    y += i.dy
  }
  return [x, y]
}

function checkLoops(items, set) {
  for (const { from } of set) {
    const passed = new Set()
    for (let i = find(items, from); i; i = find(items, i.from)) {
      if (passed.has(i.item)) lose('that would place it from itself')
      passed.add(i.item)
    }
  }
}

function offset({ dx = 0, dy = 0 }) {
  if (![dx, dy].every(Number.isFinite)) lose('dx and dy must be numbers')
  return { dx, dy }
}

function expect(parts, least, most, what) {
  if (parts.length < least || parts.length > most) lose(`this takes ${what}`)
}

function* follows(version, earlier) {
  while (version !== undefined && version !== earlier) version = (yield { read: version }).parts[0]
  return version !== undefined
}

// The items that some versions are the `last` of. A version is that for one item
// at most, besides those it left gone.
function* named(canvas, lasts) {
  const items = []
  for (const last of lasts) {
    let item
    if (last !== canvas.center && (yield* follows(canvas.current, last))) {
      const set = read(yield { read: last }).filter(i => i.last === last)
      item = (set.find(i => !i.gone) ?? set[0])?.item
    }
    items.push(item)
    canvas.reached.push(item)
  }
  return items
}

function inFrame({ seen }, item) {
  if (!there(seen, item)) lose('that was not on the canvas in your frame')
}

// The items an act changes.
function* changing(canvas, lasts, from) {
  const items = yield* named(canvas, lasts)
  if (from !== undefined) canvas.reached.push(from)
  items.forEach((item, n) => {
    inFrame(canvas, item)
    if (!there(canvas.now, item)) lose('that is no longer on the canvas')
    if (find(canvas.now, item).last !== lasts[n]) lose('that was changed since')
  })
  return items.map(item => find(canvas.now, item))
}

// The item an act leans on.
function leaning(canvas, from) {
  if (from === canvas.center) return from
  canvas.reached.push(from)
  inFrame(canvas, from)
  if (!there(canvas.now, from)) lose('what it is placed from is no longer on the canvas')
  return from
}

const operations = {
  *place(canvas, value, parts) {
    const { core, args = {} } = value
    const makes = core !== undefined
    expect(parts, makes ? 0 : 1, makes ? 1 : 2, makes ? 'perhaps an item to place from' : 'a thing, and perhaps an item to place from')
    const from = leaning(canvas, parts[makes ? 0 : 1] ?? canvas.center)
    const place = offset(value)
    const thing = makes ? (yield { core, value: args, parts: [] }).handle : parts[0]
    return [{ thing, from, ...place }]
  },

  *copy(canvas, value, parts) {
    expect(parts, 1, 2, 'the thing to copy, and perhaps an item to place it from')
    const [item] = yield* named(canvas, parts.slice(0, 1))
    const from = leaning(canvas, parts[1] ?? canvas.center)
    inFrame(canvas, item)
    return [{ thing: find(canvas.now, item).thing, from, ...offset(value) }]
  },

  *combine(canvas, { core, args = {} }, parts) {
    expect(parts, 1, Infinity, 'the things to combine')
    const items = yield* changing(canvas, parts)
    if (args === null || typeof args !== 'object' || Array.isArray(args)) lose('args must be an object')
    if (new Set(items).size !== items.length) lose('that is listed twice')
    const at = items.map(i => position(canvas.now, i.item)).map(([x, y], n, [first]) => ({ dx: x - first[0], dy: y - first[1] }))
    const { handle: thing } = yield { core, value: { ...args, at }, parts: items.map(i => i.thing) }
    const [{ from, dx, dy }] = items
    return [{ thing, from, dx, dy }, ...items.map(leave)]
  },

  *move(canvas, value, parts) {
    expect(parts, 1, 2, 'the thing to move, and perhaps an item to place it from')
    const [{ item, from }] = yield* changing(canvas, parts.slice(0, 1), parts[1])
    return [{ item, from: parts[1] === undefined ? from : leaning(canvas, parts[1]), ...offset(value) }]
  },

  *remove(canvas, value, parts) {
    expect(parts, 1, 1, 'the thing to remove')
    return (yield* changing(canvas, parts)).map(leave)
  },

  *undo({ current, now, frame, actor, reached }, value, parts) {
    expect(parts, 1, 1, 'the version to undo')
    const [undone] = parts
    if (!(yield* follows(current, undone))) lose('that is not a version of the canvas')
    const version = yield { read: undone }
    const [before, act] = version.parts
    if (!before) lose('nothing comes before that')
    const set = read(version)
    reached.push(...set.map(i => i.item))
    if ((yield { read: act }).parts[0] !== actor) lose('only whoever made a change can undo it')
    if (!(yield* follows(frame, undone))) lose('that had not happened in your frame')
    // An item's `last` says all of what it is: undo puts the old one back.
    if (set.some(i => find(now, i.item).last !== i.last)) lose('that was changed since')
    const { items } = yield { state: before }
    return set.map(i => {
      const was = find(items, i.item)
      return was ? { ...was, thing: undefined } : leave(i)
    })
  },
}

// Gone as of this version, and still where it was.
const leave = ({ item, from, dx, dy }) => ({ item, from, dx, dy, gone: true })

// What to tell whoever lost: the `last` of each item it reached for, or of what
// that was combined into.
function* whatIsThere({ now, reached }) {
  const lasts = new Set()
  for (const item of reached) {
    let i = find(now, item)
    while (i?.gone) {
      const made = read(yield { read: i.last }).find(({ item }) => item === i.last)
      i = made && made.item !== i.item ? find(now, made.item) : undefined
    }
    if (i) lasts.add(i.last)
  }
  return [...lasts]
}

module.exports = {
  *make({ value, parts: [current, act] }) {
    if (value !== 'act') return { refuse: 'the canvas takes acts only' }
    const [actor, given, output] = (yield { read: act }).parts
    const { value: { frame: names }, parts: [, ...handles] } = yield { read: given }
    const frame = handles[names.indexOf(own)] // undefined if the actor was not given the canvas
    const { value: request, parts } = yield { read: output }
    if (!Object.hasOwn(operations, request?.op ?? '')) return { refuse: `the canvas cannot ${request?.op}` }
    const now = (yield { state: current }).items
    const canvas = {
      actor, current, frame, now,
      seen: frame === undefined ? [] : (yield { state: frame }).items,
      center: center(now, current),
      reached: [], // the items it named
    }
    try {
      const set = yield* operations[request.op](canvas, request, parts)
      checkLoops(apply(now, set), set)
      return write(current, act, set)
    } catch (e) {
      if (!(e instanceof Lost)) throw e
      return { refuse: e.message, now: yield* whatIsThere(canvas) }
    }
  },
  add: (state, version) => ({ items: state === undefined ? [] : apply(state.items, read(version)) }),
}
