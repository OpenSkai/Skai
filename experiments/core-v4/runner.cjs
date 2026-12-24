// Runs one core. Reads one event per line on stdin and answers each with one
// line on fd 3: {effects} or {error}. The supervisor discards the process after
// an error, so nothing here has to repair a core's state.
const { randomUUID } = require('node:crypto')
const { writeSync } = require('node:fs')
const { Worker } = require('node:worker_threads')

// Stdin closing ends an idle core. A core stuck in a loop never sees that, so
// a second thread watches for the supervisor going away.
new Worker(`setInterval(() => {
  if (process.ppid !== ${Number(process.argv[2])}) process.kill(process.pid, 'SIGKILL')
}, 250)`, { eval: true }).unref()

let core, state
const refs = new Map()

function outgoing(effect) {
  if (effect && effect.call && typeof effect.ref === 'string') {
    const id = randomUUID()
    refs.set(id, effect.ref)
    const { target, op, args } = effect.call
    return { id, target, op, args }
  }
  if (effect && effect.reply !== undefined) return { reply: effect.reply }
  throw Error('an effect must be a call with a ref, or a reply')
}

function handle(event) {
  if (event.kind === 'restore') {
    core = require(process.argv[1])
    state = core.initial()
  }
  if (event.kind === 'result') {
    const { id, value } = event
    event = { kind: 'result', ref: refs.get(id), value }
    refs.delete(id)
  }
  const next = core.step(state, event)
  if (!next || !Array.isArray(next.effects)) throw Error('step must return {state, effects}')
  state = next.state
  return { effects: next.effects.map(outgoing) }
}

function answer(line) {
  let out
  try {
    out = JSON.stringify(handle(JSON.parse(line)))
  } catch (e) {
    out = JSON.stringify({ error: String((e && e.message) || e) })
  }
  const bytes = Buffer.from(out + '\n')
  for (let n = 0; n < bytes.length;) n += writeSync(3, bytes, n)
}

// Not readline: it also splits on U+2028, which is legal inside JSON.
let partial = ''
process.stdin.setEncoding('utf8')
process.stdin.on('data', chunk => {
  const lines = chunk.split('\n')
  lines[0] = partial + lines[0]
  partial = lines.pop()
  lines.forEach(answer)
})
process.stdin.on('end', () => process.exit())
