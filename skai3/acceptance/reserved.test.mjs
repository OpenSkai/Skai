// The orchestrator's own situations. Expected results were written before the build existed.
import {test} from 'node:test'; import assert from 'node:assert/strict'
import {spawn,spawnSync} from 'node:child_process'; import {createHash} from 'node:crypto'
import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path'
const BIN=process.env.SKAI3_BIN, LOGS=process.env.SKAI3_LOGS
class S{
  constructor(log,args=[]){this.log=log;this.p=spawn(BIN,['-log',log,...args],{stdio:['pipe','pipe','pipe']});this.w=new Map();this.err='';let b=''
    this.p.stderr.on('data',d=>this.err+=d)
    this.p.stdout.on('data',d=>{b+=d;let i;while((i=b.indexOf('\n'))>=0){const a=JSON.parse(b.slice(0,i));b=b.slice(i+1);const q=this.w.get(a.id);q?.shift()?.(a)}})
    this.exit=new Promise(r=>this.p.on('exit',(c,s)=>r(c??s)));this.p.stdin.on('error',()=>{})}
  ask(q){q.id??='r'+Math.random();return new Promise((ok,no)=>{if(!this.w.has(q.id))this.w.set(q.id,[]);this.w.get(q.id).push(ok);this.p.stdin.write(JSON.stringify(q)+'\n');setTimeout(()=>no(Error('no answer '+JSON.stringify(q).slice(0,200)+this.err)),15000).unref()})}
  look(by='human',core='canvas'){return this.ask({op:'look',by,core})}
  act(by,frame,value,parts=[],core='canvas',id){return this.ask({op:'act',by,core,frame,made:{value,parts},...(id?{id}:{})})}
  async close(){this.p.stdin.end();return this.exit}
}
const mark=(x,color='#2159b3')=>({points:[[x,1.1],[x+.1,1.1],[x+7.3000000000000007,20/3]],color,size:4})
const dir=()=>fs.mkdtempSync(path.join(os.tmpdir(),'res-'))
const T=(name,f)=>test(name,async()=>{const d=dir(),log=path.join(d,'x.log');try{await f(log,d)}finally{if(LOGS&&fs.existsSync(log))fs.copyFileSync(log,path.join(LOGS,'reserved-'+name+'.log'))}
  const v=spawnSync(BIN,['verify',log],{encoding:'utf8'});assert.equal(v.status,0,v.stdout+v.stderr)})
const at=(l,p)=>l.places.find(([q])=>q===p)?.[1], names=l=>l.places.map(p=>p[0])
T('combine-across-actors-then-undo',async log=>{const s=new S(log)
  let h=await s.look(),a=await s.look('ai')
  const A=await s.act('human',h.state,mark(1)),B=await s.act('ai',a.state,mark(2)); a=await s.look('ai')
  const pa='#'+A.act,pb='#'+B.act
  const C=await s.act('ai',a.state,{combine:[pa,pb],as:{letter:'x'}},[at(a,pa),at(a,pb)]); assert.equal(C.done.landed,'*')
  const D=await s.act('human',h.state,mark(3))
  assert.ok((await s.act('human',h.state,{undo:A.act})).done.lost)
  assert.ok((await s.act('human',h.state,{undo:C.act})).done.refused)
  assert.equal((await s.act('ai',a.state,{undo:C.act})).done.undone,C.act)
  let l=await s.look(); assert.deepEqual(names(l).filter(n=>!n.startsWith('lost')),[pa,pb,'#'+D.act])
  assert.equal((await s.act('human',l.state,{undo:A.act})).done.undone,A.act)
  l=await s.look();assert.deepEqual(names(l).filter(n=>!n.startsWith('lost')),[pb,'#'+D.act]);assert.equal(await s.close(),0)})
