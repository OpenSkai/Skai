'use strict'
// node fake/try.js faults|readings [from] [to] [files…]   runs the suite on the stand-in with one fault, or one other reading, at a time.
// For each it goes through the files until one does not pass, and writes a line to fake/tried-2.jsonl. Ends itself before a minute is over.
const { spawnSync } = require('child_process'), fs = require('fs'), path = require('path')
const room = path.join(__dirname, '..'), t0 = Date.now()
const src = fs.readFileSync(path.join(__dirname, 'ink.js'), 'utf8')
const names = f => [...new Set([...src.matchAll(new RegExp('[^A-Za-z.]' + f + "\\('([^']+)'\\)", 'g'))].map(m => m[1]))]
const [what, from = 0, to = 1e9, ...files] = process.argv.slice(2)
const list = what === 'faults' ? names('F') : [...names('R'), names('R').join(',')]
const suite = files.length ? files : ['1-page', '2-situations', '3-wrong-if', '3b-readings', '5-orders-others', '9-random']
for (let i = +from; i < Math.min(list.length, +to); i++) {
  if (Date.now() - t0 > 40000) { console.log('next: ' + i); break }
  const line = { [what]: list[i], stopped: null }
  for (const f of suite) {
    const r = spawnSync(process.execPath, ['--test', '--test-reporter=tap', 'ink/' + f + '.test.js'], { cwd: room, env: { ...process.env, SKAI_INK: path.join(__dirname, 'ink.js'), [what === 'faults' ? 'SKAI_FAULT' : 'SKAI_READING']: list[i] }, encoding: 'utf8', timeout: 50000, maxBuffer: 1 << 28 })
    if (r.status !== 0) {
      const bad = [...r.stdout.matchAll(/^not ok \d+ - (.*)$/gm)].map(m => m[1])
      Object.assign(line, { stopped: f, status: r.status, notPassed: bad.length, first: bad[0], why: ((/error: \|-?\n([\s\S]*?)\n {2}\w+:/.exec(r.stdout) || [])[1] || '').trim().split('\n')[0] })
      break
    }
  }
  fs.appendFileSync(path.join(__dirname, 'tried-2.jsonl'), JSON.stringify(line) + '\n')
  console.log(i + '/' + list.length, line.stopped ? line.stopped + ' ' + line.notPassed + ' | ' + line.first + ' | ' + line.why.slice(0, 110) : 'ALL PASS', '<-', list[i])
}
