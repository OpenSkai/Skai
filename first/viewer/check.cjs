// Compare the offline reader against independent line-by-line decoding.
const {readLog}=require('./log.js')
const fs=require('node:fs')
const assert=require('node:assert/strict')
async function check(){
  let count=0, logs=0
  for(const name of fs.readdirSync('logs').filter(n=>n.endsWith('.jsonl'))){
    const text=fs.readFileSync('logs/'+name,'utf8')
    const log=await readLog(text)
    if(name==='corrupt.jsonl'){
      assert(log.warning)
      assert.equal(log.rows.length,0)
      continue
    }
    assert.equal(log.warning,'',name)
    const facts=text.trimEnd().split('\n').flatMap(line=>JSON.parse(line).crossings)
    assert.deepEqual(log.rows.map(r=>r.c),facts)
    assert.deepEqual((await readLog(text)).rows,log.rows)
    for(const c of facts){
      const next=facts.filter(x=>x.of===c.n || x.deps?.includes(c.n)).map(x=>x.n)
      assert.deepEqual(log.forward.get(c.n)||[],next)
    }
    const lines=text.split('\n')
    if(lines.length>2){
      const missing=await readLog(lines.slice(1).join('\n'))
      assert(missing.warning)
      assert.equal(missing.rows.length,0)
    }
    const torn=await readLog(text.slice(0,-2))
    assert(torn.warning)
    assert.equal(torn.batches.length,lines.length-2)
    if(name==='uncertain.jsonl') assert(!log.rows.at(-1).c.output)
    if(name==='TestNumericIdentity.jsonl')
      assert.equal(new Set(log.rows.filter(r=>r.c.fn.value==='core/echo').map(r=>r.key)).size,4)
    if(name==='origins.jsonl') assert.equal(log.rows[0].key,log.rows[3].key)
    count+=facts.length
    logs++
  }
  assert(logs>=20)
  console.log(logs,'valid logs,',count,'recorded entries, corruption and missing records checked')
}
check()
