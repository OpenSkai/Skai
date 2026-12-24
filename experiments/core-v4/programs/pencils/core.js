const colors = new Set(['#354152', '#2159b3', '#118375', '#da8020', '#ca4244', '#864ca5'])
const isMark = v => v && colors.has(v.color) && Number.isFinite(v.size) && v.size > 0 &&
  Array.isArray(v.points) && v.points.length >= 2 &&
  v.points.every(p => Array.isArray(p) && p.length === 2 && p.every(Number.isFinite))

const initial = () => ({ revision: 0, marks: [], pending: null })
const reply = (state, value) => ({ state: { ...state, pending: null }, effects: [{ reply: value }] })

function step(state, event) {
  switch (event.kind) {
    case 'restore':
      return { state: { revision: event.revision, marks: event.changes, pending: null }, effects: [] }
    case 'request': {
      const { handle, value } = event
      if (!isMark(value)) return reply(state, { status: 'failed', error: 'invalid stroke' })
      return {
        state: { ...state, pending: { handle, value } },
        effects: [{ call: { target: 'storage', op: 'persist', args: { base: state.revision, change: value } }, ref: 'persist' }],
      }
    }
    case 'result': {
      const { ref, value } = event
      if (ref === 'flush') return reply(state, { status: 'committed', revision: state.revision })
      if (value.status !== 'accepted') return reply(state, value)
      return {
        state: { revision: value.revision, marks: [...state.marks, state.pending], pending: null },
        effects: [{ call: { op: 'flush' }, ref: 'flush' }],
      }
    }
  }
}

module.exports = { initial, step }
