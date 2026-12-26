'use strict'
// A small supervisor for the tests, for what SPEC.md says travels on the pipes. It has the
// canvas only, a worker that does nothing, no cores, commands or `verify`, and a log format of its own.
//   require() gives {Log, Connection}, in one process and without pipes.
//   Run as `skai3 -log FILE -grants FILE -actor NAME -studio PROGRAM…` it starts Studio.
const {createHash,randomBytes}=require('crypto')
const fs=require('fs')

const sorted=v=>Array.isArray(v)?v.map(sorted):v && typeof v==='object'?
  Object.fromEntries(Object.keys(v).sort().map(k=>[k,sorted(v[k])])):v
const canonical=v=>JSON.stringify(sorted(v))

class Log{
  constructor(){
    this.identity=randomBytes(16).toString('hex')
    this.n=0
    this.handles=new Map()
    this.ranks=new Map()     // place → rank
    this.acts=new Map()      // request id → {request, answer}
    this.made=new Map()      // act → {by, changes:{place:[was,now]}}
    this.views=new Map()     // delivery → {session, actor, state}
    this.sessions=new Map()
    this.state=this.handle({state:'canvas'})
    this.states=new Map([[this.state,{places:new Map(),act:0}]])
    this.write=()=>{}
  }
  handle(value,parts=[]){
    const whole={value:sorted(value),parts}
    const name='h/'+createHash('sha256').update(canonical(whole)).digest('hex')
    this.handles.set(name,whole)
    return name
  }
  record(kind,what){
    this.write({n:++this.n,kind,...what})
    return this.n
  }
  open(actor,kind='session'){
    const session='s'+this.record(kind,{actor})
    this.sessions.set(session,actor)
    return session
  }
  act(r,fail){
    const before=this.acts.get(r.id)
    if(before){
      // A command that was running. `finish` says what became of it.
      if(canonical(before.request)!==canonical(r))throw Error('this id was used for something else')
      return before.answer
    }
    const view=this.views.get(r.delivery)
    if(!view || view.session!==r.session || view.actor!==r.by || r.core!=='canvas')throw Error('no such view')
    if(r.scene.parts.length!==1 || r.scene.parts[0]!==view.state)throw Error('the scene has another state')
    const {pending}=r.scene.value
    if(new Set(pending).size!==pending.length || pending.includes(r.id))throw Error('bad pending')
    for(const id of pending)if(this.acts.has(id) && this.acts.get(id).request.by!==r.by)throw Error('bad pending')
    return this.perform(r,this.n+1,fail)
  }
  // An act that waits for a command, and what a retry hears after that has failed.
  leaveOpen(r){
    const n=this.record('open',{request:r})
    this.acts.set(r.id,{request:r,answer:{id:r.id,act:n,unresolved:n}})
    return this.acts.get(r.id).answer
  }
  finish(){
    for(const {answer} of this.acts.values())if(answer.unresolved){
      delete answer.unresolved
      answer.failed='the command failed'
    }
  }
  perform(r,n,fail){
    const now=this.states.get(this.state).places
    const answer={id:r.id,act:n}, changes={}
    const seen=this.states.get(r.scene.parts[0]).places
    const {points,erase,combine,undo,as}=r.made.value
    const lose=why=>{
      const made=this.handle(r.made.value,r.made.parts??[])
      answer.done={lost:why}
      changes['lost/#'+n]={handle:this.handle({lost:why,by:r.by},[made]),act:n}
    }
    if(fail)answer.failed='the core was stopped'
    else if(points && !points.flat().every(Number.isFinite))answer.done={refused:'a point is two numbers'}
    else if(points){
      changes['#'+n]={handle:this.handle(r.made.value),act:n}
      answer.done={landed:'*'}
    }else if(erase || combine){
      const names=erase??combine
      if(names.some((p,i)=>seen.get(p)?.handle!==r.made.parts[i]))answer.done={refused:'it was not there in the scene'}
      else if(names.some((p,i)=>now.get(p)?.handle!==r.made.parts[i]))lose('it changed')
      else{
        for(const p of names)changes[p]=null
        if(combine)changes['#'+n]={handle:this.handle({as,of:names},r.made.parts),act:n}
        answer.done=erase?{erased:names}:{landed:'*'}
      }
    }else if(undo!==undefined){
      const was=this.made.get(undo)
      if(was?.by!==r.by)answer.done={refused:'nothing of yours to undo'}
      else{
        const same=(a,b)=>(a?.handle===b?.handle) && (a?.act===b?.act)
        if(Object.entries(was.changes).some(([p,[,left]])=>!same(now.get(p),left)))lose('somebody changed it since')
        else{
          for(const [p,[before]] of Object.entries(was.changes))changes[p]=before
          answer.done={undone:undo}
        }
      }
    }else answer.done={refused:'it makes no sense'}
    if(Object.keys(changes).length){
      const next=new Map(now), put={}
      for(const p of Object.keys(changes).sort()){
        put[p]=[now.get(p)??null,changes[p] && {...changes[p],by:n}]
        if(!this.ranks.has(p))this.ranks.set(p,this.ranks.size)
        if(changes[p])next.set(p,{handle:changes[p].handle,act:changes[p].act})
        else next.delete(p)
      }
      // An empty place remembers who emptied it, for undo.
      this.made.set(n,{by:r.by,changes:Object.fromEntries(Object.entries(put).map(([p,[was,left]])=>
        [p,[was,left?{handle:left.handle,act:left.act}:undefined]]))})
      this.state=this.handle({act:n,by:r.by,put:Object.keys(put)},[this.state])
      this.states.set(this.state,{places:next,act:n})
      answer.state=this.state
    }else if(!answer.failed)answer.state=null
    this.acts.set(r.id,{request:r,answer})
    this.record('act',{request:r,fail:!!fail,view:this.views.get(r.delivery)})
    return answer
  }
  mine(actor,after,upto){return [...this.made].filter(([n,m])=>m.by===actor && n>after && n<=upto).map(([n])=>n)}
  look(session,follow,base){
    const actor=this.sessions.get(session), state=this.state
    const {places,act}=this.states.get(state)
    const from=base ? this.states.get(this.views.get(base).state) : {places:new Map(),act:0}
    const names=new Set([...places.keys(),...from.places.keys()])
    const listed=[...names].filter(p=>places.get(p)?.handle!==from.places.get(p)?.handle)
      .sort((a,b)=>this.ranks.get(a)-this.ranks.get(b))
    const handles={}
    const under=name=>{
      const h=this.handles.get(name)
      if(handles[name] || h.value?.act!==undefined)return
      handles[name]=h
      h.parts.forEach(under)
    }
    for(const p of listed)if(places.has(p))under(places.get(p).handle)
    const view=this.record('look',{session,actor,state,base:base??null,follow})
    this.views.set(view,{session,actor,state})
    return {view,session,core:'canvas',state,base:base??null,
      places:listed.map(p=>[p,places.get(p)?.handle??null,this.ranks.get(p)]),
      mine:this.mine(actor,from.act,act),handles}
  }
  // What a full look has, without recording one: for comparing.
  marks(){
    const {places}=this.states.get(this.state)
    const inside=name=>{
      const {value,parts}=this.handles.get(name)
      return value.points?[value]:value.of?parts.flatMap(inside):[]
    }
    return [...places].sort(([a],[b])=>this.ranks.get(a)-this.ranks.get(b)).flatMap(([,p])=>inside(p.handle))
  }
  static read(file){
    const log=new Log()
    if(fs.existsSync(file)){
      const [head,...lines]=fs.readFileSync(file,'utf8').split('\n').filter(Boolean)
      log.identity=JSON.parse(head).identity
      for(const line of lines){
        const {n,kind,...what}=JSON.parse(line)
        log.n=n-1
        if(kind==='act')log.perform(what.request,n,what.fail)
        else if(kind==='look')log.views.set(n,what)
        log.n=n
      }
    }else fs.writeFileSync(file,JSON.stringify({log:'fake',identity:log.identity})+'\n')
    const descriptor=fs.openSync(file,'a')
    log.write=what=>fs.writeSync(descriptor,JSON.stringify(what)+'\n')
    return log
  }
}