T('two-commands-overlap',async(log,d)=>{const g=path.join(d,'g.json'),sh=path.join(d,'c.sh');fs.writeFileSync(sh,'#!/bin/sh\nx=$(cat)\ncase "$x" in *slow*) sleep 1;; esac\necho x >> "'+d+'/count"\nprintf %s "$x"\n',{mode:0o755})
  fs.writeFileSync(g,JSON.stringify([{actor:'ai',name:'say',command:[sh]}]));const s=new S(log,['-grants',g]);const o=await s.look('ai','outbox')
  const order=[];const q=(v,id)=>s.act('ai',o.state,{send:v,to:'say'},[],'outbox',id).then(r=>(order.push(v),r))
  const p1=q('slow','one'),p2=q('fast','two'); await new Promise(r=>setTimeout(r,300))
  const again=await s.act('ai',o.state,{send:'slow',to:'say'},[],'outbox','one-b'.slice(0,3)==='one'?'two':'two').catch(e=>e) // same id, other content
  assert.ok(again.error); const st=await s.ask({op:'stats'});assert.equal(st.open.length,1)
  const [r1,r2]=await Promise.all([p1,p2]);assert.deepEqual(order,['fast','slow']);assert.equal(r1.done.sent,'*')
  const l=await s.look('ai','outbox');assert.equal(l.places.length,2);assert.equal(fs.readFileSync(d+'/count','utf8').length,4)
  const c=await s.look('human');assert.deepEqual(c.places,[]);await s.close()})
T('killed-in-a-command',async(log,d)=>{const g=path.join(d,'g.json'),sh=path.join(d,'c.sh');fs.writeFileSync(sh,'#!/bin/sh\necho x >> "'+d+'/count"\nsleep 1\n',{mode:0o755})
  fs.writeFileSync(g,JSON.stringify([{actor:'ai',name:'say',command:[sh]}]));let s=new S(log,['-grants',g]);const o=await s.look('ai','outbox')
  s.act('ai',o.state,{send:1,to:'say'},[],'outbox','X').catch(()=>{});await new Promise(r=>setTimeout(r,400));s.p.kill('SIGKILL');await s.exit
  s=new S(log,['-grants',g]);const r=await s.act('ai',o.state,{send:1,to:'say'},[],'outbox','X');assert.ok(r.unresolved>0);const st=await s.ask({op:'stats'});assert.deepEqual(st.open,[r.unresolved])
  await new Promise(r=>setTimeout(r,900));assert.equal(fs.readFileSync(d+'/count','utf8'),'x\n');assert.deepEqual((await s.look('ai','outbox')).places,[]);await s.close()})
T('two-losses-are-told-apart',async log=>{let s=new S(log);let h=await s.look();const A=await s.act('human',h.state,mark(1)),B=await s.act('human',h.state,mark(2));let a=await s.look('ai');const pa='#'+A.act,pb='#'+B.act,ha=at(a,pa),hb=at(a,pb)
  await s.act('human',h.state,{erase:[pa,pb]},[ha,hb]);const l1=await s.act('ai',a.state,{erase:[pa]},[ha]),l2=await s.act('ai',a.state,{erase:[pb]},[hb]);assert.ok(l1.done.lost&&l2.done.lost)
  await s.close();s=new S(log);a=await s.look('ai');assert.deepEqual(names(a),['lost/#'+l1.act,'lost/#'+l2.act]);assert.equal(a.handles[at(a,'lost/#'+l1.act)].value.by,'ai');assert.deepEqual(a.mine,[l1.act,l2.act])
  h=await s.look();assert.ok((await s.act('human',h.state,{undo:l1.act})).done.refused);assert.ok((await s.act('human',h.state,{erase:['lost/#'+l1.act]},[at(a,'lost/#'+l1.act)])).done.refused)
  assert.equal((await s.act('ai',a.state,{undo:l1.act})).done.undone,l1.act);assert.deepEqual(names(await s.look('ai')),['lost/#'+l2.act]);await s.close()})
T('toggle-across-restarts',async log=>{let s=new S(log),h=await s.look();const A=await s.act('human',h.state,mark(1)),p='#'+A.act;h=await s.look();let last=await s.act('human',h.state,{erase:[p]},[at(h,p)]);let there=false
  for(let i=0;i<6;i++){await s.close();s=new S(log);h=await s.look();assert.equal(!!at(h,p),there);assert.equal(h.mine.at(-1),last.act);last=await s.act('human',h.state,{undo:last.act});assert.ok(last.done.undone);there=!there}
  await s.close()})
