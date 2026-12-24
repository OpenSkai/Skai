// The path of a pen, measured from where it starts. `shift` tells whoever asked
// how far that is from where the path was given.
module.exports = {
  *make(state, { op, args: { path }, input }) {
    if (!Array.isArray(path) || !path.length || !path.every(p => Array.isArray(p) && p.length === 2 && p.every(Number.isFinite))) {
      return { refuse: 'a mark needs a path of [x, y] points' }
    }
    const [[x, y]] = path
    return {
      value: { path: path.map(p => [p[0] - x, p[1] - y]) },
      parts: op === 'letter' ? [] : [input],
      shift: [x, y],
    }
  },
}
