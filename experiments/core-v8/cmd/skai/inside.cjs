// The half of the supervisor that lives in an application's process. It makes
// the handles: of what an actor was given, what it sent, and what cores made of
// that. It reads one message per line on stdin and answers each with one commit
// on fd 3.
const { createHash } = require('node:crypto')
const { readdirSync, readFileSync, writeSync } = require('node:fs')
const { Worker } = require('node:worker_threads')
const [, dir, supervisor] = process.argv

// Stdin closing ends an idle process. A core stuck in a loop never sees that,
// so a second thread watches for the supervisor going away.
new Worker(`setInterval(() => {
  if (process.ppid !== ${Number(supervisor)}) process.kill(process.pid, 'SIGKILL')
}, 250)`, { eval: true }).unref()

let app
const cores = new Map()

function load() {
  app = JSON.parse(readFileSync(`${dir}/app.json`, 'utf8'))
  for (const file of readdirSync(`${dir}/cores`).filter(f => f.endsWith('.js'))) {
    const name = file.slice(0, -3)
    const { make, add } = require(`${dir}/cores/${file}`)
    cores.set(name, { make, add, value: { core: name, app: app.name, version: app.version } })
  }
  if (!cores.get(app.root)?.add) throw Error('the root must be a core with add')
}

const isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v)

function canonical(v) {
  if (Array.isArray(v)) return `[${v.map(canonical)}]`
  if (isObject(v)) {
    const keys = Object.keys(v).filter(k => v[k] !== undefined).sort()
    return `{${keys.map(k => `${JSON.stringify(k)}:${canonical(v[k])}`)}}`
  }
  if (v === null || ['string', 'boolean'].includes(typeof v) || Number.isFinite(v)) return JSON.stringify(v)
  throw Error(`${v} is not JSON`)
}

// What is recorded, and what the request in hand would add to it.
const known = new Map(), names = new Map()
let fresh, moved

const current = name => moved.get(name) ?? names.get(name)

function find(handle) {
  const made = fresh.get(handle) ?? known.get(handle)
  if (!made) throw Error(`no handle ${handle}`)
  return made
}

function put(value, parts) {
  parts.forEach(find)
  const text = canonical({ value, parts })
  const handle = 'h/' + createHash('sha256').update(text).digest('hex')
  if (!known.has(handle)) fresh.set(handle, { handle, ...JSON.parse(text) })
  return handle
}

// The forms only the supervisor makes. A record of who did what could
// otherwise be made up.
const reserved = ['actor', 'app,core,version', 'frame', 'lost']
const isReserved = value => value === 'run' || value === 'work' ||
  isObject(value) && reserved.includes(Object.keys(value).sort().join())

// Records what an actor or a core made. A part is a name, or more of the same.
function record(made) {
  if (!isObject(made) || made.value === undefined || !Array.isArray(made.parts) || Object.keys(made).length !== 2) {
    throw Error('a handle is made from a value and parts')
  }
  if (isReserved(made.value)) throw Error('only the supervisor makes handles like that')
  return put(made.value, made.parts.map(part => typeof part === 'string' ? part : record(part)))
}

// The root's state at each version is add over every version up to it. This is
// the only way it is built. Recent ones are kept, and any other is built again.
const versions = new Set(), states = new Map()

function keep(version, state) {
  versions.add(version)
  states.set(version, state)
  if (states.size > 200) states.delete(states.keys().next().value)
}

const add = (state, version) => cores.get(app.root).add(state, find(version))

function stateAt(version) {
  if (!versions.has(version)) throw Error(`${version} is not a version of ${app.root}`)
  const missing = []
  let at = version
  for (; at !== undefined && !states.has(at); at = find(at).parts[0]) missing.push(at)
  let state = states.get(at)
  for (const next of missing.reverse()) keep(next, state = add(state, next))
  return state
}

class Refusal extends Error {
  constructor(why, now = []) {
    super(why)
    this.now = now
  }
}