const canon=v=>Array.isArray(v)?'['+v.map(canon)+']':v&&typeof v==='object'?'{'+Object.keys(v).sort().map(k=>JSON.stringify(k)+':'+canon(v[k]))+'}':JSON.stringify(v)
T('odd-numbers-and-text',async(log,d)=>{const s=new S(log),o=await s.look('ai','outbox');const v={'😀':1,'\uFFFD':2,'é':3,'a\u2028<&>\u007f\b\u0001"\\':[1e21,1e20,0.1,1e-7,1e-6,5e-324,-0,1.7976931348623157e308,9007199254740991,123456789012345680000,-1.5,true,null,'']}
  const r=await s.act('ai',o.state,{send:v,to:'nobody'},[],'outbox');assert.ok(r.done.refused);await s.close()
  const body=fs.readFileSync(log,'utf8').trim().split('\n').slice(1).map(l=>[l.slice(0,64),l.slice(65)]);for(const [h,b] of body){assert.equal(h,createHash('sha256').update(b).digest('hex'));assert.equal(b,canon(JSON.parse(b)))}
  const all=body.flatMap(([,b])=>JSON.parse(b).handles);const made='h/'+createHash('sha256').update(canon({value:{send:v,to:'nobody'},parts:[]})).digest('hex')
  const hs=all.map(h=>'h/'+createHash('sha256').update(canon(h)).digest('hex'));assert.ok(hs.includes(made));assert.equal(new Set(hs).size,hs.length)})
T('core-replaced-between-runs',async(log,d)=>{const c=n=>`def run(input):\n    return {"value": {"done": ${n}, "put": {"n": 0}}, "parts": [{"value": ${n}, "parts": []}]}\n`;const cd=path.join(d,'c');fs.mkdirSync(cd);fs.writeFileSync(cd+'/tick.star',c(1))
  let s=new S(log,['-cores',cd]),l=await s.look('ai','tick');assert.equal((await s.act('ai',l.state,0,[],'tick')).done,1);await s.close();fs.writeFileSync(cd+'/tick.star',c(2))
  s=new S(log,['-cores',cd]);l=await s.look('ai','tick');assert.equal(l.handles[at(l,'n')].value,1);assert.equal((await s.act('ai',l.state,0,[],'tick')).done,2);l=await s.look('ai','tick');assert.equal(l.handles[at(l,'n')].value,2);await s.close()})
T('a-state-never-shown-is-no-frame',async log=>{const s=new S(log),h=await s.look(),a=await s.look('ai');assert.equal(h.state,a.state);await s.act('ai',a.state,mark(1));const r=await s.act('human',h.state,mark(2));assert.equal(r.frame,h.state);assert.ok(r.state&&r.state!==h.state)
  assert.ok((await s.act('human',r.state,mark(3))).error);const r2=await s.act('human',h.state,mark(3));assert.ok(r2.done.landed);await s.look();assert.ok((await s.act('human',(await s.look()).state,mark(4))).frame!==h.state);await s.close()})
T('one-writer',async log=>{const s=new S(log);const l=await s.look();const t=new S(log);assert.notEqual(await t.exit,0);assert.ok((await s.act('human',l.state,mark(1))).done.landed);await s.close()})
T('a-very-long-gesture',async log=>{let s=new S(log),l=await s.look();const v={points:Array.from({length:20000},(_,i)=>[i*Math.PI/7,Math.sin(i)*1e3]),color:'#354152',size:2.5};const t=performance.now();const r=await s.act('human',l.state,v);console.log('20000 points ms',performance.now()-t);assert.ok(r.done.landed);await s.close();s=new S(log);l=await s.look();assert.deepEqual(l.handles[l.places[0][1]].value,v);await s.close()})
T('a-counter-reads-a-stored-value',async(log,d)=>{const cd=path.join(d,'c');fs.mkdirSync(cd)
  fs.writeFileSync(cd+'/count.star',`
READ = {"value": {"read": ["k"]}, "parts": []}
def run(input):
    memory, f, x, z = input["parts"]
    if "actor" in f["value"]:
        return {"value": {"ask": "read"}, "parts": [{"value": None, "parts": []}, READ]}
    at = z["value"]["k"][0]
    if at == None:
        return put(1)
    if memory["value"] == None:
        return {"value": {"ask": "read"}, "parts": [z["parts"][at], READ]}
    return put(memory["value"]["total"] + 1)
def put(n):
    return {"value": {"done": n, "put": {"k": 0}}, "parts": [{"value": {"total": n}, "parts": []}]}
`);const s=new S(log,['-cores',cd]),l=await s.look('ai','count');for(let i=1;i<=3;i++)assert.equal((await s.act('ai',l.state,null,[],'count')).done,i);await s.close()})
