const reply = (state, value, flush) => ({ state, effects: [{ reply: value, flush }] })

function step(state, event) {
  switch (event.kind) {
    case 'restore':
      return { state: { total: event.changes.reduce((sum, c) => sum + c.value.by, 0) }, effects: [] }
    case 'request': {
      if (event.op === 'save') return reply(state, { status: 'flushed', total: state.total }, true)
      const by = event.value && event.value.by
      if (!Number.isSafeInteger(by) || !Number.isSafeInteger(state.total + by))
        return reply(state, { status: 'failed', error: 'by must be an integer' })
      return {
        state: { total: state.total + by },
        effects: [{ call: { target: 'self', op: 'persist', args: { change: { by } } }, ref: 'add' }],
      }
    }
    case 'result':
      return reply(state, { status: 'accepted', revision: event.value.revision, total: state.total })
  }
}

module.exports = { initial: () => ({ total: 0 }), step }
