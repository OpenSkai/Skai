// Runs measure.js in every way MEASURE.md speaks of, small, and writes what went in and came out to runs.jsonl.
const { spawn, spawnSync, execFileSync } = require('child_process')
const fs = require('fs')
const path = require('path')
const { median, percentile95, stroke, nameOf } = require('./measure.js')

const here = name => path.join(__dirname, name)
const dir = fs.mkdtempSync(here('test-'))
const at = name => path.join(dir, name)
const runs = here('runs.jsonl')
fs.writeFileSync(runs, '')
const save = run => fs.appendFileSync(runs, JSON.stringify(run) + '\n')
const TRIAL = ['--canvas', '40', '--samples', '4']

fs.mkdirSync(at('proxies'))
for (const name of ['OLD', 'NEW']) {
  fs.copyFileSync(here('proxy.js'), at(`proxies/${name}`))
  fs.chmodSync(at(`proxies/${name}`), 0o755)
}

// Also by the programs' names, since a worker does not say where its log is.
const processes = () => {
  const { stdout } = spawnSync('/usr/bin/pgrep', ['-lf', `${dir}/|(^|/)(NEW|OLD)( |$)|/bin/sleep 60$`], { encoding: 'utf8', timeout: 5000 })
  return stdout.split('\n').filter(l => l && !l.includes('pgrep'))
}
const lines = file => fs.existsSync(file) ? fs.readFileSync(file, 'utf8').split('\n').filter(Boolean).map(l => JSON.parse(l)) : null

function measure(name, spec, args, { out = 'none', env = {}, reading = 'node measure.js' } = {}) {
  const before = Date.now(), processesBefore = processes()
  const { status, signal, stdout, stderr } = spawnSync(process.execPath, [here('measure.js'), ...args],
    { encoding: 'utf8', timeout: 170e3, env: { ...process.env, ...env }, maxBuffer: 1 << 28 })
  const output = {
    exit: status ?? signal, seconds: (Date.now() - before) / 1000, stdout, stderr,
    raw: lines(at(out)), logsFolder: fs.existsSync(at(out + '.logs')), processesBefore, processesLeft: processes(),
  }
  save({ case: name, function: reading, input: { args, env }, output, spec })
  console.log(`${name}: exit ${output.exit}, ${output.seconds.toFixed(0)} s`)
  return output
}
const direct = (out, ...more) => [here('OLD'), here('NEW'), at(out), ...more]
const proxied = (out, ...more) => [at('proxies/OLD'), at('proxies/NEW'), at(out), ...more]
const mode = (PROXY_MODE, more) => ({ PROXY_MODE, PROXY_OLD: here('OLD'), PROXY_NEW: here('NEW'), ...more })

// ---- everything, and the table
measure('all parts', 'The whole of it fits in parts of about a minute that can be run one after the other. Logs go to a folder that is removed at the end.',
  direct('all', ...TRIAL), { out: 'all' })
measure('table', '`node measure.js table OUT` prints a table in Markdown from the raw samples.', ['table', at('all')], { out: 'all' })

// ---- each part by itself, each log kept, and each log checked by the program that wrote it
for (const part of ['prepare', 'strokes-small', 'strokes-large', 'open-small', 'open-large', 'memory-small', 'memory-large', 'burst', 'undo', 'runaway', 'queue'])
  measure('one part after another', '`node measure.js OLD NEW OUT [part…]`, where parts can be run one after the other', direct('parts', part, ...TRIAL, '--keep'), { out: 'parts' })
