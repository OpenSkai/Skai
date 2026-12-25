// node viewer/cases.js   writes cases.json: what each log is, from the titles of the checks that made it.
// A log has the name of its check. about.json has those that no check made. Run bundle.js after it.
'use strict';
const fs = require('node:fs'), path = require('node:path');

const titles = text => [...text.matchAll(/^ *check\('((?:[^'\\]|\\.)+)', '((?:[^'\\]|\\.)+)'/gm)].map(m => m.slice(1).map(s => s.replace(/\\(.)/g, '$1')));

function cases(about, dir) {
  const out = new Map(Object.entries(about)), from = new Map([...out.keys()].map(name => [name, 'about.json']));
  for (const file of fs.readdirSync(dir).filter(f => f.endsWith('.test.js')).sort()) {
    for (const [name, title] of titles(fs.readFileSync(path.join(dir, file), 'utf8'))) {
      if (out.has(name)) throw new Error(`${name} is described twice: in ${from.get(name)} and in ${file}`);
      out.set(name, title);
      from.set(name, file);
    }
  }
  return Object.fromEntries(out);
}

module.exports = { titles, cases };

if (require.main === module) {
  const here = f => path.join(__dirname, f);
  const all = cases(JSON.parse(fs.readFileSync(here('about.json'), 'utf8')), here('../acceptance'));
  fs.writeFileSync(here('cases.json'), JSON.stringify(all, null, 2) + '\n');
  console.log(`${Object.keys(all).length} logs described`);
}
