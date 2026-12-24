// Runs one core. Reads one event per line on stdin and answers each with one
// line on fd 3: {effects} or {error}. A restore event replaces the state.
const { writeSync } = require('node:fs')
const { Worker } = require('node:worker_threads')

// Stdin closing ends an idle core. A core stuck in a loop never sees that, so
// a second thread watches for the supervisor going away.
new Worker(`setInterval(() => {
  if (process.ppid !== ${Number(process.argv[2])}) process.kill(process.pid, 'SIGKILL')
}, 250)`, { eval: true }).unref()

let core, state

function check(effect) {
  const { call, ref, start, then, reply, flush } = effect || {}
  if (call && typeof ref === 'string') return { call, ref }
  if (start && typeof then === 'string') return { start, then }
  if (reply !== undefined) return { reply, flush: flush === true }
  throw Error('an effect must be a call with a ref, a start with a then, or a reply')
}

function handle(event) {
  if (event.kind === 'restore') {
    core = require(process.argv[1])
    state = core.initial()
  }
  const next = core.step(state, event)
  if (!next || !Array.isArray(next.effects)) throw Error('step must return {state, effects}')
  state = next.state
  return { effects: next.effects.map(check) }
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
