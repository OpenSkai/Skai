#!/usr/bin/env node
// Stands between measure.js and a real program, for test.js. The program is the environment's PROXY_OLD or PROXY_NEW,
// by this file's name, and PROXY_MODE says what goes wrong: "OLD error", "NEW base"…
const { spawn } = require('child_process')
const fs = require('fs')
const version = require('path').basename(process.argv[1])
const [who, mode] = process.env.PROXY_MODE.split(' ')
const is = name => (who === version || who === 'BOTH') && mode === name
const program = spawn(process.env[`PROXY_${version}`], process.argv.slice(2), { stdio: ['pipe', 'pipe', 'inherit'] })

let acts = 0
const lines = (stream, each) => {
  let rest = ''
  stream.setEncoding('utf8').on('data', text => {
    const all = (rest + text).split('\n')
    rest = all.pop()
    all.forEach(each)
  })
}
lines(process.stdin, line => {
  if (is('record')) fs.appendFileSync(process.env.PROXY_RECORD, JSON.stringify({ version, pid: process.pid, line }) + '\n')
  program.stdin.write(line + '\n')
})
process.stdin.on('end', () => program.stdin.end())

lines(program.stdout, line => {
  const answer = JSON.parse(line)
  const isAct = 'act' in answer, isView = 'base' in answer && answer.base !== null
  let wait = 0
  if (isAct && ++acts === 3) {
    if (is('error')) line = JSON.stringify({ id: answer.id, error: 'made up by the proxy' })
    if (is('lost')) line = JSON.stringify({ ...answer, done: { lost: 'made up by the proxy' } })
    if (is('failed')) line = JSON.stringify({ id: answer.id, act: answer.act, failed: 'made up by the proxy' })
    if (is('silent')) return
    if (is('dies')) process.kill(program.pid, 'SIGKILL')
    if (is('twice')) line += '\n' + line
    if (is('stderr')) console.error('made up by the proxy')
  }
  if (isView && acts === 3) {
    if (is('base')) line = JSON.stringify({ ...answer, base: answer.base - 1 })
    if (is('place')) line = JSON.stringify({ ...answer, places: [] })
    if (is('content')) line = line.replace('"size":2.5', '"size":2.4')
  }
  if ('places' in answer && answer.base == null && is('canvas')) line = JSON.stringify({ ...answer, places: answer.places.slice(1) })
  if (is('late-acts') && (isAct || isView)) wait = 50      // the view too, so that the order stays
  if (is('late-stats') && 'syncs' in answer) wait = 50
  if (is('very-late')) wait = 14000
  if (wait) setTimeout(() => process.stdout.write(line + '\n'), wait)
  else process.stdout.write(line + '\n')
})
if (is('child')) spawn('/bin/sleep', ['60'], { stdio: 'ignore' }).unref()
program.on('close', code => {
  if (is('stays')) setInterval(() => {}, 1000)
  else setTimeout(() => process.exit(code ?? 1), mode.startsWith('late') ? 100 : 0)
})
