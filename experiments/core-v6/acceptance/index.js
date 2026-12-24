// `node --test <this directory>` resolves to this file.
if (!process.env.SKAI_BIN || !process.env.SKAI_APPS) throw Error('Set SKAI_BIN=/path/to/skai and SKAI_APPS=/path/to/apps')
for (const name of ['things', 'canvas', 'holders', 'cores', 'wire', 'durable', 'crash', 'notes']) require(`./${name}.test.js`)