for (const file of fs.readdirSync(at('parts.logs')).filter(f => f.endsWith('.log'))) {
  const log = at(`parts.logs/${file}`), version = file.includes('OLD') ? 'OLD' : 'NEW'
  const { status, stdout, stderr } = spawnSync(here(version), ['verify', log], { encoding: 'utf8', timeout: 60e3 })
  save({
    case: 'the logs of the parts, by the rules of the program that wrote them', function: `${version} verify`,
    input: { file, log: fs.readFileSync(log, 'utf8') }, output: { exit: status, stdout, stderr },
    spec: 'OLD given less or more to sync than its own rules ask for',
  })
}
measure('a part again', 'the raw samples go to a file, and it says what it did', direct('parts', 'open-small', ...TRIAL), { out: 'parts' })
measure('a part again', 'the raw samples go to a file, and it says what it did', ['table', at('parts')], { out: 'parts' })
measure('clean', 'Logs go to a folder that is removed at the end.', direct('parts', 'clean', ...TRIAL), { out: 'parts' })

// ---- what the two were given
{
  const record = at('record')
  measure('the same trace', 'The same trace for both', proxied('trace', 'prepare', 'strokes-small', 'clean', ...TRIAL),
    { out: 'trace', env: mode('BOTH record', { PROXY_RECORD: record }) })
  const processesOf = version => {
    const byPid = new Map()
    for (const { version: v, pid, line } of lines(record)) if (v === version) {
      if (!byPid.has(pid)) byPid.set(pid, [])
      byPid.get(pid).push(JSON.parse(line))
    }
    return [...byPid.values()].map(all => all.filter(r => r.op === 'act').map(r => JSON.stringify(r.made))).filter(a => a.length)
  }
  const old = processesOf('OLD'), fresh = processesOf('NEW')
  const strokesOnly = list => list.map(acts => acts.join('\n'))
  save({
    case: 'the same trace', function: 'acts sent to each start of each program', input: { record: lines(record) },
    output: {
      old: old.map(a => a.length), new: fresh.map(a => a.length),
      startsOfNewWithoutEqualInOld: strokesOnly(fresh).filter(a => !strokesOnly(old).includes(a)).length,
      startsOfOldWithoutEqualInNew: strokesOnly(old).filter(a => !strokesOnly(fresh).includes(a)).length,
    },
    spec: 'The points are the same bytes for both.',
  })
}

// ---- answers that are not what they should be
for (const wrong of ['OLD error', 'NEW error', 'OLD lost', 'NEW lost', 'OLD failed', 'NEW failed', 'OLD canvas', 'NEW canvas', 'OLD twice', 'NEW twice',
  'OLD dies', 'NEW dies', 'OLD stderr', 'NEW stderr', 'NEW base', 'NEW place', 'NEW content']) {
  const out = `wrong-${wrong.replace(' ', '-')}`
  measure(`wrong: ${wrong}`, 'Check each answer, and stop with a message if one is not what it should be.', proxied(out, 'prepare', 'strokes-small', ...TRIAL), { out, env: mode(wrong) })
}
for (const wrong of ['OLD silent', 'NEW stays', 'OLD child', 'NEW very-late']) {
  const out = `limit-${wrong.replace(' ', '-')}`
  measure(`limit: ${wrong}`, 'Give every process a time limit that ends it and its children.', proxied(out, 'prepare', ...TRIAL), { out, env: mode(wrong) })
}

// ---- whose time is counted
for (const late of ['OLD none', 'OLD late-acts', 'NEW late-acts', 'BOTH late-stats']) {
  const out = `late-${late.replace(' ', '-')}`
  measure(`50 ms more: ${late}`, "counting the test's own time as the program's", proxied(out, 'prepare', 'strokes-small', 'clean', ...TRIAL), { out, env: mode(late) })
}

// ---- running out of time, and going on
const SLOW = ['--canvas', '600', '--samples', '4', '--seconds', '1']
for (let i = 0; i < 12; i++)
  if (!measure('prepare in rounds', 'parts can be run one after the other, each about a minute at most', direct('rounds', 'prepare', ...SLOW), { out: 'rounds' }).raw.at(-1).unfinished) break
