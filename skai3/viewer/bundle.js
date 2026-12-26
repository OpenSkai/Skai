// node viewer/bundle.js FILE.log…   writes logs.js, which holds each file as it is, in the order given.
// logs.js exists because a page opened from disk may not read other files. It is for a few small logs that show
// different things: the page opens any other from a file.
'use strict';
const fs = require('node:fs'), path = require('node:path');

const LIMIT = 2e6; // bytes of logs together

function bundle(files, cases) {
  const logs = [], seen = new Map();
  for (const file of files) {
    const name = path.basename(file, '.log');
    if (seen.has(name)) throw new Error(`two logs are named ${name}: ${seen.get(name)} and ${file}`);
    seen.set(name, file);
    const bytes = fs.readFileSync(file), text = new TextDecoder('utf-8', { ignoreBOM: true }).decode(bytes);
    const log = { name, bytes: bytes.length, text };
    if (typeof cases[name] === 'string') log.about = cases[name];
    // Text cannot hold bytes that are not UTF-8. The page says so; the checksum fails too.
    if (!Buffer.from(text, 'utf8').equals(bytes)) log.notUtf8 = true;
    logs.push(log);
  }
  const total = logs.reduce((n, l) => n + l.bytes, 0);
  if (total > LIMIT) throw new Error(`${total} bytes of logs are more than ${LIMIT}`);
  return logs;
}

const script = logs => '// Written by bundle.js. Do not edit.\nglobalThis.SkaiLogs = [\n'
  + logs.map(l => JSON.stringify(l).replace(/[\u2028\u2029]/g, c => '\\u' + c.charCodeAt(0).toString(16)) + ',\n').join('') + '];\n';

module.exports = { bundle, script, LIMIT };

if (require.main === module) {
  const files = process.argv.slice(2);
  if (!files.length) { console.error('usage: node bundle.js FILE.log…'); process.exit(2); }
  const logs = bundle(files, JSON.parse(fs.readFileSync(path.join(__dirname, 'cases.json'), 'utf8')));
  const out = path.join(__dirname, 'logs.js');
  fs.writeFileSync(out, script(logs));
  console.log(`${logs.length} logs, ${logs.reduce((n, l) => n + l.bytes, 0)} bytes → ${out}`);
}
