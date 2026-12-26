'use strict'
// node tests/ink.test.js [seeds [steps]]
// Each situation and statement of STUDIO.md about the page, then random work, both against
// slow-ink.js. Writes runs.jsonl beside STUDIO.md. Exits 1 if an assertion failed.
require('../scripts/limit.js')(100)
const fs=require('fs'), path=require('path'), {isDeepStrictEqual:same}=require('util')
const Ink=require('../studio/Pencils/ink.js')
const {Log,Connection,canonical}=require('./fake-skai3.js')
const {slow,ours}=require('./slow-ink.js')
const [seeds=60,steps=400]=process.argv.slice(2).map(Number)
const runs=fs.createWriteStream(path.join(__dirname,'../runs.jsonl'))
const write=line=>runs.write(JSON.stringify(line)+'\n')
let failed=0
function check(what,ok,...more){
  if(ok)return
  failed++
  console.error('FAILED',what,...more.map(m=>JSON.stringify(m)?.slice(0,1500)))
}
const clone=v=>JSON.parse(JSON.stringify(v))
const view=(k=0)=>({view:{x:55+k,y:90,scale:1,width:900,height:600},brush:{color:'#2159b3',size:4}})
const mark=(x,y)=>[{down:[x,y],...view()},{move:[x+5.25,y+1.5]},{move:[x+9,y+3]},{up:true}]

// Studio and a page, with both pipes as lists that move only when a test says so.
class Studio{
  constructor(log,{name,spec,file=[],first=1}={}){
    Object.assign(this,{log,name,spec,history:[],kept:clone(file),toPage:[],toLog:[],tells:[],sent:[],drops:[],effects:[]})
    let n=first
    this.ink=Ink({id:()=>'q'+log.identity.slice(0,2)+'.'+n++})
    this.nextID=()=>n
    this.connection=new Connection(log,line=>this.toPage.push(clone(line)))
    this.connection.greet('human')
    this.hear()
    this.do({recover:clone(file)})
  }
  do(event){
    const input=clone(event), before=this.scene()
    const effects=clone(this.ink.on(clone(event)))
    let made
    for(const e of effects){
      if(e.keep){
        const id=e.keep.request.id, at=this.kept.findIndex(k=>k.request.id===id)
        if(at<0){this.kept.push(e.keep);made=id}else this.kept[at]=e.keep
      }
      if(e.send){
        this.toLog.push(e.send)
        this.sent.push(e.send)
        if(e.send.op==='act')
          check('keep before send',same(this.kept.find(k=>k.request.id===e.send.id),{request:e.send}),this.name,e.send)
      }
      if(e.drop){
        this.drops.push(e.drop)
        this.kept=this.kept.filter(k=>k.request.id!==e.drop)
      }
      if(e.tell)this.tells.push(e.tell)
    }
    const drew=event.up || event.undo || event.quit
    this.history.push({event:input,id:drew?made:undefined,before})
    if(event.down && !this.down && before.installed)this.down=before
    if(made && drew){
      const {session,delivery,scene,by,core}=this.kept.at(-1).request, was=event.undo?before:this.down
      const expected={session:was.installed.session,delivery:was.installed.delivery,by:'human',core:'canvas',
        scene:{value:{scene:view(event.undo?this.k:this.downK),pending:was.pending},parts:[was.installed.state]}}
      check('scene',same({session,delivery,by,core,scene},expected),this.name,{session,delivery,scene},expected)
    }
    if(event.up || event.cancel || event.quit)this.down=null
    this.effects=effects
    const output={effects,drawn:clone(this.ink.drawn()),saved:this.ink.saved(),aside:this.ink.aside()}
    if(this.name)write({case:this.name,function:'Ink.on, then drawn, saved and aside',input,output,spec:this.spec})
    this.compare(input)
    return effects
  }
  scene(){return slow(this.history)}
  compare(input){
    const {drawn,saved,aside,own}=this.scene(), got=clone(this.ink.drawn())
    const differs=!same(got,clone(drawn)) || this.ink.saved()!==saved || this.ink.aside()!==aside || !same(clone(this.ink.last()??null),clone(own.at(-1)?.marks.at(-1)??null))
    if(differs){
      check('the slow version',false,this.name,input,{fast:got,slow:drawn,saved:[this.ink.saved(),saved],aside:[this.ink.aside(),aside]})
      this.differences?.push({step:this.history.length,input,fast:{drawn:got,saved:this.ink.saved(),aside:this.ink.aside()},slow:{drawn,saved,aside}})
    }
  }
  undo(){this.do({undo:true,...view()})}
  draw(x=100,y=100){mark(x,y).forEach(e=>this.do(e))}
  serve(how,n=1){while(n-- && this.toLog.length)this.connection.hear(this.toLog.shift(),how)}   // the supervisor takes a line
  hear(n=1){while(n-- && this.toPage.length)this.do({line:this.toPage.shift()})}               // the page hears one
  settle(){while(this.toLog.length || this.toPage.length){this.serve();this.hear()}}
  // The end of this Studio. What the supervisor had read is done, the rest is lost.
  crash(taken=0){
    this.serve({},taken)
    this.log.connections.delete(this.connection)
    return {file:clone(this.kept),first:this.nextID(),name:this.name,spec:this.spec}
  }
}
const committed=log=>[...log.acts.keys()]

