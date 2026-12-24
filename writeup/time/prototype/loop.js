// log: crossings, only added to. state: overwritten in place. loop: crosses x and y, writes down z.
const {createHash}=require('crypto')
const canon=v=>Array.isArray(v)?`[${v.map(canon)}]`:v&&typeof v==='object'?`{${Object.keys(v).sort().map(k=>JSON.stringify(k)+':'+canon(v[k]))}}`:JSON.stringify(v)
const addr=v=>createHash('sha256').update(canon(v)).digest('hex').slice(0,12), copy=v=>JSON.parse(JSON.stringify(v))
const run=(x,y)=>({run:[x,y]}), done=v=>({done:v})
// a core: y in, one thing out. What it asked for comes back as {was, got}.
const gots=y=>{const g=[];while(y&&y.was){g.unshift(y.got);y=y.was}return[y,g]}
let ticks=0
const cores={
  text(y){const[q,g]=gots(y); if(!g.length)return run('open','page'); const names=[...(g[0].there??[]),'X','lost/'+q.for]
    if(g.length<=names.length)return run('open',names[g.length-1]); return done(names.map((n,i)=>[n,g[i+1]]))},
  arrive(y){const[{by,saw,made,name},g]=gots(y), at=made.erase??made.name??name
    const seen=(saw.find(([n])=>n===at)??[,{unknown:'not there'}])[1]
    if(g.length===0)return run('open',at)
    if(canon(g[0])!==canon(seen))return g.length===1?run('put',['lost/'+by,{at,why:'it changed after you looked'}]):done('lost')
    if(g.length===1)return run('put',[at,made.erase?{gone:by}:{path:made.path,by}])
    if(made.erase)return done('landed'); if(g.length===2)return run('open','page')
    if(g.length===3)return run('put',['page',[...(g[2].there??[]),at]]); return done('landed')},
  drifts(y){return done({made:y,tick:ticks++})},            // says it repeats; it does not
}
const CLAIMS={text:true,arrive:true,open:true,put:true,drifts:true,human:false,ai:false}
class Skai{
  constructor(claims=CLAIMS){Object.assign(this,{claims,log:[],places:{},store:new Map(),open:new Map(),frame:null,conts:[],todo:null,bad:[]})}
  keep(v,full){const a=addr(v),had=this.store.has(a);this.store.set(a,copy(v));return full&&!had?{a,v:copy(v)}:{a}}
  cross(x,y){ if(x==='open')return y in this.places?{there:copy(this.places[y])}:{unknown:'not there'}
    if(x==='put')return{put:y[0]}; return cores[x]?copy(cores[x](copy(y))):{unknown:'no such thing'} }
  start(x,y,host){const n=this.log.length;this.log.push({n,x,y:this.keep(y,host)});this.started(n,x,y);return n}
  started(n,x,y){this.todo=null; if(x in cores||x==='open'||x==='put')this.frame={n,x,y}; else this.open.set(n,{x,y})}
  land(n,x,y,z){this.log.push({n:this.log.length,of:n,z:this.keep(z,!this.claims[x])});this.landed(n,x,y,z)}
  landed(n,x,y,z){
    if(this.open.delete(n)){this.todo=['arrive',{by:x,saw:y,made:z,name:'m'+n}];return}
    this.frame=null; if(x==='put')this.places[y[0]]=copy(y[1])
    if(z.run){this.conts.push([x,y]);this.todo=z.run;return}
    const v=x in cores?z.done:z; const c=this.conts.pop()
    if(c)this.todo=[c[0],{was:c[1],got:v}]; else if(x==='text')this.todo=[gots(y)[0].for,v] }
  settle(){ for(;;){ if(this.todo)this.start(...this.todo); else if(this.frame){const{n,x,y}=this.frame;this.land(n,x,y,this.cross(x,y))} else return this } }
  show(who){this.start('text',{for:who},true);this.settle();return Math.max(...this.open.keys())}
  act(n,z){const{x,y}=this.open.get(n);this.land(n,x,y,z);return this.settle()}
  ask(x,y){this.start(x,y,true);return this.settle()}
  static replay(log,claims){ const s=new Skai(claims)
    for(const l of log){ const get=r=>{if(r.v!==undefined)s.store.set(r.a,r.v);return s.store.get(r.a)}
      if(l.x){ const y=s.todo?s.todo[1]:get(l.y); if(s.todo&&(s.todo[0]!==l.x||addr(y)!==l.y.a))s.bad.push([l.n,'went another way']); s.store.set(l.y.a,y); s.log.push(l); s.started(l.n,l.x,y); continue }
      const f=s.open.has(l.of)?{n:l.of,...s.open.get(l.of)}:s.frame
      let z; if(s.claims[f.x]){z=s.cross(f.x,f.y); if(addr(z)!==l.z.a)s.bad.push([l.n,f.x+' did not repeat'])}
      else z=get(l.z)
      s.store.set(addr(z),z); s.log.push(l); s.landed(f.n,f.x,f.y,z) }
    return s }
}
module.exports={Skai,canon,addr,CLAIMS}
