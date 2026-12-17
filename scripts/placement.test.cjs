// Run the same placement code as WebKit without a window or model.
const assert = require('node:assert/strict')
const {readFileSync} = require('node:fs')
const {join} = require('node:path')
const {test} = require('node:test')
const {runInNewContext} = require('node:vm')

const session = entries => ({entries,x:0,y:0,factor:1,uses:new Map()})
const {settle,intersects,setPin,countUses,observation} = runInNewContext(
  readFileSync(join(__dirname,'../studio/Pencils/spatial.js'),'utf8')+
  '\n;({settle,intersects,setPin,countUses,observation})',
  {ownerAt:(x,y,s)=>s,handlePattern:/\$(\d+)/g}
)
const note=(handle,top,x=500,span=300,height=100)=>({
  handle,top,x,span,end:top+height,anchor:{x,y:top},options:{kind:'user'},rows:[]
})
const reply=(parent,placement,height=100)=>({
  ...note(9,0,0,300,height),parent,options:{kind:'reply',placement}
})
function resolve(s,e){
  const moves=settle(s,e,s.entries)
  const out=[...s.entries,e].map(item=>moves.get(item)||item)
  for(const [i,a] of out.entries())for(const b of out.slice(i+1))assert.ok(!intersects(a,b))
  return out
}

test('incoming wins a tie and the push propagates through the stack',()=>{
  const s=session([note(2,100),note(3,200),note(4,300)])
  const result=resolve(s,note(5,100))
  assert.deepEqual(result.map(e=>e.top),[200,300,400,100])
})

test('a cited handle holds its ground. Headings, code and controls do not count',()=>{
  const a=note(6,400), s=session([a])
  const row=(str,style={})=>({str,style})
  countUses(s,{options:{kind:'reply'},rows:[row('Think $9'),row('$6 and $6'),row('$7',{literal:true}),{...row('$8'),action:true}]})
  assert.deepEqual([...s.uses],[[6,2]])
  countUses(s,{options:{kind:'handle',level:6}})
  assert.equal(s.uses.get(6),3)
  const [old,incoming]=resolve(s,note(7,400))
  assert.equal(old,a)
  assert.notEqual(incoming.top,a.top)
})

test('pin beats pressure and releasing it restores ordinary ties',()=>{
  const a=note(2,200),s=session([a])
  assert.ok(setPin(s,2,true))
  assert.equal(resolve(s,note(3,200))[0],a)
  assert.ok(setPin(s,2,false))
  assert.notEqual(resolve(s,note(3,200))[0].top,200)
})

test('above and beside push the reference in the opposite direction',()=>{
  const a=note(6,600),s=session([a])
  const [down,above]=resolve(s,reply(a,{x:0,y:-160},229))
  assert.equal(above.top,440)
  assert.equal(down.top,above.end)
  const [left,right]=resolve(s,reply(a,{x:120,y:0}))
  assert.equal(right.x,620)
  assert.equal(left.x+left.span+16,right.x)
  assert.equal(right.top,left.top)
  setPin(s,6,true)
  assert.equal(resolve(s,reply(a,{x:0,y:-160},229))[1].end,a.top)
  assert.equal(resolve(s,reply(a,{x:-100,y:0}))[1].x,184)
})

test('between splits equal endpoints and pushes the following row',()=>{
  const s=session([note(6,500),note(7,600),note(8,700)])
  const incoming=reply(s.entries[2],{between:['$6','$7']},400)
  const [a,b,c,e]=resolve(s,incoming)
  assert.deepEqual([a.top,e.top,b.top,c.top],[300,400,800,900])
  assert.equal(a.end,e.top)
  assert.equal(b.top,e.end)
  const snapshot=observation({...s,entries:[a.entry,b.entry].map((item,i)=>({...item,top:[a,b][i].top}))},{x:500,y:400})
  assert.equal(snapshot.nearby.find(h=>h.handle===6).dy,-100)
  assert.equal(snapshot.nearby.find(h=>h.handle===7).dy,400)
})

test('between respects higher use, pins, and two immovable endpoints',()=>{
  const a=note(6,500),b=note(7,600),s=session([a,b])
  const incoming=reply(b,{between:['$7','$6']},400)
  s.uses.set(6,4);s.uses.set(7,1)
  assert.deepEqual(resolve(s,incoming).map(p=>p.top),[500,1000,600])
  setPin(s,7,true)
  assert.deepEqual(resolve(s,incoming).map(p=>p.top),[100,600,200])
  setPin(s,6,true)
  assert.deepEqual(resolve(s,incoming).slice(0,2),[a,b])
})

