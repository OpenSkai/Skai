// The half of the supervisor that lives in an application's process. It turns
// what cores return into handles, and one request into one commit. It reads one
// message per line on stdin and answers each with one line on fd 3.
const { createHash } = require('node:crypto')
const { readdirSync, readFileSync, writeSync } = require('node:fs')
const { Worker } = require('node:worker_threads')
const [, dir, supervisor] = process.argv

// Stdin closing ends an idle process. A core stuck in a loop never sees that,
// so a second thread watches for the supervisor going away.
new Worker(`setInterval(() => {
  if (process.ppid !== ${Number(supervisor)}) process.kill(process.pid, 'SIGKILL')
}, 250)`, { eval: true }).unref()

// Made by the supervisor, so no core may take their names.
const inputProducer = 'input@1', observerProducer = 'observer@1'

// An observer's state is what it holds, and that is its revision's dependencies.
const observer = {
  producer: observerProducer,
  *make(state, { args: { handles } }) {
    if (!Array.isArray(handles)) return { refuse: 'an observer holds a list of handles' }
    for (const handle of handles) {
      const { definition: { producer, previous } } = yield { read: handle }
      if (previous === undefined || producer === observerProducer) return { refuse: 'an observer holds revisions of the root' }
    }
    return { value: {}, parts: handles }
  },
  add: (state, { definition }) => ({ holds: definition.dependencies }),
}

let root
const cores = new Map()

function load() {
  const app = JSON.parse(readFileSync(`${dir}/app.json`, 'utf8'))
  for (const file of readdirSync(`${dir}/cores`).filter(f => f.endsWith('.js'))) {
    const name = file.slice(0, -3)
    if (name === 'input' || name === 'observer') throw Error(`a core cannot be called ${name}`)
    cores.set(name, { ...require(`${dir}/cores/${file}`), producer: `${name}@${app.version}` })
  }
  root = app.root
  if (!cores.get(root)?.add) throw Error('the root must be a core with add')
}

function canonical(v) {
  if (Array.isArray(v)) return `[${v.map(canonical)}]`
  if (v && typeof v === 'object') {
    const keys = Object.keys(v).filter(k => v[k] !== undefined).sort()
    return `{${keys.map(k => `${JSON.stringify(k)}:${canonical(v[k])}`)}}`
  }
  if (v === null || ['string', 'boolean'].includes(typeof v) || Number.isFinite(v)) return JSON.stringify(v)
  throw Error(`${v} is not JSON`)
}

// What is recorded, and what the request in hand would add to it.
const known = new Map(), holders = new Map()
let fresh, moved

function find(handle) {
  const made = fresh.get(handle) || known.get(handle)
  if (!made) throw Error(`no handle ${handle}`)
  return made
}

// Only a holder's revision has a previous one, or null. JSON leaves out undefined.
function put(producer, dependencies, value, previous) {
  dependencies.forEach(find)
  const text = canonical({ definition: { producer, dependencies, previous }, value })
  const handle = 'h/' + createHash('sha256').update(text).digest('hex')
  if (!known.has(handle)) fresh.set(handle, { handle, ...JSON.parse(text) })
  return find(handle)
}

function make(core, { op, args = {}, parts = [] }, input, state, previous) {
  const run = core.make(state, { op, args, parts, input })
  let step = run.next()
  while (!step.done) {
    const { read, core: name } = step.value
    if (!read && !cores.has(name)) throw Error(`no core ${name}`)
    step = run.next(read ? find(read) : make(cores.get(name), step.value, input))
  }
  const { refuse, value, parts: used = [] } = step.value
  if (refuse !== undefined) throw Error(refuse)
  return put(core.producer, used, value, previous)
}

const holder = name => moved.get(name) || holders.get(name) || { current: null }

const coreOf = name => name === root ? cores.get(root) : observer

// The only way a holder's state is built.
const extend = (name, { state }, handle) => ({ current: handle, state: coreOf(name).add(state, find(handle)) })

// A holder as it was at one of its revisions, or before the first.
function fold(name, revision) {
  const revisions = []
  for (let h = revision; h !== null; h = find(h).definition.previous) revisions.push(h)
  return revisions.reverse().reduce((now, h) => extend(name, now, h), { current: null })
}

function revise(name, event, input) {
  const now = holder(name)
  const { handle } = make(coreOf(name), event, input, now.state, now.current)
  moved.set(name, extend(name, now, handle))
  return handle
}

const hold = (by, handles, input) => revise(by, { op: 'hold', args: { handles } }, input)

// Whoever changed the root is left holding it as it now is.
function holdRoot(by, input) {
  const { current } = holder(root)
  hold(by, current === null ? [] : [current], input)
  return { status: 'ok', handle: current }
}

const operations = {
  dispatch({ op, args }, by, input) {
    revise(root, { op, args }, input)
    return holdRoot(by, input)
  },
  hold({ handles }, by, input) {
    return { status: 'ok', handle: hold(by, handles, input) }
  },
  undo(args, by, input) {
    const { current } = holder(root)
    if (current === null) throw Error('nothing to undo')
    moved.set(root, fold(root, find(current).definition.previous))
    return holdRoot(by, input)
  },
}

function answer(message) {
  fresh = new Map()
  moved = new Map()
  let value = null
  if (message.holders) {
    load()
    for (const { definition: d, value } of message.handles) put(d.producer, d.dependencies, value, d.previous)
    for (const [name, current] of Object.entries(message.holders)) moved.set(name, fold(name, current))
  } else {
    const { id, op, args, by } = message
    if (op === 'state') {
      const { current, state = null } = holder(args.name ?? root)
      return { value: { handle: current, state } }
    }
    if (by === root) throw Error(`${by} is not an observer`)
    const input = put(inputProducer, [holder(by).current].filter(Boolean), { id, op, args })
    value = operations[op](args, by, input.handle)
  }
  const commit = {
    handles: [...fresh.values()].map(({ definition, value }) => ({ definition, value })),
    moves: Object.fromEntries([...moved].map(([name, { current }]) => [name, current])),
    value,
  }
  fresh.forEach((made, handle) => known.set(handle, made))
  moved.forEach((now, name) => holders.set(name, now))
  return message.holders ? {} : commit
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