measure('prepare in rounds', 'what fits in the time where it takes longer, with the number of samples', direct('rounds', 'open-large', '--canvas', '600', '--seconds', '2'), { out: 'rounds' })
measure('prepare in rounds', 'what fits in the time where it takes longer, with the number of samples', ['table', at('rounds')], { out: 'rounds' })
measure('another canvas', 'comparing work that is not the same', direct('rounds', 'open-large', ...TRIAL), { out: 'rounds' })
measure('prepare in rounds', 'Logs go to a folder that is removed at the end.', direct('rounds', 'clean'), { out: 'rounds' })

// ---- a command line that makes no sense
measure('no canvas yet', 'comparing work that is not the same', direct('early', 'strokes-small', ...TRIAL), { out: 'early' })
measure('no such part', 'Usage', direct('early', 'nothing'), { out: 'early' })
measure('no such option', 'Usage', direct('early', '--nothing', '3'), { out: 'early' })
fs.mkdirSync(at('mine.logs'))
fs.writeFileSync(at('mine.logs/keep'), 'this is not from measure.js')
for (const part of ['prepare', 'clean']) measure('a folder that was there', 'Logs go to a folder that is removed at the end.', direct('mine', part, ...TRIAL), { out: 'mine' })

// ---- measure.js itself is ended
async function ended(signal) {
  const out = `ended-${signal}`
  const args = direct(out, 'prepare', '--canvas', '2000')
  const child = spawn(process.execPath, [here('measure.js'), ...args], { stdio: 'ignore' })
  const exit = new Promise(done => child.on('exit', (code, by) => done(code ?? by)))
  await new Promise(done => setTimeout(done, 1500))
  const during = processes()
  child.kill(signal)
  const code = await exit
  await new Promise(done => setTimeout(done, 1000))
  save({ case: `measure.js is ended by ${signal}`, function: 'node measure.js', input: { args, signal }, output: { exit: code, during, processesLeft: processes(), raw: lines(at(out)) }, spec: 'Give every process a time limit that ends it and its children.' })
}

// ---- medians and percentiles, against slow versions
function slowMedian(values) {
  const left = [...values]
  while (left.length > 2) {
    left.splice(left.indexOf(Math.min(...left)), 1)
    left.splice(left.indexOf(Math.max(...left)), 1)
  }
  return left.length === 2 ? (left[0] + left[1]) / 2 : left[0]
}
const slowPercentile = values =>
  Math.min(...values.filter(v => values.filter(w => w <= v).length * 100 >= 95 * values.length))

function statistics(seed, steps) {
  let state = seed
  const chance = () => (state = (state * 48271) % 2147483647) / 2147483647
  const differ = []
  for (let step = 0; step < steps; step++) {
    const values = Array.from({ length: 1 + Math.floor(chance() * 240) }, () => chance() < 0.3 ? Math.floor(chance() * 5) : chance() * 100)
    const one = { median: median(values), p95: percentile95(values) }, two = { median: slowMedian(values), p95: slowPercentile(values) }
    if (one.median !== two.median || one.p95 !== two.p95) differ.push({ step, values, one, two })
  }
  save({ case: 'random samples', function: 'median and percentile95, and slow versions of them', input: { seed, steps }, output: { differ }, spec: 'Medians and 95th percentiles' })
}

function strokesAreDifferent(count) {
  const names = Array.from({ length: count }, (_, i) => nameOf(stroke(i)))
  const again = Array.from({ length: count }, (_, i) => nameOf(stroke(i)))
  save({
    case: 'the strokes', function: 'stroke', input: { count }, spec: 'ordinary strokes of 60 points each',
    output: { different: new Set(names).size, sameAgain: names.filter((n, i) => n === again[i]).length, points: [...new Set(Array.from({ length: count }, (_, i) => stroke(i).value.points.length))], first: stroke(0) },
  })
}

(async () => {
  await ended('SIGTERM')
  await ended('SIGKILL')
  statistics(7, 3000)
  strokesAreDifferent(2000)
  fs.rmSync(dir, { recursive: true })
  console.log(`runs: ${lines(runs).length}`)
})()
