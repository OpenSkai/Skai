const colors = new Set(['#354152', '#2159b3', '#118375', '#da8020', '#ca4244', '#864ca5'])
const isMark = v => v && colors.has(v.color) && Number.isFinite(v.size) && v.size > 0 &&
  Array.isArray(v.points) && v.points.length >= 2 &&
  v.points.every(p => Array.isArray(p) && p.length === 2 && p.every(Number.isFinite))

// Nothing here depends on earlier marks, so there is no state to keep.
function step(state, event) {
  if (event.kind === 'restore') return { state, effects: [] }
  if (event.kind === 'result') return { state, effects: [{ reply: { status: 'ok', revision: event.value.revision } }] }
  if (!isMark(event.value)) return { state, effects: [{ reply: { status: 'failed', error: 'invalid stroke' } }] }
  return { state, effects: [{ call: { target: 'self', op: 'persist', args: { change: event.value } }, ref: 'mark' }] }
}

module.exports = { initial: () => null, step }
