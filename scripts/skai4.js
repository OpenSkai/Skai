'use strict'
// What skai4-launcher.sh and skai4-studio.sh do with their copy of the app:
//   node scripts/skai4.js launcher|studio COPY.app FOLDER
// FOLDER gets `data` (log and recovery file), `check` (how this talks to Studio, see
// InkCheck.swift), pictures, marks, and runs.jsonl. Everything that is killed is killed by
// a process id that belongs to a program inside COPY.app, or to a page that Studio named.
const fs=require('fs'), path=require('path')
const {spawn,execFileSync,spawnSync}=require('child_process')
const [what,app,out]=process.argv.slice(2)
const programs=path.join(app,'Contents/MacOS'), data=path.join(out,'data'), check=path.join(out,'check')
const recovery=path.join(data,'recovery.json')
fs.mkdirSync(data,{recursive:true})
fs.mkdirSync(check,{recursive:true})
for(const f of ['do.jsonl','did.jsonl'])fs.writeFileSync(path.join(check,f),'')
const began=Date.now()
const sleep=ms=>new Promise(done=>setTimeout(done,ms))
let failures=0

function record(name,fn,input,output,spec){
  fs.appendFileSync(path.join(out,'runs.jsonl'),JSON.stringify({case:name,function:fn,input,output,spec})+'\n')
}
function expect(name,ok,shown=''){
  if(!ok)failures++
  console.log(((Date.now()-began)/1000).toFixed(1).padStart(5),ok?'ok    ':'FAILED',name,ok?'':JSON.stringify(shown)?.slice(0,1000))
}
async function until(what,condition,seconds=15){
  for(const end=Date.now()+seconds*1000;Date.now()<end;await sleep(20)){
    const got=await condition()
    if(got)return got
  }
  throw Error('Waited in vain: '+what)
}

// Processes of the copy, as [{pid, program}]. The supervisor runs its cores in a second
// skai3, the worker, and starts another when that ends. Only its argument tells them apart.
// Foundation leaves /private out of a path.
const plain=p=>p.replace(/^\/private(?=\/(tmp|var)\/)/,'')
function running(){
  const {stdout}=spawnSync('/usr/bin/pgrep',['-fl',plain(programs)+'/'],{encoding:'utf8'})
  return stdout.split('\n').filter(Boolean).map(line=>{
    const [,pid,command]=line.match(/^(\d+) (.*)$/)
    const name=['Skai Pencils','skai3','Studio'].find(p=>plain(command).startsWith(plain(path.join(programs,p))))
    return {pid:+pid,program:name==='skai3' && / worker$/.test(command)?'worker':name}
  }).filter(p=>p.program)
}
const alive=pid=>{try{process.kill(pid,0);return true}catch{return false}}
const gone=(seconds=15)=>until('nothing runs any more',()=>!running().length && !pids.some(alive),seconds)
const pids=[]   // every process that was seen, for the end
const program=name=>running().filter(p=>p.program===name)
const names=()=>running().map(p=>p.program).sort()
const supervised=['Studio','skai3','worker'], opened=['Skai Pencils',...supervised]
const exactly=wanted=>String(names())===String(wanted)
// One of each of `wanted` and nothing else.
async function everything(wanted){
  await until('these processes: '+wanted,()=>exactly(wanted)).catch(error=>{throw Error(error.message+'. There were: '+names())})
  for(const {pid} of running())if(!pids.includes(pid))pids.push(pid)
}

// Studio does what is asked in the window, one thing after the other.
const did=()=>fs.readFileSync(path.join(check,'did.jsonl'),'utf8').split('\n').slice(0,-1).map(l=>JSON.parse(l))
let asked=0
function ask(command){
  fs.appendFileSync(path.join(check,'do.jsonl'),JSON.stringify(command)+'\n')
  return ++asked
}
async function tell(command,seconds){
  const n=ask(command), done=await until(JSON.stringify(command).slice(0,200),()=>did().find(d=>d.n===n),seconds)
  if(done.error)throw Error(done.error)
  return done.value
}
const js=source=>tell({js:source})
// The page is `hidden` if its window is covered or the screen is locked. It gets no frames, and then nothing that moves comes to its end.
const page=(condition,seconds)=>until(condition,()=>js(`!!(${condition})`),seconds)
  .catch(async error=>{throw Error(error.message+'. The page is '+await js('document.visibilityState').catch(()=>'not answering'))})