test('a horizontal split clears both edges',()=>{
  const a=note(6,500),b=note(7,500,830),s=session([a,b])
  const [l,r,e]=resolve(s,reply(b,{between:['$6','$7']}))
  assert.equal(l.x+l.span+16,e.x)
  assert.equal(e.x+e.span+16,r.x)
  assert.equal(e.top,500)
})

test('settling a dense sheet never moves pins or leaves intersecting entries',()=>{
  const s=session([])
  for(let i=0;i<48;i++){
    const n=i+2
    const incoming=note(n,300+(i%5)*30,600+(i%7)*20,120+i%3*40,60+i%4*30)
    const out=resolve(s,incoming)
    s.entries.push(incoming)
    for(const [index,item] of s.entries.entries()){
      const {x,top,end}=out[index]
      if(s.pins?.has(item.handle))assert.deepEqual([x,top],[item.x,item.top])
      Object.assign(item,{x,top,end})
    }
    if(i%11===0)setPin(s,n,true)
    s.uses.set(n,i%4)
  }
})

test('default replies align directly below the human message',()=>{
  const a=note(2,100,-175),s=session([a])
  for(const placement of [undefined,{relative_to:'$99',x:320,y:0}]){
    const [,answer]=resolve(s,reply(a,placement))
    assert.equal(answer.x,a.x)
    assert.equal(answer.top,a.end)
  }
})

test('between $5 and the fixed session heading opens space above $1',()=>{
  for(const between of [['$5','$1'],['$1','$5']]){
    const first=note(2,0,0), upper=note(5,-163,0,300,109), parent=note(6,394,261)
    const s=session([first,upper,parent])
    s.uses.set(5,2)
    const [unchanged,moved,,answer]=resolve(s,reply(parent,{between},149))
    assert.equal(answer.x,0)
    assert.equal(answer.end,-54)
    assert.equal(moved.end,answer.top)
    assert.equal(unchanged,first)
  }
})

test('a live collision writes in clear space, lifts and lands at the reserved position',()=>{
  const upper=note(5,-163,0,300,109), parent=note(6,394,261)
  const s=session([note(2,0,0),upper,parent])
  const env={active:s,ownerAt:()=>s,scale:1,X:50,Y:300,W:1000,H:900,
    clamp:(n,a,b)=>Math.min(b,Math.max(a,n)),refresh:()=>{},matchMedia:()=>({matches:false})}
  const {launchReply,flightOffset,flightTime}=runInNewContext(
    ['spatial','impact'].map(name=>readFileSync(join(__dirname,'../studio/Pencils/'+name+'.js'),'utf8')).join('\n')+
    '\n;({launchReply,flightOffset,flightTime})',env)
  const e=reply(parent,{between:['$5','$1']})
  e.start=100;e.duration=700
  const moves=settle(s,e,s.entries), dest=moves.get(e)
  launchReply(s,e,moves)
  assert.equal(e.flight,undefined)
  parent.options.live=true
  launchReply(s,e,moves)
  const at=flightOffset(e,800)
  const stage={x:dest.x+at.x,top:dest.top+at.y,end:dest.end+at.y,span:e.span}
  for(const block of s.entries)assert.ok(!intersects(block,stage))
  assert.ok(stage.top>=-300 && stage.end<=482 && stage.x>=-50 && stage.x+stage.span<=950)
  assert.equal(e.flight.hit,800+flightTime)
  assert.equal(flightOffset(e,800+flightTime/2).lift,1)
  const end=flightOffset(e,e.flight.hit)
  assert.ok(end.x===0 && end.y===0 && end.lift===0 && end.age===0)
  delete e.flight
  env.matchMedia=()=>({matches:true})
  launchReply(s,e,moves)
  assert.equal(e.flight,undefined)
})

test('default reply pushes even cited rows down in order and skips pinned rows',()=>{
  const a=note(2,100),b=note(3,200),c=note(4,300),s=session([a,b,c])
  s.uses.set(3,45)
  s.uses.set(4,90)
  const answer=reply(a,undefined,160)
  assert.deepEqual(resolve(s,answer).map(p=>p.top),[100,360,460,200])
  setPin(s,3,true)
  assert.deepEqual(resolve(s,answer).map(p=>p.top),[100,200,460,300])
})
