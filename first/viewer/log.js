// No interpreter here. Retain only validated, complete batches and their edges.
async function readLog(text) {
  const rows = [], batches = [], forward = new Map()
  const lines = text.split('\n')
  const tail = lines.pop()
  let prev = ''
  for (const line of lines) {
    try {
      const batch = JSON.parse(line)
      // Keep original number tokens for equality. JS Numbers alone collapse
      // 1 and 1.0, and integers larger than the safe range.
      const exact = JSON.rawJSON && JSON.parse(line, (_, v, ctx) =>
        typeof v === 'number' ? JSON.rawJSON(ctx.source) : v)
      const body = line.slice(0, line.lastIndexOf(',"sha256":')) + '}'
      const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(body))
      const digest = Array.from(new Uint8Array(hash), b => b.toString(16).padStart(2,'0')).join('')
      if (batch.seq !== batches.length + 1 || batch.prev !== prev || digest !== batch.sha256)
        throw Error('Broken sequence or checksum')
      if (!batch.request || !batch.reply || !batch.crossings.length) throw Error('Empty batch')
      batch.crossings.forEach((c,i) => {
        if (c.n !== rows.length+i+1 || !c.fn || !c.input ||
            [...(c.deps||[]), ...(c.of ? [c.of] : [])].some(n => !Number.isInteger(n) || n < 1 || n >= c.n))
          throw Error('Missing occurrence or dependency')
      })
      prev = digest
      batches.push({batch,line})
      for (const [i,c] of batch.crossings.entries()) {
        const raw = exact?.crossings[i]
        const key = raw && JSON.stringify([raw.fn,raw.input])
        rows.push({c,batch,line,key,raw})
        for (const n of parents(c)) {
          if (!forward.has(n)) forward.set(n,[])
          forward.get(n).push(c.n)
        }
      }
    } catch (error) {
      return {rows,batches,forward,warning:'Stopped at line '+(batches.length+1)+' · '+error.message}
    }
  }
  return {rows,batches,forward,warning:tail ? 'Incomplete last line excluded' : ''}
}
function parents(c) { return new Set([...(c.deps||[]), ...(c.of ? [c.of] : [])]) }
if (typeof module !== 'undefined') module.exports = {readLog}
