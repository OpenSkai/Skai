// `node --test <this directory>` resolves to this file.
if (!process.env.SKAI_BIN || !process.env.SKAI_APPS) throw Error('Set SKAI_BIN=/path/to/skai and SKAI_APPS=/path/to/apps')
for (const name of ['situations', 'record', 'canvas', 'random', 'things', 'cores', 'wire', 'durable', 'crash', 'size', 'notes']) require(`./${name}.test.js`)