async function up(after=0){   // the next Studio, after `after` of them
  const studio=await until('Studio is up',()=>did().filter(d=>d.up)[after])
  pids.push(studio.pid)
  return studio
}
const ups=()=>did().filter(d=>d.up).length
const wave=(x,y,n=40)=>Array.from({length:n},(_,i)=>[x+i*5.25,y+28*Math.sin(i/4)])

// ---------------------------------------------------------------------------------------
async function launcher(){
  // Without LaunchServices, for where `open` cannot be used. It leaves out what needs it.
  const direct=!!process.env.SKAI4_DIRECT
  const flags=['-InkCheck',check,'-NoticeSeconds','2']
  let child, status
  function run(){
    status=undefined
    child=spawn(path.join(programs,'Skai Pencils'),flags,{stdio:'ignore'})
    child.on('exit',(code,signal)=>{status=signal??code})
  }
  const open=()=>direct?run():execFileSync('/usr/bin/open',[app,'--args',...flags])
  const focused=()=>until('its window is in front',async()=>{
    const w=await tell({window:true})
    return w.active && w.key && !w.minimized && w.regular && w
  }).catch(async()=>tell({window:true}))
  const inFront=w=>!!(w.active && w.key && !w.minimized && w.regular)
  function icons(){
    const id=execFileSync('/usr/bin/plutil',['-extract','CFBundleIdentifier','raw',path.join(app,'Contents/Info.plist')],{encoding:'utf8'}).trim()
    return execFileSync('/usr/bin/lsappinfo',['list'],{encoding:'utf8'}).split(/\n(?=\s*\d+\) )/)
      .filter(entry=>entry.includes(`"${id}"`)).map(entry=>entry.match(/type="(\w+)"/)?.[1])
  }

  open()
  await up()
  await everything(opened)
  record('opened: processes','pgrep',{open:app},{running:names()},'All cores run in one other process, a worker')
  expect('opened: launcher, supervisor, its worker and Studio, one of each',exactly(opened),names())
  let w=await focused()
  record('opened','window',{open:app},w,'the window comes to the front')
  expect('the window is in front',inFront(w),w)
  const kinds=icons()
  record('one icon','lsappinfo list',{},kinds,'There is one icon in the Dock')
  expect('one icon in the Dock',kinds.filter(k=>k==='Foreground').length===1,kinds)
  expect('the log is the copy\'s own',fs.existsSync(path.join(data,'canvas-v2.log')))

  if(!direct){
    await tell({minimize:true})
    await until('minimized',async()=>(await tell({window:true})).minimized)
    execFileSync('/usr/bin/open',[app])
    w=await focused()
    record('opened again','window',{open:app},w,'Opening the app again while it runs brings the same window forward')
    expect('opened again: the same window comes forward',inFront(w) && ups()===1,w)
    expect('opened again: nothing new runs',exactly(opened),names())
  }
  // A second launcher.
  await tell({minimize:true})
  await until('minimized',async()=>(await tell({window:true})).minimized)
  const second=direct?spawnSync(path.join(programs,'Skai Pencils'),flags,{timeout:10000}):
    spawnSync('/usr/bin/open',['-n','-W',app,'--args',...flags],{timeout:10000})
  await sleep(800)
  w=await tell({window:true})
  record('a second launcher','Launcher',{},{status:second.status,window:w,running:names()},'Opening the app again while it runs brings the same window forward')
  expect('a second launcher ends and starts nothing',second.status===0 && exactly(opened) && ups()===1,[second.status,names()])
  expect('a second launcher brings the window back',!w.minimized,w)

  ask({key:'q'})
  await gone()
  record('Cmd-Q','keyDown',{key:'q',command:true},{running:names(),status},'Cmd-Q quits')
  expect('Cmd-Q quits, and nothing runs any more',true)

  if(!direct){
    const before=ups()
    open()
    const {pid}=await up(before)
    await everything(opened)
    process.kill(pid,'SIGKILL')
    await up(before+1)
    w=await focused()
    record('opened, Studio is killed','window',{},{window:w,running:names()},'After any way of ending, a program that was started is still running')
    expect('opened, Studio is killed: another one is there, in front',inFront(w) && exactly(opened),[w,names()])
    process.kill(program('skai3')[0].pid,'SIGKILL')
    await gone()
    record('opened, the supervisor is killed','processes',{},{running:names()},'After any way of ending, a program that was started is still running')
    expect('opened, the supervisor is killed: nothing runs any more',true)
  }

  // As the Dock's menu and a logout do: an Apple event.
  const quitEvent=pid=>execFileSync('/usr/bin/osascript',['-l','JavaScript','-e',
    `ObjC.import('AppKit');$.NSRunningApplication.runningApplicationWithProcessIdentifier(${+pid}).terminate`],{timeout:10000})

  // The exit status is that of the supervisor, which only a parent is told.
  const statusOf=async(name,wanted,end)=>{
    const before=ups()
    run()
    await up(before)
    await everything(opened)
    await end(before)
    await gone(20)
    await until('the launcher has ended',()=>status!==undefined)
    record(name,'Launcher, exit status',{},{status,running:names()},'the exit status of the supervisor says how it went')
    expect(`${name}: status ${wanted}, and nothing runs any more`,status===wanted,status)
  }
  await statusOf('Studio gets a quit event',0,()=>ask({quitEvent:true}))
  expect('it was an Apple event',did().filter(d=>d.quits).at(-1).quits==='for an Apple event')
  if(!direct)await statusOf('the launcher gets a quit event',0,()=>quitEvent(child.pid))
  await statusOf('the launcher is asked to end',0,()=>process.kill(child.pid,'SIGTERM'))
  await statusOf('the supervisor is killed',128+9,()=>process.kill(program('skai3')[0].pid,'SIGKILL'))
  await statusOf('Studio is killed four times',1,async before=>{
    for(let i=0;i<4;i++){
      const {pid}=await up(before+i)
      process.kill(pid,'SIGKILL')
      if(i<3)await up(before+i+1)
    }
  })
}