function situation(name,spec,run,log=new Log()){
  const s=new Studio(log,{name,spec})
  s.settle()
  run(s,log)
}
const points=s=>s.ink.drawn().map(m=>m.points[0][0])
const expect=(s,what,got,wanted)=>check(s.name+': '+what,same(got,wanted),got,wanted)
const ai=(log,made)=>{
  log.ai??=log.open('ai')
  const v=log.look(log.ai,false)
  const parts=(made.erase??made.combine)?.map(p=>log.states.get(log.state).places.get(p).handle)
  const answer=log.act({id:'ai'+log.n,op:'act',session:log.ai,delivery:v.view,core:'canvas',by:'ai',
    scene:{value:{scene:{},pending:[]},parts:[v.state]},made:{value:made,...parts?{parts}:{}}})
  for(const c of log.connections)c.follow()
  return answer
}
const aiMark=(log,x)=>ai(log,{points:[[x,1],[x+1,2]],color:'#ca4244',size:3})

situation('situation 1','Draw, quit, open: the same marks, byte for byte',(s,log)=>{
  s.draw(100.123456789,1/3);s.draw(-0,1e-7);s.settle()
  const before=canonical(s.ink.drawn())
  s.do({quit:true})
  const t=new Studio(log,s.crash());t.settle()
  expect(t,'marks',canonical(t.ink.drawn()),before)
})
situation('situation 2','the undo\'s scene has the stroke as pending. Both arrive in order, and nothing is left on the paper',(s,log)=>{
  s.draw();s.undo()
  expect(s,'paper',points(s),[])
  const [stroke,undo]=s.kept
  expect(s,'pending',[undo.undoes,undo.request.scene.value.pending],[stroke.request.id,[stroke.request.id]])
  s.settle()
  expect(s,'order',committed(log),[stroke.request.id,undo.request.id])
  expect(s,'after',[points(s),log.marks(),s.kept,s.ink.saved()],[[],[],[],true])
})
situation('situation 3','A view arrives while a mark is being drawn. The mark goes on, the view is applied under it, and the act names the older view',(s,log)=>{
  const [down,move,more,up]=mark(100,100), older=s.scene().installed.delivery
  s.do(down);s.do(move)
  aiMark(log,7);s.hear()
  expect(s,'under it',points(s),[7,100])
  s.do(more);s.do(up)
  expect(s,'the act',s.kept[0].request.delivery,older)
  check(s.name+': newer view',s.scene().installed.delivery>older)
  s.settle()
  expect(s,'saved',log.marks().length,2)
})
situation('situation 4','each is on the paper all the time, once',s=>{
  for(let i=0;i<10;i++){s.draw(i,i);if(i%3===2){s.serve();s.hear()}}
  expect(s,'before',points(s),[0,1,2,3,4,5,6,7,8,9])
  while(s.toLog.length || s.toPage.length){s.serve();s.hear();expect(s,'during',points(s),[0,1,2,3,4,5,6,7,8,9])}
})
for(const taken of [0,1])for(const undo of [false,true])
  situation(`situation ${undo?6:5}, ${taken?'committed':'not committed'}`,
    'The next start draws it once, whether it had been committed or not'+(undo?'. The same, with an undo waiting for that stroke':''),(s,log)=>{
    s.draw()
    if(undo)s.undo()
    const t=new Studio(log,s.crash(taken))
    t.serve();t.hear(2)
    t.settle()
    expect(t,'paper',[points(t),log.marks().length,t.kept.length,t.tells],[undo?[]:[100],undo?0:1,0,[]])
  })
