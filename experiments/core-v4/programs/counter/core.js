const initial = () => ({ revision: 0, total: 0, adding: 0 })
const reply = (state, value) => ({ state, effects: [{ reply: value }] })

function step(state, event) {
  switch (event.kind) {
    case 'restore':
      return {
        state: { revision: event.revision, total: event.changes.reduce((sum, c) => sum + c.value.by, 0), adding: 0 },
        effects: [],
      }
    case 'request': {
      if (event.op === 'save') return { state, effects: [{ call: { op: 'flush' }, ref: 'flush' }] }
      const by = event.value && event.value.by
      if (!Number.isSafeInteger(by) || !Number.isSafeInteger(state.total + by))
        return reply(state, { status: 'failed', error: 'by must be an integer' })
      return {
        state: { ...state, adding: by },
        effects: [{ call: { target: 'storage', op: 'persist', args: { base: state.revision, change: { by } } }, ref: 'persist' }],
      }
    }
    case 'result': {
      const { ref, value } = event
      if (ref === 'flush') return reply(state, { status: 'flushed', total: state.total })
      if (value.status !== 'accepted') return reply(state, value)
      const next = { revision: value.revision, total: state.total + state.adding, adding: 0 }
      return reply(next, { status: 'accepted', revision: next.revision, total: next.total })
    }
  }
}

module.exports = { initial, step }
