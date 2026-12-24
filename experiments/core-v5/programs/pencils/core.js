// A canvas: one strokes child, and one notes child per conversation. It owns no
// drawing or layout rules. Its own changes are the questions it has asked, each
// under the handle of the request that asked, which is how an answer names it.
const STROKES = 'strokes'
const ANSWER = '/answer'

const call = (target, op, args) => ({ call: { target, op, args }, ref: target || args.name })
const create = (name, program) => call(undefined, 'create', { name, program })

// Results come back one at a time. Wait for all of them, then reply. A request
// is all or nothing, so if any call was refused the whole of it is.
function gather(state, effects, done) {
  const waiting = effects.filter(e => e.call).length
  return { state: { ...state, waiting, results: {}, done }, effects }
}
function result(state, { ref, value }) {
  const results = { ...state.results, [ref]: value }
  const waiting = state.waiting - 1
  if (waiting) return { state: { ...state, waiting, results }, effects: [] }
  const refused = Object.values(results).find(v => v.status === 'failed' || v.status === 'denied')
  const reply = refused ? { status: 'failed', error: refused.error } : state.done(results)
  const { children, asked } = state
  return { state: { children, asked }, effects: [{ reply, flush: !refused }] }
}

const say = (state, reply) => ({ state, effects: [{ reply, flush: reply.status !== 'failed' }] })
const fail = (state, error) => say(state, { status: 'failed', error })

function request(state, { op, handle, value: v }) {
  v = v || {}
  const drawn = state.children.has(STROKES)
  const paper = drawn ? [] : [create(STROKES, STROKES)]
  const withPaper = drawn ? state : { ...state, children: new Set([...state.children, STROKES]) }

  if (op === 'stroke')
    return gather(withPaper, [...paper, call(STROKES, 'add', v)], r => ({ status: 'committed', revision: r[STROKES].revision }))

  if (op === 'answered') {
    const { conversation, id, width, height } = state.asked.get(v.start)
    const text = v.result.status === 'ok' ? v.result.text : `No answer: ${v.result.error || v.result.status}`
    const note = { id: id + ANSWER, text, width, height, near: id, x: 0, y: height + 16 }
    return gather(state, [call(conversation, 'add', note)], r => r[conversation])
  }

  const { conversation, ...rest } = v
  if (typeof conversation !== 'string' || conversation === STROKES) return fail(state, 'unusable conversation name')
  const open = state.children.has(conversation)
  if (op === 'open') {
    if (open) return say(state, { status: 'opened' })
    return gather({ ...state, children: new Set([...state.children, conversation]) },
      [create(conversation, 'notes')], () => ({ status: 'opened' }))
  }
  if (!open) return fail(state, `no conversation ${conversation}`)

  const { id, text, width, height } = rest
  if ((op === 'note' || op === 'ask') && String(id).endsWith(ANSWER)) return fail(state, `ids ending in ${ANSWER} are for answers`)
  switch (op) {
    case 'note': return gather(state, [call(conversation, 'add', rest)], r => r[conversation])
    case 'move':
    case 'pin': return gather(state, [call(conversation, op, rest)], r => r[conversation])
    case 'strike':
      return gather(withPaper, [...paper, call(STROKES, 'add', rest.mark), call(conversation, 'pin', { id, pinned: true })],
        r => ({ status: 'committed', revision: r[STROKES].revision }))
    case 'ask': {
      const question = { conversation, id, width, height }
      return gather({ ...withPaper, asked: new Map(state.asked).set(handle, question) }, [
        ...paper,
        call(conversation, 'add', rest),
        call('self', 'persist', { change: question }),
        { start: { target: 'think', op: 'ask', args: { text }, view: [STROKES, conversation] }, then: 'answered' },
      ], () => ({ status: 'asked' }))
    }
  }
}

function step(state, event) {
  switch (event.kind) {
    case 'restore':
      return {
        state: { children: new Set(event.children.map(c => c.name)), asked: new Map(event.changes.map(c => [c.handle, c.value])) },
        effects: [],
      }
    case 'request': return request(state, event)
    case 'result': return result(state, event)
  }
}

module.exports = { initial: () => ({}), step }