situation('situation 7','Another actor draws while the page does nothing: it appears',(s,log)=>{
  aiMark(log,7);s.settle()
  expect(s,'paper',points(s),[7])
})
for(const [how,spoil] of [['base',v=>{v.base--}],['handle',v=>{v.handles={}}],
  ['a handle inside a combination',v=>{delete v.handles[Object.values(v.handles).find(h=>h.value.of).parts[0]]}]])
  situation('situation 8, '+how,'A patch arrives with a base that is not installed, or without a handle it needs: a full look, and the right paper',(s,log)=>{
    const {act}=aiMark(log,7), other=aiMark(log,8).act
    if(how!=='a handle inside a combination')s.toPage.length=0
    s.connection.following.clear()
    s.toPage.length=0
    ai(log,{combine:['#'+act,'#'+other],as:'h'})
    const patch=clone(log.look([...s.connection.sessions][0],true,s.scene().installed.delivery))
    spoil(patch)
    const effects=s.do({line:patch})
    check(s.name+': asks',effects.length===1 && effects[0].send.op==='look' && effects[0].send.follow,effects)
    s.settle()
    expect(s,'paper',clone(s.ink.drawn()),clone(log.marks()))
  })
situation('situation 9','Quitting while a stroke is on its way: it is in the log, or in the recovery file',(s,log)=>{
  mark(100,100).slice(0,3).forEach(e=>s.do(e))
  s.do({quit:true})
  s.do({down:[1,1],...view()});s.do({up:true});s.undo()
  expect(s,'kept',s.kept.map(k=>k.request.made.value.points[0]),[[100,100]])
  s.settle()
  expect(s,'log',[log.marks().length,s.kept.length],[1,0])
})
situation('situation 12','Draw, draw, undo, undo, without waiting: nothing is left on the paper or in the state, and nothing was an error',(s,log)=>{
  s.draw(1);s.draw(2);s.undo();expect(s,'first undo',points(s),[1]);s.undo()
  expect(s,'paper',points(s),[])
  s.settle()
  expect(s,'after',[points(s),log.marks(),s.tells,log.acts.size],[[],[],[],4])
})
situation('situation 13','A stroke fails while three made after it are on their way: it leaves the paper and the person is told, the three stay and are saved',(s,log)=>{
  for(const x of [1,2,3,4])s.draw(x)
  s.serve({fail:true});s.hear()
  expect(s,'paper',[points(s),s.tells.length],[[2,3,4],1])
  s.settle()
  expect(s,'saved',[points(s),log.marks().length,s.kept.length],[[2,3,4],3,0])
})
situation('situation 14','The page\'s process dies with a stroke unanswered: Studio saves it and exits, is started again, and the stroke is there once',(s,log)=>{
  s.draw();s.serve()
  const t=new Studio(log,s.crash());t.settle()
  expect(t,'paper',[points(t),log.marks().length],[[100],1])
})
situation('situation 15','Pen down after a stroke was answered and before its view came: the scene names the stroke as pending',s=>{
  s.draw();s.serve();s.hear()
  expect(s,'answered',[s.kept.length,s.ink.saved()],[0,true])
  const id=s.sent.at(-1).id
  s.draw(200)
  expect(s,'pending',s.kept[0].request.scene.value.pending,[id])
  s.settle()
})
situation('situation 16','the request is in the recovery file',(s,log)=>{
  s.draw();s.do({quit:true})
  const m=log.record('command',{})
  s.do({line:{id:s.kept[0].request.id,act:m,unresolved:m}})
  expect(s,'kept',[s.kept.length,s.drops,points(s)],[1,[],[]])
})

