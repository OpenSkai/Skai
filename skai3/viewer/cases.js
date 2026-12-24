// node viewer/cases.js   writes cases.json: what each log is, from the titles of the tests that made it.
'use strict'
const fs = require('node:fs'), path = require('node:path'), here = f => path.join(__dirname, f)
const cases = JSON.parse(fs.readFileSync(here('about.json'), 'utf8')), dir = here('../acceptance')
for (const f of fs.readdirSync(dir).filter(f => f.endsWith('.test.js')))
  for (const [, name, title] of fs.readFileSync(path.join(dir, f), 'utf8').matchAll(/^ *check\('([^']+)', '((?:[^'\\]|\\.)+)'/gm))
    cases['accept-' + name] ??= title.replace(/\\(.)/g, '$1')
fs.writeFileSync(here('cases.json'), JSON.stringify(cases, null, 2) + '\n')
