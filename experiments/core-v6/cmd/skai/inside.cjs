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

let root
const cores = new Map([['observer', {
  producer: 'observer@1',
  *make(state, { args: { handles } }) {
    if (!Array.isArray(handles)) return { refuse: 'an observer holds a list of handles' }
    return { value: { holds: handles }, parts: handles }
  },
  add: (state, made) => made.value,
}]])

function load() {
  const app = JSON.parse(readFileSync(`${dir}/app.json`, 'utf8'))
  for (const file of readdirSync(`${dir}/cores`).filter(f => f.endsWith('.js'))) {
    const name = file.slice(0, -3)
    if (name === 'input' || cores.has(name)) throw Error(`a core cannot be called ${name}`)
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

function put(producer, dependencies, value) {
  dependencies.forEach(find)
  const text = canonical({ definition: { producer, dependencies }, value })
  const handle = 'h/' + createHash('sha256').update(text).digest('hex')
  if (!known.has(handle)) fresh.set(handle, { handle, ...JSON.parse(text) })
  return find(handle)
}

// Whatever else a core returns goes to whoever asked, and is not recorded.
function make(name, { op, args = {}, parts = [] }, input, state, before = []) {
  const core = cores.get(name)
  if (!core) throw Error(`no core ${name}`)
  const run = core.make(state, { op, args, parts, input })
  let step = run.next()
  while (!step.done) {
    const { read, core: other } = step.value
    step = run.next(read ? find(read) : make(other, step.value, input))
  }
  const { refuse, value, parts: used = [], ...rest } = step.value
  if (refuse !== undefined) throw Error(refuse)
  return { ...rest, ...put(core.producer, [...before, ...used], value) }
}

const holder = name => moved.get(name) || holders.get(name) || { revisions: [] }

const coreOf = name => name === root ? root : 'observer'

// The only way a holder's state is built.
const extend = (name, { revisions, state }, handle) =>
  ({ revisions: [...revisions, handle], state: cores.get(coreOf(name)).add(state, find(handle)) })

const fold = (name, revisions) => revisions.reduce((now, h) => extend(name, now, h), { revisions: [] })

function revise(name, event, input) {
  const now = holder(name)
  const made = make(coreOf(name), event, input, now.state, now.revisions.slice(-1))
  moved.set(name, extend(name, now, made.handle))
  return made
}

const current = name => holder(name).revisions.at(-1) ?? null

const operations = {
  dispatch({ op, args }, by, input) {
    const { handle, hold } = revise(root, { op, args }, input)
    if (hold) revise(by, { args: { handles: hold } }, input)
    return { status: 'ok', handle }
  },
  hold({ handles }, by, input) {
    return { status: 'ok', handle: revise(by, { args: { handles } }, input).handle }
  },
  undo() {
    const { revisions } = holder(root)
    if (!revisions.length) throw Error('nothing to undo')
    moved.set(root, fold(root, revisions.slice(0, -1)))
    return { status: 'ok', handle: current(root) }
  },
}

function answer(message) {
  fresh = new Map()
  moved = new Map()
  let value = null
  if (message.holders) {
    load()
    for (const { definition: d, value } of message.handles) put(d.producer, d.dependencies, value)
    for (const [name, revisions] of Object.entries(message.holders)) moved.set(name, fold(name, revisions))
  } else {
    const { id, op, args, by } = message
    if (op === 'state') {
      const name = args.name ?? root
      return { value: { handle: current(name), state: holder(name).state ?? null } }
    }
    if (by === root) throw Error(`${by} is not an observer`)
    const input = put('input@1', holder(by).revisions.slice(-1), { id, op, args })
    value = operations[op](args, by, input.handle)
  }
  const commit = {
    handles: [...fresh.values()].map(({ definition, value }) => ({ definition, value })),
    moves: Object.fromEntries([...moved.keys()].map(name => [name, current(name)])),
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