situation('a canceled gesture','A canceled gesture leaves nothing',s=>{
  mark(1,1).slice(0,3).forEach(e=>s.do(e));s.do({cancel:true});s.do({up:true})
  expect(s,'nothing',[points(s),s.kept],[[],[]])
})
{
  const s=new Studio(new Log(),{name:'no view yet',spec:'A page without a view yet does not draw'})
  s.draw();s.undo()
  expect(s,'nothing',[points(s),s.kept],[[],[]])
  expect(s,'the look',s.toLog.map(r=>[r.op,r.core,r.follow]),[['look','canvas',true]])
}
situation('order and 32','Requests are sent in the order they were made. At most 32 are sent and unanswered',(s,log)=>{
  for(let i=0;i<40;i++)s.draw(i)
  expect(s,'sent',s.toLog.length,32)
  s.serve();s.hear()
  expect(s,'one more',s.toLog.length,32)
  s.settle()
  expect(s,'log',log.marks().map(m=>m.points[0][0]),[...Array(40).keys()])
})
situation('behind an undo','What was made after an undo that waits, waits behind it',(s,log)=>{
  s.draw(1);s.undo();s.draw(2)
  expect(s,'sent',s.toLog.length,1)
  s.serve();s.hear()
  expect(s,'then',s.toLog.map(r=>r.made?.value.undo??r.made?.value.points[0][0]),[log.acts.get(s.sent.filter(r=>r.op==='act')[0].id).answer.act,2])
  s.settle()
})
situation('busy','If an answer is `busy` the same request is sent again',(s,log)=>{
  s.draw();const first=clone(s.toLog[0])
  s.serve({busy:true});s.hear()
  expect(s,'again',[s.toLog,s.tells,s.kept.length],[[first],[],1])
  s.settle()
  expect(s,'log',log.marks().length,1)
})
situation('an undo of what fails','If that one does not land, the person is told and the undo is dropped',(s,log)=>{
  s.draw();s.undo();s.draw(3)
  s.serve({fail:true});s.hear()
  expect(s,'dropped',[s.kept.length,s.drops.length,s.tells.length,points(s)],[1,2,2,[3]])
  s.settle()
  expect(s,'log',log.acts.size,2)
})
situation('a lost undo','An answer other than success is told to the person, in the page, and what it was about leaves the paper',(s,log)=>{
  s.draw();s.settle()
  const n=[...log.made.keys()][0]
  s.undo()
  ai(log,{erase:['#'+n]})
  s.settle()
  expect(s,'told',[s.tells.length,points(s),s.kept.length],[1,[],0])
})
situation('an undo that is an error','what it was about leaves the paper',s=>{
  s.draw();s.settle();s.undo()
  expect(s,'taken away',points(s),[])
  s.do({line:{id:s.toLog.shift().id,error:'no'}})
  expect(s,'back',[points(s),s.tells.length],[[100],1])
})
situation('old views','A view of another session, or whose delivery id is not above the installed one\'s, is ignored',(s,log)=>{
  aiMark(log,7);const old=clone(s.toPage[0]);s.settle();aiMark(log,8);s.settle()
  expect(s,'old',[s.do({line:old}),points(s)],[[],[7,8]])
  const other=clone(log.look(log.open('human'),true))
  expect(s,'other session',[s.do({line:{...other,places:[]}}),points(s)],[[],[7,8]])
})
situation('undo is about own marks','It is about the last mark on the paper, in the order they are drawn, that is this actor\'s',(s,log)=>{
  s.undo();expect(s,'nothing to undo',s.effects,[])
  s.draw(1);s.settle();aiMark(log,7);s.settle()
  s.undo()
  expect(s,'paper',[points(s),clone(s.ink.last()??null)],[[7],null])
  s.settle()
  expect(s,'log',log.marks().length,1)
})
situation('too long','A mark that would make a line longer than the limit is not sent: the page says so, and it never becomes pending',s=>{
  s.name=undefined   // recorded below, in short
  s.do({down:[0,0],...view()})
  const many=300000
  for(let i=0;i<many;i++)s.ink.on({move:[i+1/3,i+1/3]})
  const effects=s.ink.on({up:true})
  write({case:'too long',function:'Ink.on',input:{down:[0,0],...view(),then:`${many} moves [i+1/3,i+1/3], then up`},output:effects,
    spec:'A mark that would make a line longer than the limit is not sent: the page says so, and it never becomes pending'})
  check('too long',effects.length===2 && effects[0].tell && effects[1].paint && !s.ink.drawn().length && s.ink.saved(),effects)
})
situation('ping','now and then `{"ping": number}`, which its page answers',s=>{
  expect(s,'pong',s.do({line:{ping:7}}),[{send:{op:'pong',ping:7}}])
})
situation('frozen scene','It is not touched again, whatever arrives, and however often the act is sent',(s,log)=>{
  s.draw(1);s.do({down:[5,5],...view()});s.settle();aiMark(log,7);s.settle()
  s.do({up:true})
  const request=clone(s.kept[0].request)
  expect(s,'pending',request.scene.value.pending.length,1)
  s.serve({busy:true});s.hear();s.serve({busy:true});s.hear()
  expect(s,'again',s.toLog,[request])
  s.settle()
})
situation('unresolved','The request is put aside, with every undo that waits for it: the person is told, it leaves the paper and `pending`, and it is not dropped. Nothing waits behind it',(s,log)=>{
  s.draw(1);s.undo();s.draw(3)
  const before=clone(s.kept.slice(0,2))
  s.serve({open:true});s.hear()
  expect(s,'aside',[s.kept.slice(0,2),s.drops,s.tells.length,points(s),s.ink.aside(),s.ink.saved()],[before,[],1,[3],2,false])
  s.settle();s.draw(4)
  expect(s,'not in pending',s.kept[2].request.scene.value.pending,[])
  s.settle()
  expect(s,'the others',[points(s),s.kept,log.marks().length,s.ink.aside(),s.ink.saved()],[[3,4],before,2,2,true])
  const t=new Studio(log,s.crash());t.settle()
  expect(t,'still open at the next start',[t.kept,t.tells.length,t.ink.aside()],[before,1,2])
  log.finish()
  const u=new Studio(log,t.crash());u.settle()
  expect(u,'failed at the one after',[u.kept,u.tells.length,points(u),u.ink.aside()],[[],2,[3,4],0])
})
situation('from the file: unresolved','One that is `unresolved` stays in the file and is said to be so. An undo that waits for one that is `unresolved` stays too, as it is',(s,log)=>{
  s.draw(1);s.undo();s.draw(3)
  const t=new Studio(log,s.crash());t.serve();t.hear()
  t.toLog=t.toLog.filter(r=>r.op!=='act')
  t.do({line:{id:t.kept[0].request.id,act:99,unresolved:99}})
  t.settle()
  expect(t,'stays',[t.kept.map(k=>!!k.undoes),t.tells.length,t.ink.saved(),t.ink.aside(),points(t)],[[false,true],1,true,2,[3]])
  t.draw(4);t.settle()
  expect(t,'new ones go on',points(t),[3,4])
})
situation('from the file: an error','A request that was answered in any way, an error too, is finished, and errors and losses are told to the person',(s,log)=>{
  s.draw(1)
  const t=new Studio(log,s.crash());t.serve();t.hear()
  t.do({line:{id:t.toLog.pop().id,error:'no'}});t.settle()
  expect(t,'told',[t.tells.length,t.kept.length,points(t)],[1,0,[]])
})
situation('from the file: after the first view','On start, after the first view, the requests in the file are sent in order, exactly as they are',(s,log)=>{
  s.draw(1);s.draw(2);s.undo()
  const {file,...rest}=s.crash(), t=new Studio(log,{file,...rest})
  expect(t,'not before',t.toLog.map(r=>r.op),['look'])
  t.serve();t.hear();t.serve()
  expect(t,'as they are',[t.toLog,points(t)],[[file[0].request,file[1].request],[]])
  t.settle()
  expect(t,'after',points(t),[1])
})