// One connection. `say(line)` gets each answer and view as an object.
class Connection{
  constructor(log,say){
    Object.assign(this,{log,say,following:new Map()})
    log.connections??=new Set()
    log.connections.add(this)
  }
  greet(actor){
    const session=this.log.open(actor,'studio')
    this.sessions=new Set([session])
    this.say({session,actor,log:this.log.identity})
    return session
  }
  // `how`: {fail, busy, open} make unusual things happen.
  hear(request,how={}){
    const {id,op,session}=request
    try{
      if(op==='open'){
        const opened=this.log.open(request.by);
        (this.sessions??=new Set()).add(opened)
        this.say({id,session:opened,actor:request.by,log:this.log.identity})
      }else if(op==='look'){
        if(!this.sessions?.has(session))throw Error('no such session')
        const view=this.log.look(session,!!request.follow)
        if(request.follow)this.following.set(session,{outstanding:view.view})
        this.say({id,...view})
      }else if(op==='installed'){
        const f=this.following.get(session)
        if(f && f.outstanding===request.view){
          f.outstanding=null
          f.last=request.view
          this.follow()
        }
      }else if(op==='act'){
        if(how.busy)throw Error('busy')
        if(![...this.sessions].some(s=>this.log.sessions.get(s)===request.by))throw Error('no connection for that actor')
        // The answer comes before any view that has the act.
        this.say(how.open && !this.log.acts.has(request.id) ? this.log.leaveOpen(request) : this.log.act(request,how.fail))
        for(const c of this.log.connections)c.follow()
      }else if(op==='stats')this.say({id,entries:this.log.n,acts:this.log.acts.size})
      else throw Error('unknown: '+op)
    }catch(error){this.say({id,error:error.message})}
  }
  follow(){
    for(const [session,f] of this.following)
      if(!f.outstanding && this.log.views.get(f.last).state!==this.log.state){
        const view=this.log.look(session,true,f.last)
        f.outstanding=view.view
        this.say(view)
      }
  }
}
module.exports={Log,Connection,canonical}

