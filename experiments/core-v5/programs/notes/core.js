// One conversation's paper. A change is {notes: {id: fields}}: what each note
// became, never why. Restoring only merges fields, so the rules below can be
// replaced without moving anything already placed.
const GAP = 16

// A gap along either axis is enough to keep two notes apart.
const touching = (a, b) =>
  a.x < b.x + b.width + GAP && b.x < a.x + a.width + GAP &&
  a.y < b.y + b.height + GAP && b.y < a.y + a.height + GAP

// Rounding edges outward to a power of two keeps float error from leaving a
// note a hair inside the gap.
const up = n => Math.ceil(n * 64) / 64
const down = n => Math.floor(n * 64) / 64

// The closest free position. Around rectangles it always lies where some edge,
// or the wanted coordinate itself, crosses another, so checking those is exact.
function nearest(note, placed) {
  const free = p => !placed.some(b => touching(p, b))
  if (free(note)) return note
  const byDistance = (from, all) => [...new Set(all)].sort((a, b) => Math.abs(a - from) - Math.abs(b - from) || b - a)
  const xs = byDistance(note.x, [note.x, ...placed.flatMap(b => [up(b.x + b.width + GAP), down(b.x - note.width - GAP)])])
  const ys = byDistance(note.y, [note.y, ...placed.flatMap(b => [up(b.y + b.height + GAP), down(b.y - note.height - GAP)])])
  let best = null, distance = Infinity
  for (const x of xs) {
    if (Math.abs(x - note.x) >= distance) break
    for (const y of ys) {
      const d = Math.hypot(x - note.x, y - note.y)
      if (d >= distance) break
      if (free({ ...note, x, y })) [best, distance] = [{ ...note, x, y }, d]
    }
  }
  if (!best) throw Error('no free position')
  return best
}

// Pinned notes hold, then the subject lands, then notes it did not hit stay
// put, then the ones it did hit find room, closest first.
function settle(notes, subject) {
  const others = [...notes.values()].filter(n => n.id !== subject.id)
  const placed = others.filter(n => n.pinned)
  const landed = nearest(subject, placed)
  placed.push(landed)
  const hit = []
  for (const n of others.filter(n => !n.pinned)) (placed.some(b => touching(n, b)) ? hit : placed).push(n)
  const far = n => Math.hypot(n.x - landed.x, n.y - landed.y)
  const moved = [landed]
  for (const n of hit.sort((a, b) => far(a) - far(b))) {
    const to = nearest(n, placed)
    placed.push(to)
    moved.push(to)
  }
  return moved
}

const LIMIT = 1e9
const number = n => Number.isFinite(n) && Math.abs(n) <= LIMIT
const fail = error => ({ error })

// decide returns the fields each note gains, by id.
function decide(notes, op, v) {
  if (!v || typeof v.id !== 'string' || !v.id) return fail('a note needs an id')
  const note = notes.get(v.id)
  if (op === 'add') {
    const { id, text, width, height, near, x = 0, y = 0 } = v
    if (note) return fail(`there is already a note ${id}`)
    if (typeof text !== 'string' || ![width, height, x, y].every(number) || width <= 0 || height <= 0) return fail('invalid note')
    const from = near === undefined ? { x: 0, y: 0 } : notes.get(near)
    if (!from) return fail(`no note ${near}`)
    const [landed, ...rest] = settle(notes, { id, text, width, height, x: from.x + x, y: from.y + y, pinned: false })
    const { id: _, ...fields } = landed
    return { fields: [[id, fields], ...rest.map(position)] }
  }
  if (!note) return fail(`no note ${v.id}`)
  if (op === 'pin') {
    if (typeof v.pinned !== 'boolean') return fail('pinned must be true or false')
    return { fields: note.pinned === v.pinned ? [] : [[v.id, { pinned: v.pinned }]] }
  }
  if (![v.x, v.y].every(number)) return fail('a position needs x and y')
  const moved = settle(notes, { ...note, x: v.x, y: v.y })
  return { fields: moved.filter(n => n.x !== notes.get(n.id).x || n.y !== notes.get(n.id).y).map(position) }
}
const position = n => [n.id, { x: n.x, y: n.y }]

function merge(notes, fields) {
  const next = new Map(notes)
  for (const [id, f] of fields) next.set(id, { ...next.get(id), id, ...f })
  return next
}

const reply = (state, value) => ({ state: { notes: state.notes }, effects: [{ reply: value }] })
const report = fields => ({
  status: 'ok',
  moved: Object.fromEntries(fields.filter(([, f]) => 'x' in f).map(([id, f]) => [id, { x: f.x, y: f.y }])),
})

function step(state, event) {
  switch (event.kind) {
    case 'restore':
      return { state: { notes: event.changes.reduce((notes, c) => merge(notes, Object.entries(c.value.notes)), new Map()) }, effects: [] }
    case 'request': {
      const { error, fields } = decide(state.notes, event.op, event.value)
      if (error) return reply(state, { status: 'failed', error })
      if (!fields.length) return reply(state, report(fields))
      return {
        state: { notes: merge(state.notes, fields), fields },
        effects: [{ call: { target: 'self', op: 'persist', args: { change: { notes: Object.fromEntries(fields) } } }, ref: 'notes' }],
      }
    }
    case 'result':
      return reply(state, report(state.fields))
  }
}

module.exports = { initial: () => ({ notes: new Map() }), step }
