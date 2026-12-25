'use strict'
// A Studio that does what a check tells it. It speaks to the supervisor on descriptors 3 and 4,
// and passes every line on to the check that started all this, by a port of this machine.
//   node studio.js PORT '{"pong": answer pings itself, "stay": stay when descriptor 3 ends, "exit": code to end with at once, "after": ms}'
const net = require('node:net')
const o = { pong: true, stay: false, ...JSON.parse(process.argv[3] ?? '{}') }
if ('exit' in o && !o.after) process.exit(o.exit)
const input = new net.Socket({ fd: 3, readable: true, writable: false }), output = new net.Socket({ fd: 4, readable: false, writable: true })
const up = net.connect(+process.argv[2], '127.0.0.1'), tell = m => { try { up.write(JSON.stringify(m) + '\n') } catch {} }
const say = text => { if (!output.destroyed && output.writable) output.write(text + '\n') }
const leave = code => { const go = () => process.exit(code); setTimeout(go, 400); output.destroyed ? go() : output.end(go) }
for (const s of [input, output, up]) s.on('error', e => s !== up && tell({ error: e.message }))
up.on('close', () => process.exit(0))
tell({ hello: { pid: process.pid, argv: process.argv, env: process.env, cwd: process.cwd() } })
if (o.after) setTimeout(() => leave(o.exit), o.after)

let rest = ''
input.setEncoding('utf8').on('data', d => {
  const l = (rest + d).split('\n'); rest = l.pop()
  for (const x of l) { tell({ got: x }); if (o.pong && x.length < 100 && x.includes('"ping"')) say(JSON.stringify({ op: 'pong', ping: JSON.parse(x).ping })) }
})
input.on('end', () => { tell({ ended: true }); if (!o.stay) leave(0) })

let more = ''
// A Studio that hung up is not ended by a polite signal: only a kill ends it.
const deaf = () => process.on('SIGTERM', () => {})
const orders = {
  write: say, pong: v => { o.pong = v }, stay: v => { o.stay = v }, pause: v => v ? input.pause() : input.resume(),
  hangup: () => { deaf(); o.stay = true; input.destroy(); output.destroy(); tell({ hungup: true }) }, exit: leave, bulk: ({ lines, bytes }) => { for (let i = 0; i < lines; i++) say(JSON.stringify({ id: 'bulk' + i, op: 'nothing', pad: 'x'.repeat(bytes) })) }, left: () => tell({ left: output.writableLength }), signal: s => process.kill(process.pid, s)
}
up.setEncoding('utf8').on('data', d => { const l = (more + d).split('\n'); more = l.pop(); for (const x of l) { const m = JSON.parse(x); for (const k in m) orders[k](m[k]) } })
