// The path of a pen, measured from where it starts. Where that is belongs to
// whoever places the mark.
module.exports = {
  *make(state, { op, args: { path }, input }) {
    if (!Array.isArray(path) || !path.length || !path.every(p => Array.isArray(p) && p.length === 2 && p.every(Number.isFinite))) {
      return { refuse: 'a mark needs a path of [x, y] points' }
    }
    if (path[0].some(n => n !== 0)) return { refuse: 'a path starts at [0, 0]' }
    return { value: { path }, parts: op === 'letter' ? [] : [input] }
  },
}