// A sentence that can be read in two ways, each on the same input.
function readings(name,spec,run,choices){
  const log=new Log(), s=new Studio(log,{name:undefined})
  s.settle()
  const t=run(s,log)??s
  const input=t.history.map(h=>h.event)
  for(const [reading,choice] of Object.entries(choices)){
    const {drawn,saved}=slow(t.history,{...ours,...choice})
    write({case:name,function:'slow: '+reading,input,output:{drawn,saved},spec})
  }
  write({case:name,function:'Ink, which was built as: '+Object.keys(choices)[0],input,output:{drawn:t.ink.drawn(),saved:t.ink.saved()},spec})
}
readings('an undo from the file, before its answer','A request from the recovery file is not drawn while it has no answer',
  (s,log)=>{s.draw();s.settle();s.undo();const t=new Studio(log,{...s.crash(),name:undefined});t.serve();t.hear();return t},
  {'it takes its mark away at once':{undoFromFile:'takes'},'it does nothing before its answer':{undoFromFile:'waits'}})

// Random work: this actor, others, a second connection of this actor, failures, crashes.
for(let seed=1;seed<=seeds;seed++){
  let x=seed*2654435761>>>0
  const random=n=>{x^=x<<13;x>>>=0;x^=x>>>17;x^=x<<5;x>>>=0;return x%n}
  const log=new Log(), told=[], everMade=new Map(), differences=[]
  let s=new Studio(log), crashes=0
  const follow=t=>{t.differences=differences;return t}
  follow(s)
  const before=failed
  for(let step=0;step<steps;step++){
    const roll=random(100), pick=list=>list[random(list.length)]
    if(roll<22)s.hear()
    else if(roll<44)s.serve({busy:!random(12),fail:!random(15),open:!random(20)})
    else if(roll<54)s.do({down:[random(5),random(5)],...view()})
    else if(roll<66)s.do({move:[random(500),random(500)]})
    else if(roll<77)s.do({up:true})
    else if(roll<79)s.do({cancel:true})
    else if(roll<87)s.undo()
    else if(roll<90)aiMark(log,random(50))
    else if(roll<93){
      const names=[...log.states.get(log.state).places.keys()].filter(p=>p[0]==='#')
      if(names.length>1)ai(log,random(2)?{erase:[pick(names)]}:{combine:names.slice(0,2),as:'w'})
    }else if(roll<94){
      const mine=[...log.made].filter(([,m])=>m.by==='ai').map(([n])=>n)
      if(mine.length)ai(log,{undo:pick(mine)})
    }else if(roll<96){
      const at=s.toPage.findIndex(l=>l.view && l.base)
      if(at>=0){if(random(2))s.toPage[at].base--;else s.toPage[at].handles={}}
    }else if(roll<97 && s.history.length>40){
      crashes++
      told.push(...s.tells)
      for(const k of s.kept)everMade.set(k.request.id,k)
      s=follow(new Studio(log,{...s.crash(random(4)),name:undefined}))
    }
    for(const k of s.kept)everMade.set(k.request.id,k)
    const waiting=s.sent.filter(r=>r.op==='act').map(r=>r.id).filter(id=>s.kept.some(k=>k.request.id===id))
    check('at most 32',new Set(waiting).size<=32,seed,step)
    if(failed-before>5)break
  }
  s.do({up:true})
  for(const k of s.kept)everMade.set(k.request.id,k)
  s.settle()
  told.push(...s.tells)
  const open=id=>log.acts.get(id)?.answer.unresolved!==undefined
  check('what was put aside is what is kept',s.ink.aside()===s.kept.length,seed,s.ink.aside(),s.kept)
  check('only what is open is kept',s.kept.every(k=>open(k.undoes??k.request.id)),seed,s.kept)
  check('ends as the log, with some put aside',same(clone(s.ink.drawn()),clone(log.marks())),seed)
  log.finish()
  s=follow(new Studio(log,{...s.crash(),name:undefined}))
  s.settle()
  told.push(...s.tells)
  check('ends as the log',same(clone(s.ink.drawn()),clone(log.marks())),seed,s.ink.drawn().length,log.marks().length)
  check('all saved',s.ink.saved() && !s.kept.length,seed,s.kept)
  const nowhere=[...everMade.keys()].filter(id=>!log.acts.has(id)).length
  check('told of each that is not in the log',told.length>=nowhere,seed,{told:told.length,nowhere})
  write({case:'random',function:'Ink against slow-ink.js',input:{seed,steps,stepsDone:steps},
    output:{differences,failures:failed-before,made:everMade.size,crashes,told:told.length,inLog:log.acts.size,marks:log.marks().length},
    spec:'It is wrong if something is drawn twice, vanishes for a moment while it is being saved, or is there twice after a retry'})
}
runs.end(()=>{
  console.log(failed?failed+' failed':'nothing failed')
  process.exit(failed?1:0)
})
