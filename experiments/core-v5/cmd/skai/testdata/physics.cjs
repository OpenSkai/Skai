// Random sequences against the notes core, checking what the spec promises.
const { isDeepStrictEqual } = require('node:util')
const core = require(process.argv[2])
const GAP = 16

let seed = 1
const random = n => { seed = (seed * 1103515245 + 12345) % 2147483648; return Math.floor(seed / 65536) % n }
const assert = (ok, what, detail) => { if (!ok) throw Error(what + ' ' + JSON.stringify(detail)) }

function paper(changes) {
  let state = core.step(core.initial(), { kind: 'restore', revision: changes.length, changes, children: [] }).state
  return (op, value) => {
    let out = core.step(state, { kind: 'request', op, handle: 'h', value })
    if (out.effects[0].call) {
      changes.push({ handle: 'h', value: JSON.parse(JSON.stringify(out.effects[0].call.args.change)) })
      out = core.step(out.state, { kind: 'result', ref: out.effects[0].ref, value: { revision: changes.length } })
    }
    state = out.state
    return out.effects[0].reply
  }
}
function fold(changes) {
  const notes = {}
  for (const c of changes) for (const [id, f] of Object.entries(c.value.notes)) notes[id] = { ...notes[id], ...f }
  return notes
}
const near = (a, b) => a.x < b.x + b.width + GAP && b.x < a.x + a.width + GAP && a.y < b.y + b.height + GAP && b.y < a.y + a.height + GAP

let requests = 0
for (let run = 0; run < 300; run++) {
  const fractions = run % 3 === 0
  const size = () => 10 + random(120) + (fractions ? random(1000) / 997 : 0)
  const place = () => random(500) - 250 + (fractions ? random(1000) / 997 : 0)
  const changes = [], ids = [], log = []
  const send = paper(changes)
  for (let i = 0; i < 25; i++) {
    const before = fold(changes)
    const id = ids[random(ids.length || 1)]
    let op = ['add', 'add', 'move', 'move', 'pin'][random(5)], value, wanted
    if (!id) op = 'add'
    if (op === 'add') {
      value = { id: 'n' + i, text: 't', width: size(), height: size(), x: place(), y: place() }
      if (id && random(2)) value.near = id
      const from = value.near ? before[value.near] : { x: 0, y: 0 }
      wanted = { x: from.x + value.x, y: from.y + value.y }
      ids.push(value.id)
    } else if (op === 'move') wanted = value = { id, x: place(), y: place() }
    else value = { id, pinned: random(3) > 0 }
    log.push([op, value])

    // A core restored from the changes so far must decide the same.
    const twin = paper(structuredClone(changes))(op, value)
    const reply = send(op, value)
    requests++
    assert(reply.status === 'ok', 'refused', reply)
    assert(isDeepStrictEqual(reply, twin), 'restoring changed the outcome', [reply, twin])
    const after = fold(changes), all = Object.entries(after)
    for (const [a, p] of all) for (const [b, q] of all) if (a < b) assert(!near(p, q), 'overlap', [a, p, b, q, log])
    for (const [other, p] of all) {
      const was = before[other]
      const moved = !was || was.x !== p.x || was.y !== p.y
      assert(moved === (other in reply.moved), 'moved is wrong', [other, reply])
      if (other !== value.id && was && was.pinned) assert(!moved, 'a pin gave way', log)
    }
    if (wanted && !fractions) {
      // No whole position closer to the wanted one is free of pinned notes.
      const me = after[value.id], pins = all.filter(([o, p]) => o !== value.id && p.pinned).map(([, p]) => p)
      const d = Math.hypot(me.x - wanted.x, me.y - wanted.y), r = Math.min(40, Math.ceil(d))
      for (let x = -r; x <= r; x++) for (let y = -r; y <= r; y++)
        if (Math.hypot(x, y) < d - 1e-9) assert(pins.some(p => near({ ...me, x: wanted.x + x, y: wanted.y + y }, p)), 'could be closer', [me, wanted, x, y])
    }
  }
  const again = []
  const replay = paper(again)
  for (const [op, value] of log) replay(op, value)
  assert(isDeepStrictEqual(again, changes), 'not deterministic', log)
}
console.log(requests + ' requests')
