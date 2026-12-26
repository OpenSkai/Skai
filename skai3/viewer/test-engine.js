// TEST ONLY. Asks the engine's own program what it finds in a log, for comparing with what the page works out.
// Every run of it has a time limit that ends it, and a log is copied before it is opened.
'use strict';
const { spawnSync } = require('node:child_process');
const fs = require('node:fs'), os = require('node:os'), path = require('node:path');
const L = require('./log.js'), G = require('./graph.js');

const ENGINE = process.env.SKAI3 || path.join(__dirname, '../skai3'), LOGS = process.env.SKAI3_LOGS || path.join(__dirname, '../logs');
const run = (args, input = '') => {
  const r = spawnSync(ENGINE, args, { input, encoding: 'utf8', timeout: 20000, killSignal: 'SIGKILL', maxBuffer: 1 << 28 });
  if (r.error) throw r.error;
  return { status: r.status, lines: r.stdout.split('\n').filter(Boolean).map(l => JSON.parse(l)), stderr: r.stderr };
};
const verify = file => run(['verify', file]);

// What `index` prints, beside the page's own index. → { asked, differ }
function compareIndex(file) {
  const log = L.parse(fs.readFileSync(file, 'utf8')), graph = G.derive(log), engine = run(['index', file]).lines;
  const flat = list => list.map(e => JSON.stringify([e.f, e.x, e.observed.map(o => [o.n, o.z])])).sort(), a = flat(graph.index), b = flat(engine);
  const open = [log.crossings.filter(c => c.z === null).map(c => c.n), verify(file).lines.at(-1).open];
  return { asked: b.length + 1, differ: [...a.filter(x => !b.includes(x)).map(page => ({ page })), ...b.filter(x => !a.includes(x)).map(engine => ({ engine })),
    ...(JSON.stringify(open[0]) === JSON.stringify(open[1]) ? [] : [{ page: open[0], engine: open[1] }])] };
}

// The places that a full look of the engine has, for each state of each core (at most `most`, the last ones), beside the paper of the page.
function comparePaper(file, most = 1000) {
  const log = L.parse(fs.readFileSync(file, 'utf8')), graph = G.derive(log), dir = fs.mkdtempSync(path.join(os.tmpdir(), 'viewer-'));
  try {
    const copy = path.join(dir, 'copy.log'), asked = [];
    fs.copyFileSync(file, copy);
    // Opening writes a boot, and `open` the crossing after it, whose number names the session.
    const session = 's' + (log.lastN + 2), say = [{ id: 'o', op: 'open', by: 'test' }];
    for (const [core, lines] of graph.history.cores) for (const l of lines.slice(-most)) {
      say.push({ id: 'l' + asked.length, op: 'look', session, core, state: l.state });
      asked.push({ core, index: l.index, state: l.state });
    }
    const said = new Map(run(['-log', copy], say.map(r => JSON.stringify(r) + '\n').join('')).lines.map(a => [a.id, a])), differ = [];
    asked.forEach((q, i) => {
      const engine = said.get('l' + i), page = G.paper(graph, q.core, q.index).places.map(p => [p.place, p.handle, p.rank]);
      if (!engine || JSON.stringify(engine.places) !== JSON.stringify(page)) differ.push({ ...q, page, engine: engine ? engine.places ?? engine : null });
    });
    return { asked: asked.length, differ };
  } finally { fs.rmSync(dir, { recursive: true }); }
}

module.exports = { ENGINE, LOGS, verify, compareIndex, comparePaper };