// ---------------------------------------------------------------------------------------
async function studio(){
  const stderr=fs.openSync(path.join(out,'skai3.stderr'),'a')
  let skai3, status, answers
  async function start(){
    const before=ups()
    status=undefined
    answers=[]
    skai3=spawn(path.join(programs,'skai3'),['-log',path.join(data,'canvas-v2.log'),
      '-grants',path.join(app,'Contents/Resources/grants.json'),'-studio',path.join(programs,'Studio'),
      '-Recovery',recovery,'-InkCheck',check,'-NoticeSeconds','2'],{stdio:['pipe','pipe',stderr]})
    pids.push(skai3.pid)
    skai3.on('exit',(code,signal)=>{status=signal??code})
    let rest=''
    skai3.stdout.on('data',chunk=>{
      const lines=(rest+chunk).split('\n')
      rest=lines.pop()
      answers.push(...lines.map(l=>JSON.parse(l)))
    })
    skai3.stdin.on('error',()=>{})
    await ready(before)
  }
  async function ready(before){
    await up(before)
    await everything(supervised)
    await page('inkRules && inkRules.saved() && active && inkStatus')
    await openPaper()
  }
  // Also notes where the pointer was in each stroke, in the window.
  async function openPaper(){
    await page('active')
    await js(`
      window.penStrokes=[];window.penDown=false
      addEventListener('pointerdown',e=>{penDown=true;penStrokes.push([[e.clientX,e.clientY]])},true)
      addEventListener('pointermove',e=>{if(penDown)penStrokes.at(-1).push([e.clientX,e.clientY])},true)
      for(const end of ['pointerup','pointercancel'])addEventListener(end,()=>{penDown=false},true)
      openPaper();true`)
    await page('cover.hidden')
  }
  // The person's own mouse moves the pen too. Points may be left out when the page is busy,
  // so a jump is only strange if it begins or ends where the script did not go.
  const asked=[]
  const far=(a,b)=>Math.hypot(a[0]-b[0],a[1]-b[1])
  async function strangeJumps(){
    const known=p=>asked.some(q=>far(p,q)<1.5)
    return JSON.parse(await js('JSON.stringify(penStrokes)')).flatMap(points=>points.slice(1).map((p,i)=>[points[i],p]))
      .filter(([a,b])=>far(a,b)>60 && !(known(a) && known(b)))
  }
  async function onlyOurs(){
    const [jump]=await strangeJumps()
    if(jump)throw Error('The real mouse got in: a stroke jumps from '+jump.join(' to ')+', where the script did not go. Leave the mouse alone and run it again')
  }
  let asks=0
  async function outside(request){
    const id='outside'+asks++
    skai3.stdin.write(JSON.stringify({id,...request})+'\n')
    const answer=await until('an answer on stdout',()=>answers.find(a=>a.id===id))
    if(answer.error)throw Error(answer.error)
    return answer
  }
  const ended=async(seconds=20)=>{
    await until('the supervisor has ended',()=>status!==undefined,seconds)
    await gone(seconds)
    return status
  }
  const settled=n=>page(`marks.length===${n} && inkRules.saved() && !drag`).finally(onlyOurs)
  const marks=async()=>JSON.parse(await js('JSON.stringify(marks.map(({points,color,size})=>({points,color,size})))'))
  // The same view and the same pencil every time, since the tray is on the canvas too. The
  // texture, which is random, is not.
  async function save(name){
    await js('X=211.5;Y=97.25;scale=1.37;color=blue;size=4;clickTool=false;refresh();true')
    await page('!dirty && !frame')
    const all=JSON.stringify(await marks())
    const pixels=Buffer.from((await js('baseCanvas.toDataURL()')).slice(22),'base64')
    fs.writeFileSync(path.join(out,name+'.marks.json'),all)
    fs.writeFileSync(path.join(out,name+'.canvas.png'),pixels)
    await tell({picture:path.join(out,name+'.window.png')})
    return {all,pixels}
  }
  const same=(name,a,b)=>{
    record(name,'marks and pixels',{before:JSON.parse(a.all)},{after:JSON.parse(b.all),samePixels:a.pixels.equals(b.pixels)},
      'the same marks, byte for byte, and the same pixels')
    expect(name+': the same marks',a.all===b.all)
    expect(name+': the same pixels',a.pixels.equals(b.pixels))
  }
  // `atOnce`: what comes next must not wait, so `settled` looks for the real mouse.
  async function draw(strokes,{atOnce,...more}={}){
    asked.push(...strokes.flat())
    await tell({draw:strokes,...more},30)
    if(!atOnce)await onlyOurs()
  }
  const kept=(file=recovery)=>fs.existsSync(file)?JSON.parse(fs.readFileSync(file,'utf8')).requests:[]
  const notices=()=>did().filter(d=>d.notice).map(d=>d.notice)

  // Without a supervisor.
  {
    const alone=spawn(path.join(programs,'Studio'),['-InkCheck',check],{stdio:'ignore'})
    pids.push(alone.pid)
    let code
    alone.on('exit',(c,s)=>{code=s??c})
    const {supervised:said}=await up()
    await openPaper()
    await draw([wave(120,200),wave(120,300)])
    await page('marks.length===2')
    await js('command("/undo");true')
    const left=(await marks()).length, rules=await js('typeof inkRules')
    ask({quit:true})
    await until('it has quit',()=>code!==undefined)
    record('without a supervisor','Studio',{draw:2,undo:1},{marks:left,inkRules:rules,exit:code},'Run without a supervisor, `Studio` is what it was')
    expect('without a supervisor: draws, undoes and quits by itself',!said && left===1 && rules==='undefined' && code===0,[said,left,rules,code])
  }

  await start()
  await js(`
    window.took={};window.counts=[];window.gaps=[];window.last=0
    const plain=inkRules.on
    inkRules.on=event=>{
      const t=performance.now(), effects=plain(event), line=event.line
      for(const {keep} of effects)if(event.up && keep)took[keep.request.id]={up:t}
      const about=line && took[line.id]
      if(about && line.act && !about.answer){about.answer=t;about.act=line.act}
      if(line?.view)for(const a of Object.values(took))if(!a.shown && line.mine.includes(a.act))a.shown=t
      counts.push(inkRules.drawn().length)
      return effects
    }
    requestAnimationFrame(function f(t){if(last && drag)gaps.push(t-last);last=t;requestAnimationFrame(f)})
    color=blue;size=4;refresh();true`)
  await draw([wave(120,200)])
  await js(`color=red;command('/size 9');X-=33.3;Y+=12.7;zoom(400,300,.73);true`)
  await draw([wave(180,330)])
  await js(`color=green;command('/size 3');zoom(500,300,2.1);true`)
  await draw([wave(300,420),[[620,250]]])
  const inside=await tell({window:true})
  record('descriptors','fcntl F_GETFD of 3 and 4, and getenv',{},inside,'Studio marks descriptors 3 and 4 close-on-exec before it starts anything')
  expect('descriptors 3 and 4 are close-on-exec',String(inside.closedOnExec)==='1,1' && !inside.saysSupervised,inside)
  await settled(4)
  expect('a tap has two points',(await marks())[3].points.length===2)
  await draw([[[500,200],[540,260]]],{hold:true})
  await page('marks.length===5')
  // As if the real mouse had moved. The stroke is canceled, so nothing of it stays.
  await js(`paper.dispatchEvent(new PointerEvent('pointermove',{pointerId:1,bubbles:true,clientX:300,clientY:500}));true`)
  const strange=await strangeJumps()
  record('the real mouse','strangeJumps',{asked:[[500,200],[540,260]],moved:[300,500]},strange,'')
  expect('a jump that the script did not ask for is noticed',strange.length===1 && String(strange[0][1])==='300,500',strange)
  await js('penStrokes.pop();true')
  await js(`paper.dispatchEvent(new PointerEvent('pointercancel',{pointerId:1}));true`)
  await tell({release:[540,260]})
  await settled(4)
  expect('a canceled gesture leaves nothing',(await marks()).length===4)
  await js('color=plum;zoom(500,300,1);counts=[];true')
  await draw(Array.from({length:20},(_,i)=>wave(150+i%5*30,250+i*12,12)),{pace:1})
  await settled(24)
  const counts=JSON.parse(await js('JSON.stringify(counts)'))
  record('situation 4','marks on the paper after each event',{strokes:20},counts,'each is on the paper all the time, once')
  expect('twenty fast strokes: each is there all the time, once',counts.every((c,i)=>!i || c>=counts[i-1]) && counts.at(-1)===24,counts)

  const timed=JSON.parse(await js(`(()=>{const s=a=>[...a].sort((x,y)=>x-y),q=(a,p)=>+s(a)[Math.floor((a.length-1)*p)].toFixed(1)
    const all=Object.values(took),of=a=>({median:q(a,.5),p95:q(a,.95)})
    return JSON.stringify({strokes:all.length,penUpToAnswer:of(all.map(a=>a.answer-a.up)),penUpToInstalled:of(all.filter(a=>a.shown).map(a=>a.shown-a.up)),
      frameWhileDrawing:{frames:gaps.length,...of(gaps)}})})()`))
  record('milliseconds','pen up to answer and to installed view',{strokes:timed.strokes},timed,'')
  console.log('Milliseconds',JSON.stringify(timed))

  // Situation 2 and 12: without waiting.
  await draw([wave(200,300)],{pace:1,atOnce:true})
  await js(`command('/undo');true`)
  await settled(24)
  await draw([wave(200,300),wave(220,350)],{pace:1,atOnce:true})
  await js(`command('/undo');command('/undo');true`)
  await settled(24)
  expect('draw, undo and draw, draw, undo, undo at once: nothing is left',(await marks()).length===24)

  // Situations 3 and 7: somebody else draws, while this page does nothing and while it draws.
  const {session}=await outside({op:'open',by:'ai'})
  const other=async x=>{
    const look=await outside({op:'look',session,core:'canvas'})
    return outside({op:'act',session,delivery:look.view,core:'canvas',by:'ai',
      scene:{value:{scene:{view:null,brush:null},pending:[]},parts:[look.state]},
      made:{value:{points:[[x,10],[x+80,60]],color:'#ca4244',size:5}}})
  }
  await other(10)
  await settled(25)
  expect('another actor draws: it appears',(await marks())[24].points[0][0]===10)
  await draw([wave(250,300)],{hold:true})
  await other(20)
  await page('marks.length===27 && drag')
  expect('and under the mark that is being drawn',(await marks())[25].points[0][0]===20)
  await tell({release:wave(250,300).at(-1)})
  await settled(27)
  const first=await save('drawn')
  ask({quit:true})
  expect('quit: status 0, nothing runs any more',await ended()===0,status)
  expect('quit: no recovery file',!kept().length)

  // Situation 1, undo, and 5: the supervisor is stopped first, so it cannot answer.
  await start()
  await settled(27)
  same('situation 1',first,await save('reopened'))
  await js(`input.dispatchEvent(new KeyboardEvent('keydown',{key:'z',metaKey:true,cancelable:true}));command('/undo');true`)
  await settled(25)
  expect('two undos take away this actor\'s last marks',(await marks()).filter(m=>m.color==='#ca4244' && m.size===5).length===2)
  const undone=await save('undone')
  const killed=async(name,then,file=recovery)=>{
    const told=notices().length
    process.kill(skai3.pid,'SIGSTOP')
    await draw([wave(300,350)])
    if(then)await js(then)
    process.kill(skai3.pid,'SIGKILL')
    await ended()
    const requests=kept(file)
    record(name,'recovery file and notice',{killed:'supervisor'},{file:requests,told:notices().slice(told)},'Studio saves it, says so, and closes')
    expect(name+': it is in the recovery file, and the person was told',requests.length===(then?2:1) && notices().length===told+1,requests)
  }
  await killed('situation 5')

  await start()
  await settled(26)
  expect('situation 5: it is there once, and the file is gone',(await marks()).length===26 && !fs.existsSync(recovery))
  const once=await save('recovered')
  await killed('situation 6',`command('/undo');true`)

  // Situation 6, a crash of Studio, and 14.
  await start()
  await settled(26)
  same('situation 6',once,await save('after-undo'))
  let before=ups()
  process.kill(program('Studio')[0].pid,'SIGKILL')
  await ready(before)
  await settled(26)
  expect('Studio is killed: it is started again with the same marks',JSON.stringify(await marks())===once.all)
  const pagePid=await tell({page:true})
  before=ups()
  process.kill(skai3.pid,'SIGSTOP')
  await draw([wave(320,380)])
  try{process.kill(pagePid,'SIGKILL')}catch(error){
    console.log('      The page\'s process cannot be killed from here ('+error.code+'), so WebKit is asked to end it')
    ask({pageDies:true})
  }
  await until('the recovery file',()=>kept().length===1)
  process.kill(skai3.pid,'SIGCONT')
  await ready(before)
  await settled(27)
  expect('situation 14: the page dies, and the stroke is there once',(await marks()).length===27)
  // Situation 9: the pen is still down.
  await draw([wave(200,440)],{hold:true})
  ask({quit:true})
  expect('quit while drawing: status 0',await ended()===0,status)

  // Situation 10.
  await start()
  await settled(28)
  expect('situation 9: the mark is there once',(await marks()).length===28)
  process.kill(skai3.pid,'SIGSTOP')
  await draw([wave(200,460)])
  fs.chmodSync(data,0o500)
  const told=notices().length
  ask({quit:true})
  await until('the notice',()=>notices().length>told)
  process.kill(skai3.pid,'SIGCONT')
  const last=await ended()
  fs.chmodSync(data,0o700)
  record('situation 10','notice',{recovery:'cannot be written'},{told:notices().slice(told),status:last},'The recovery file cannot be written: the person is told')
  expect('situation 10: the person is told, and the status is 1',/not saved/.test(notices().at(-1)) && last===1,[notices().at(-1),last])

  // Situation 16: the supervisor takes longer than Studio waits.
  await start()
  await settled(29)
  before=ups()
  process.kill(skai3.pid,'SIGSTOP')
  await draw([wave(200,480)])
  ask({quit:true})
  await until('the recovery file',()=>kept().length===1)
  process.kill(skai3.pid,'SIGCONT')
  const slow=await ended()
  record('situation 16','recovery file',{},{file:kept(),status:slow,started:ups()-before},'Studio exits, is not started again, and the request is in the recovery file')
  expect('situation 16: it ends with 0, is not started again, and the stroke is in the file',slow===0 && ups()===before && kept().length===1,[slow,ups()-before])
  await start()
  await settled(30)
  expect('situation 16: the stroke is there once',(await marks()).length===30 && !fs.existsSync(recovery))

  // A mark that is not made of numbers. No mouse can draw it: a gesture is begun and ended
  // through happened(), and its points are changed in place between the two. The request is
  // made, kept, sent and dropped as any other.
  const bad='"points":[[null,1],[2,3]]', words=await js('entries.length')
  await js(`
    happened({down:[0,1],...inkView()})
    {const [a,b]=inkRules.drawn().at(-1).points;a[0]=null;b[0]=2;b[1]=3}
    happened({up:true});true`)
  await page(`entries.length>${words} && inkRules.saved()`)
  await settled(30)
  const said=JSON.parse(await js(`JSON.stringify(entries.slice(${words}).map(e=>e.text))`))
  const corner=await js('inkStatus.textContent')
  ask({quit:true})
  const badEnd=await ended()
  const inLog=fs.readFileSync(path.join(data,'canvas-v2.log'),'utf8').split('\n').filter(line=>line.includes(bad))
  record('a point that is not a number','page, Swift, pipe and engine',{points:[[null,1],[2,3]],bypassed:'the mouse, and the coordinates of down and move'},
    {told:said,corner,status:badEnd,recoveryFile:fs.existsSync(recovery),log:inLog},'A mark with [[null,1],[2,3]] goes all the way to the core, which refuses it')
  expect('a point that is not a number: the person is told once that it was not saved',said.length===1 && /not saved/.test(said[0]),said)
  expect('a point that is not a number: the log has null',inLog.length>0)
  expect('a point that is not a number: nothing is left in the recovery file, status 0',!fs.existsSync(recovery) && badEnd===0,badEnd)

  // The supervisor and Studio are killed at once. Nobody is left who could write anything.
  const bothKilled=async()=>{
    const [{pid}]=program('Studio')
    process.kill(skai3.pid,'SIGKILL')
    process.kill(pid,'SIGKILL')
    await ended()
    return {running:names(),recoveryFile:fs.existsSync(recovery)}
  }
  const promised='What was answered is there once. A stroke on its way is there whole, once, or not at all'
  await start()
  await settled(30)
  await draw([wave(200,240)])
  await settled(31)
  const answered=JSON.stringify(await marks())
  let left=await bothKilled()
  await start()
  await settled(31)
  let now=JSON.stringify(await marks())
  record('both are killed, all was answered','marks',{marks:JSON.parse(answered)},{...left,marks:JSON.parse(now)},promised)
  expect('both are killed, all was answered: nothing runs, and the same marks are there',!left.running.length && now===answered,left)

  process.kill(skai3.pid,'SIGSTOP')
  await draw([wave(200,260)])
  const drawn=JSON.stringify(await marks())
  left=await bothKilled()
  await start()
  await page('marks.length>=31')
  now=JSON.stringify(await marks())
  const became=now===drawn?'there whole, once':now===answered?'not there':'something else'
  record('both are killed, a stroke is on its way','marks',{marks:JSON.parse(drawn)},{...left,stroke:became,marks:JSON.parse(now)},promised)
  expect(`both are killed, a stroke is on its way: nothing runs, and the stroke is ${became}`,!left.running.length && became!=='something else',left)
  const all=JSON.parse(now).length
  ask({quit:true})
  await ended()

  // A recovery file of another log is left alone, and ours has another name.
  const theirs=JSON.stringify({version:1,log:'0'.repeat(32),actor:'human',requests:[{request:{id:'theirs'}}]})
  const second=path.join(data,'recovery-2.json')
  fs.writeFileSync(recovery,theirs)
  await start()
  await page(`entries.some(e=>e.text.includes('left alone') && e.text.includes('recovery.json'))`)
  await killed('a file of another log',null,second)
  await start()
  await settled(all+1)
  expect('a file of another log is left alone',fs.readFileSync(recovery,'utf8')===theirs && !fs.existsSync(second))

  // The window is closed instead of quitting.
  ask({close:true})
  expect('the window is closed: status 0',await ended()===0,status)
  const verified=spawnSync(path.join(programs,'skai3'),['verify',path.join(data,'canvas-v2.log')],{encoding:'utf8'})
  record('verify','skai3 verify',{},{status:verified.status,stdout:verified.stdout},'')
  expect('skai3 verify',verified.status===0,verified.stdout)
}

;({launcher,studio})[what]().catch(error=>{
  failures++
  console.log('FAILED',error.message)
}).finally(async()=>{
  // Only what this started, by process id.
  // The launcher first, and the supervisor before its worker and Studio, or it would start others.
  const kill=pid=>{try{process.kill(pid,'SIGKILL')}catch{}}
  for(const name of ['Skai Pencils','skai3','worker','Studio'])program(name).forEach(p=>kill(p.pid))
  pids.filter(alive).forEach(kill)
  console.log(failures?failures+' failed':'All passed',`in ${((Date.now()-began)/1000).toFixed(0)} seconds. See ${out}`)
  process.exit(failures?1:0)
})
