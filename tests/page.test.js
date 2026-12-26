'use strict'
// node tests/page.test.js [seeds [steps]]
// What the page says in its corner, and what it tells Studio that waits to quit. The page is
// loaded in Node, without a window, and the supervisor is the fake one. Both are compared
// after each step with what follows from the messages alone. Appends to runs.jsonl.
require('../scripts/limit.js')(60)
const fs=require('fs'), path=require('path'), page=require('./page.js')
const {Log,Connection}=require('./fake-skai3.js')
const [seeds=40,steps=250]=process.argv.slice(2).map(Number)
const write=line=>fs.appendFileSync(path.join(__dirname,'../runs.jsonl'),JSON.stringify(line)+'\n')
const spec='"Saved" is shown only when every request has its answer and none was put aside since the page was loaded. If some were, the page says for as long as it is open how many were not saved and are kept for the next start.'
let failed=0
function check(what,got,wanted){
  if(JSON.stringify(got)===JSON.stringify(wanted))return
  failed++
  console.error('FAILED',what,'got',JSON.stringify(got),'wanted',JSON.stringify(wanted))
}

// Studio around one page: it keeps what is not dropped, and passes lines when a test says so.
class Studio{
  constructor(log,name,file=[]){
    Object.assign(this,{log,name,kept:new Map(),toLog:[],toPage:[],unresolved:new Set(),wasSaving:false,mayQuit:true,ended:false,differences:[],step:0})
    this.run=page(path.join(__dirname,'../studio/Pencils'),effects=>this.take(effects))
    this.connection=new Connection(log,line=>this.toPage.push(JSON.stringify(line)))
    this.connection.greet('human')
    this.hear()
    this.do(`recoverInk(${JSON.stringify(file.length?JSON.stringify({requests:file}):'')})`)
  }
  take(effects){
    for(const {send,keep,entry,drop,saved,ended} of effects){
      if(send)this.toLog.push(JSON.parse(send))
      if(keep)this.kept.set(keep,JSON.parse(entry))
      if(drop)this.kept.delete(drop)
      if(saved)this.mayQuit=saved==='yes'
      if(ended)this.ended=true
    }
  }
  do(source){
    this.step++
    this.run(source)
    const output={says:this.run('inkStatus.textContent'),mayQuit:this.mayQuit,kept:this.kept.size,aside:this.run('inkRules.aside()')}
    const wanted=this.follows()
    if(JSON.stringify(output)!==JSON.stringify(wanted)){
      this.differences.push({step:this.step,input:source,page:output,slow:wanted})
      check(`${this.name}, step ${this.step}`,output,wanted)
    }
    if(this.name)write({case:this.name,function:'the page: its corner, and what Studio was told',input:source,output,spec})
    return output.says
  }
  // Once more, from what is kept and which answers were `unresolved`.
  follows(){
    const kept=[...this.kept].map(([id,{undoes}])=>this.unresolved.has(id) || this.unresolved.has(undoes))
    const aside=kept.filter(Boolean).length, saving=kept.length>aside
    this.wasSaving||=saving
    const about=aside===0 ? '' : aside===1 ? '1 change was not saved and is kept for the next start' : aside+' changes were not saved and are kept for the next start'
    const says=saving ? (about ? 'Saving… '+about : 'Saving…') : about || (this.wasSaving ? 'Saved' : '')
    return {says,mayQuit:!saving,kept:kept.length,aside}
  }
  pen(kind,x,y=300){return this.do(`paper.onpointer${kind}({clientX:${x},clientY:${y},pointerId:1,button:0,altKey:false,preventDefault(){}})`)}
  draw(x=300){this.pen('down',x);this.pen('move',x+20);return this.pen('up',x+20)}
  undo(){return this.do('command("/undo")')}
  serve(how){if(this.toLog.length)this.connection.hear(this.toLog.shift(),how)}
  hear(){
    if(!this.toPage.length)return
    const line=this.toPage.shift(), {id,unresolved}=JSON.parse(line)
    if(unresolved!==undefined)this.unresolved.add(id)
    return this.do(`fromSupervisor(${JSON.stringify(line)})`)
  }
  settle(how){
    let says
    while(this.toLog.length || this.toPage.length){this.serve(how);says=this.hear()??says}
    return says
  }
  end(){
    this.log.connections.delete(this.connection)
    return [...this.kept.values()]
  }
}

{
  const s=new Studio(new Log(),'status: saved')
  check('nothing at first',s.settle(),'')
  check('while it is saved',s.draw(),'Saving…')
  check('after',s.settle(),'Saved')
}
{
  const log=new Log(), s=new Studio(log,'status: one put aside')
  s.settle();s.draw()
  const one='1 change was not saved and is kept for the next start'
  check('put aside',s.settle({open:true}),one)
  check('Studio may quit',s.mayQuit,true)
  check('another',s.draw(500),'Saving… '+one)
  check('which is saved',s.settle(),one)
  check('quitting',[s.do('quitInk()'),s.mayQuit,s.ended],[one,true,true])
  const t=new Studio(log,'status: one put aside, the next start',s.end())
  check('asked again',t.settle(),one)
  log.finish()
  const u=new Studio(log,'status: one put aside, the start after that',t.end())
  check('it has an answer now',u.settle(),'Saved')
}
{
  const log=new Log(), s=new Studio(log,'status: a stroke and its undo put aside')
  s.settle();s.draw();s.undo()
  const two='2 changes were not saved and are kept for the next start'
  check('both',s.settle({open:true}),two)
  s.draw(500)
  check('one more',s.settle(),two)
  const t=new Studio(log,'status: a stroke and its undo put aside, the next start',s.end())
  check('both again',t.settle(),two)
}

for(let seed=1;seed<=seeds;seed++){
  let x=seed*2654435761>>>0
  const random=n=>{x^=x<<13;x>>>=0;x^=x>>>17;x^=x<<5;x>>>=0;return x%n}
  const log=new Log(), differences=[], shown={}, before=failed
  let s=new Studio(log), starts=1
  for(let step=0;step<steps && failed-before<5;step++){
    const roll=random(100)
    if(roll<30)s.hear()
    else if(roll<58)s.serve({busy:!random(12),fail:!random(15),open:!random(12)})
    else if(roll<68)s.pen('down',200+random(500))
    else if(roll<78)s.pen('move',200+random(500))
    else if(roll<88)s.pen('up',200+random(500))
    else if(roll<90)s.pen('cancel',200)
    else if(roll<98)s.undo()
    else if(step>60){
      if(random(2))log.finish()
      differences.push(...s.differences)
      starts++
      s=new Studio(log,undefined,s.end())
    }
    const says=s.run('inkStatus.textContent').replace(/\d+ changes?.*/,'N')
    shown[says]=(shown[says]??0)+1
  }
  differences.push(...s.differences)
  write({case:'random, the page',function:'the page against what follows from the messages',input:{seed,steps},
    output:{differences,failures:failed-before,starts,shown},spec})
}
console.log(failed?failed+' failed':'nothing failed')
process.exit(failed?1:0)
