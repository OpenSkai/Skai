// `node --test <this directory>` resolves to this file.
if (!process.env.SKAI_BIN || !process.env.SKAI_PROGRAMS) {
  throw Error('Set SKAI_BIN=/path/to/skai and SKAI_PROGRAMS=/path/to/programs')
}
for (const name of ['wire', 'tree', 'access', 'views', 'starts', 'pencils', 'notes', 'upgrade', 'retries', 'saved', 'crash', 'damage', 'copies', 'cost', 'ambiguous']) {
  require(`./${name}.test.js`)
}
