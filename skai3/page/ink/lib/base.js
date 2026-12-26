'use strict'
const crypto = require('crypto')
// A difference between ink.js and the second version of the rules, or a line the supervisor could not accept.
class Differs extends Error {
  constructor(rule, expected, got) {
    super(rule + '\n  expected ' + show(expected) + '\n  got      ' + show(got))
    this.rule = rule; this.expected = expected; this.got = got
  }
}
const show = v => { const s = JSON.stringify(v); return s === undefined ? 'undefined' : s.length > 1500 ? s.slice(0, 1500) + '…' : s }
function canon(v) {
  if (Array.isArray(v)) return '[' + v.map(canon).join(',') + ']'
  if (v && typeof v === 'object') return '{' + Object.keys(v).sort().map(k => JSON.stringify(k) + ':' + canon(v[k])).join(',') + '}'
  return JSON.stringify(Object.is(v, -0) ? 0 : v)
}
const nameOf = h => 'h/' + crypto.createHash('sha256').update(canon({ value: h.value, parts: h.parts || [] })).digest('hex')
function same(a, b) {
  if (a === b) return true
  if (!a || !b || typeof a !== 'object' || typeof b !== 'object' || Array.isArray(a) !== Array.isArray(b)) return false
  if (Array.isArray(a)) { if (a.length !== b.length) return false; for (let i = 0; i < a.length; i++) if (!same(a[i], b[i])) return false; return true }
  const k = Object.keys(a)
  if (k.length !== Object.keys(b).length) return false
  for (const x of k) if (!Object.prototype.hasOwnProperty.call(b, x) || !same(a[x], b[x])) return false
  return true
}
const clone = v => v === undefined ? undefined : JSON.parse(JSON.stringify(v))
function random(seed) {
  let a = seed >>> 0
  const r = () => { a = a + 0x6D2B79F5 | 0; let t = Math.imul(a ^ a >>> 15, 1 | a); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296 }
  r.int = n => Math.floor(r() * n)
  r.of = l => l[r.int(l.length)]
  return r
}
module.exports = { Differs, canon, nameOf, same, clone, random, show, LIMIT: 4 * 1024 * 1024 }