function lines(stream,each){
  let rest=''
  stream.setEncoding('utf8')
  stream.on('data',chunk=>{
    const all=(rest+chunk).split('\n')
    rest=all.pop()
    all.forEach(each)
  })
}

function main(){
  const {spawn}=require('child_process')
  const flags={actor:'human'}, given=process.argv.slice(2)
  if(given[0]==='worker'){process.stdin.resume();return}   // until the supervisor is gone
  if(given[0]==='verify'){console.log('the fake cannot verify');process.exit(0)}
  while(given.length){
    const flag=given.shift().slice(1)
    if(flag==='studio'){flags.studio=given.splice(0);break}
    flags[flag]=given.shift()
  }
  const complain=(...what)=>console.error('fake skai3:',...what)
  JSON.parse(fs.readFileSync(flags.grants,'utf8'))
  const lock=flags.log+'.lock'
  const alive=pid=>{try{process.kill(pid,0);return true}catch(e){return e.code==='EPERM'}}
  if(fs.existsSync(lock) && alive(+fs.readFileSync(lock,'utf8'))){complain('the log has a supervisor');process.exit(1)}
  fs.writeFileSync(lock,String(process.pid))
  const log=Log.read(flags.log)
  log.record('boot',{flags})
  const outside=new Connection(log,line=>process.stdout.write(JSON.stringify(line)+'\n'))
  lines(process.stdin,line=>line && outside.hear(JSON.parse(line)))
  // Its command line begins with the path of skai3, as this one's does.
  function work(){
    spawn(process.execPath,[__filename,'worker'],{argv0:process.argv0,stdio:['pipe','ignore','ignore'],env:{}}).on('exit',work)
  }
  work()
  let starts=0
  function start(){
    starts++
    const studio=spawn(flags.studio[0],flags.studio.slice(1),
      {stdio:['ignore',2,2,'pipe','pipe'],env:{...process.env,SKAI_SUPERVISED:'1'}})
    const [,,,to,from]=studio.stdio
    let closed=false, over=false, answered=Date.now(), silent=false, killer
    const saw=(what,why)=>{log.record('watch',{saw:what,why});complain(what,why)}
    const say=line=>{if(!to.destroyed)to.write(JSON.stringify(line)+'\n')}
    const connection=new Connection(log,say)
    function disconnected(why){
      if(over)return
      over=true
      saw('disconnected',why)
      log.connections.delete(connection)
      killLater()
    }
    function killLater(){
      killer??=setTimeout(()=>{log.record('terminate',{});studio.kill('SIGKILL')},2000)
    }
    to.on('error',error=>disconnected(error.message))
    from.on('error',error=>disconnected(error.message))
    from.on('end',()=>disconnected('its pipe ended'))
    lines(from,line=>{
      answered=Date.now()
      if(silent){silent=false;saw('back','')}
      const request=JSON.parse(line)
      if(process.env.FAKE_TRACE)fs.appendFileSync(process.env.FAKE_TRACE,line+'\n')
      if(request.op==='pong')return
      if(request.op==='close'){
        closed=true
        say({id:request.id,closed:true})
        killLater()
      }else connection.hear(request,{open:!!process.env.FAKE_OPEN})
    })
    const pings=setInterval(()=>{
      say({ping:starts*1000+1})
      if(!silent && Date.now()-answered>5000+1000){silent=true;saw('silent','no answer to a ping')}
    },1000)
    studio.on('error',error=>{log.record('exit',{unrun:error.message});complain('cannot run Studio:',error.message);process.exit(1)})
    studio.on('exit',(code,signal)=>{
      disconnected('it exited')
      clearInterval(pings)
      clearTimeout(killer)
      log.record('exit',{code,signal})
      if(closed)process.exit(code===0?0:1)
      if(starts>3){complain('Studio ended four times');process.exit(1)}
      complain('Studio ended with',code??signal,'and is started again')
      start()
    })
    connection.greet(flags.actor)
  }
  start()
}
if(require.main===module)main()
