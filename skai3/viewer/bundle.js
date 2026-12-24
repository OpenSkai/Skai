// node viewer/bundle.js LOGDIR…   writes logs.js, which holds each *.log file as it is, sorted by name.
// logs.js exists because a page opened from disk may not read other files.
'use strict';
const fs = require('node:fs'), path = require('node:path');

function bundle(dirs, casesFile) {
  const cases = fs.existsSync(casesFile) ? JSON.parse(fs.readFileSync(casesFile, 'utf8')) : {};
  const logs = [], seen = new Map();
  for (const dir of dirs) {
    for (const file of fs.readdirSync(dir).filter(f => f.endsWith('.log'))) {
      const full = path.join(dir, file), name = file.slice(0, -4);
      if (seen.has(name)) throw new Error(`two logs are named ${name}: ${seen.get(name)} and ${full}`);
      seen.set(name, full);
      const bytes = fs.readFileSync(full), text = new TextDecoder('utf-8', { ignoreBOM: true }).decode(bytes);
      const log = { name, bytes: bytes.length, text };
      if (typeof cases[name] === 'string') log.about = cases[name];
      // Text cannot hold bytes that are not UTF-8. The page says so; the checksum fails too.
      if (!Buffer.from(text, 'utf8').equals(bytes)) log.notUtf8 = true;
      logs.push(log);
    }
  }
  return logs.sort((a, b) => a.name < b.name ? -1 : a.name > b.name ? 1 : 0);
}

const script = logs => '// Written by bundle.js. Do not edit.\nglobalThis.SkaiLogs = [\n'
  + logs.map(l => JSON.stringify(l).replace(/[\u2028\u2029]/g, c => '\\u' + c.charCodeAt(0).toString(16)) + ',\n').join('') + '];\n';

module.exports = { bundle, script };

if (require.main === module) {
  const dirs = process.argv.slice(2);
  if (!dirs.length) { console.error('usage: node bundle.js LOGDIR…'); process.exit(2); }
  const logs = bundle(dirs, path.join(__dirname, 'cases.json'));
  const out = path.join(__dirname, 'logs.js');
  fs.writeFileSync(out, script(logs));
  console.log(`${logs.length} logs, ${logs.reduce((n, l) => n + l.bytes, 0)} bytes → ${out}`);
  if (!logs.length) process.exitCode = 1;
}