const recordRun = (name, input, output) => put('run', [put(cores.get(name).value, []), input, output])

// What a core makes of an input. A refusal or a throw ends the whole act.
function make(name, input) {
  const run = cores.get(name).make(find(input))
  let step = run.next()
  while (!step.done) step = run.next(answerCore(step.value))
  if (step.value?.refuse !== undefined) throw new Refusal(step.value.refuse, step.value.now)
  return record(step.value)
}

function answerCore({ read, state, core, value, parts }) {
  if (read !== undefined) return find(read)
  if (state !== undefined) return stateAt(state)
  if (!cores.has(core)) throw Error(`no core ${core}`)
  const input = record({ value, parts })
  const output = make(core, input)
  recordRun(core, input, output)
  return find(output)
}

// The root's next version, or a lost handle. Only a version changes anything.
function land(act) {
  const before = current(app.root)
  const input = put('act', [before, act])
  const sent = new Map(fresh)
  let outcome, why
  try {
    outcome = make(app.root, input)
    if (find(outcome).parts[0] !== before) throw Error(`${app.root} made something that does not follow its current version`)
    const state = add(stateAt(before), outcome)
    canonical(state) // or it could not be told to anyone
    keep(outcome, state)
    moved.set(app.root, outcome)
  } catch (e) {
    fresh = sent // nothing the cores made on the way
    why = String(e?.message ?? e)
    const now = Array.isArray(e?.now) ? e.now.filter(h => fresh.has(h) || known.has(h)) : []
    outcome = put({ lost: why }, [act, ...now])
  }
  recordRun(app.root, input, outcome)
  return { outcome, why }
}

const operations = {
  // Everything recorded, on starting. A new application's root begins here.
  start({ handles, names: recorded }) {
    load()
    for (const { value, parts } of handles) put(value, parts)
    fresh.forEach((made, handle) => known.set(handle, made))
    fresh.clear()
    for (const [name, handle] of Object.entries(recorded)) names.set(name, handle)
    if (!names.size) moved.set(app.root, put(app.root, []))
    if (!current(app.root)) throw Error(`this application's root was not called ${app.root}`)
    for (let at = current(app.root); at !== undefined; at = find(at).parts[0]) versions.add(at)
    stateAt(current(app.root))
    return null
  },
  frame({ by, args: { of } }) {
    if (!current(by)) moved.set(by, put({ actor: by }, []))
    of ??= [app.root, by]
    if (!Array.isArray(of)) throw Error('of must be a list of names')
    const parts = of.map(name => {
      if (!current(name)) throw Error(`nothing here is called ${name}`)
      return current(name)
    })
    return { handle: put({ frame: of }, [put({ actor: by }, []), ...parts]) }
  },
  act({ by, args: { frame, output } }) {
    const actor = put({ actor: by }, [])
    const { value, parts } = find(frame)
    if (!isObject(value) || Object.keys(value).join() !== 'frame' || parts[0] !== actor) throw Error(`that is not a frame given to ${by}`)
    const { outcome, why } = land(put('run', [actor, frame, record(output)]))
    moved.set(by, put('work', [current(by), outcome]))
    return why === undefined ? { status: 'landed', handle: outcome } : { status: 'lost', handle: outcome, why }
  },
  state({ args: { handle } }) {
    handle ??= current(app.root)
    return { handle, state: stateAt(handle) }
  },
}

function answer(message) {
  fresh = new Map()
  moved = new Map()
  const value = operations[message.op](message)
  fresh.forEach((made, handle) => known.set(handle, made))
  moved.forEach((handle, name) => names.set(name, handle))
  return {
    handles: [...fresh.values()].map(({ value, parts }) => ({ value, parts })),
    names: Object.fromEntries(moved),
    value,
  }
}

function reply(line) {
  let out
  try {
    out = canonical(answer(JSON.parse(line)))
  } catch (e) {
    out = JSON.stringify({ error: String(e?.message ?? e) })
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
  lines.forEach(reply)
})
process.stdin.on('end', () => process.exit())
