#!/usr/bin/env node
// Checks what workers hand back, without judging it.
//   runs.cjs check runs.jsonl [SPEC.md]     every line has the right form, every quote is in the spec
//   runs.cjs compare one.jsonl two.jsonl    the same work done twice: which lines differ
//   runs.cjs show runs.jsonl <case>         one case, in order
const { readFileSync } = require('node:fs')
const [, , op, one, two] = process.argv
const read = f => readFileSync(f, 'utf8').split('\n').filter(Boolean)
const flat = s => s.replace(/\s+/g, ' ').trim()
const short = v => { const s = JSON.stringify(v) ?? 'nothing'; return s.length > 300 ? `${s.slice(0, 300)}… (${s.length} characters)` : s }
if (op === 'check' && one) {
  const spec = two && flat(readFileSync(two, 'utf8')), cases = new Set()
  let bad = 0
  read(one).forEach((line, i) => {
    let r, why
    try { r = JSON.parse(line) } catch { why = 'is not JSON' }
    if (!why && (r === null || typeof r !== 'object')) why = 'is not an object'
    if (!why) why = ['case', 'function', 'input', 'output'].filter(k => !(k in r)).map(k => `has no ${k}`).join(', ')
    if (!why && spec && r.spec && !spec.includes(flat(r.spec))) why = `quotes what the spec does not say: ${r.spec}`
    if (why) { bad++; console.log(`line ${i + 1} ${why}`) } else cases.add(r.case)
  })
  console.log(`${read(one).length} runs, ${cases.size} cases, ${bad} bad lines`)
  process.exitCode = bad ? 1 : 0
} else if (op === 'compare' && two) {
  const a = read(one), b = read(two), differ = new Map()
  for (let i = 0; i < Math.max(a.length, b.length); i++) if (a[i] !== b[i]) {
    const name = JSON.parse(a[i] ?? b[i]).case
    differ.set(name, [...differ.get(name) ?? [], i + 1])
  }
  console.log(`${a.length} and ${b.length} runs, ${[...differ.values()].flat().length} differ`)
  for (const [name, lines] of differ) console.log(`  ${name}: lines ${lines.slice(0, 10).join(', ')}${lines.length > 10 ? ' …' : ''}`)
  process.exitCode = differ.size ? 1 : 0
} else if (op === 'show' && two) {
  for (const r of read(one).map(l => JSON.parse(l)).filter(r => r.case === two)) console.log(`${r.function}\n  in   ${short(r.input)}\n  out  ${short(r.output)}`)
} else { console.error('usage: runs.cjs check|compare|show …'); process.exitCode = 2 }
