'use strict'
const paper=baseCanvas
let ctx=paper.getContext('2d')
const input = document.querySelector('textarea')
const colors = ['#354152','#2159b3','#118375','#da8020','#ca4244','#864ca5']
const [ink,blue,green,gold,red,plum] = colors
let W,H,scale=1,X,Y,mode='think',color=blue,size=+localStorage.width || 4
let entries=[],marks=[],links=[],controls=[],drag,busy=false,status='',writes=false,folder=''
let frame,now,until=0,typed=0,drafts={}
function send(action,text='',notes=[]){
  const data={action,text,session:active?.id}
  if(action==='think'){
    const request=active.request
    const observe=e=>observation(active,{x:e.x,y:e.top},entries.filter(item=>item!==e))
    data.paper=observe(request)
    data.paper.recent=active.recent||[]
    if(notes.length>1)data.paper.previous=notes.slice(0,-1).map(e=>({text:e.text,...observe(e)}))
  }
  window.webkit.messageHandlers.studio.postMessage(data)
}
function resize(){
  const d=devicePixelRatio
  const w=innerWidth-guideWidth()
  document.body.style.setProperty('--guide-width',(innerWidth-w)+'px')
  X=X===undefined ? Math.max(55,w/2-345) : X+(w-W)/2
  Y=Y??90
  W=w; H=innerHeight
  document.querySelector("#working").hidden=!guide
  sizeLayers(d)
  refresh(900)
}
function texture(){
  const tile=document.createElement('canvas')
  tile.width=tile.height=512
  const c=tile.getContext('2d'), img=c.createImageData(512,512)
  for(let i=0;i<img.data.length;i+=4){
    const v=90+Math.random()*150
    img.data.set([v,v,v,Math.random()*27],i)
  }
  c.putImageData(img,0,0)
  for(let i=0;i<3400;i++){
    c.fillStyle=Math.random()<.5?'#9467360b':'#ffffff80'
    c.fillRect(Math.random()*512,Math.random()*512,Math.random()*5,.7)
  }
  document.body.style.backgroundImage='url('+tile.toDataURL()+')'
  const grain=document.querySelector('#grain')
  grain.style.backgroundImage=document.body.style.backgroundImage
  grain.style.opacity='1'
}
function noise(n){const v=Math.sin(n*127.1+311.7)*43758.5453; return v-Math.floor(v)-.5}
// Soft core with broken, offset deposits on both edges. Stable noise keeps
// the tooth of a finished mark still while the next one is being drawn.
function stroke(points,c,w,t=1,seed=0){
  if(t<=0 || points.length<2)return
  const end=Math.min(1,t)*(points.length-1)
  ctx.save()
  ctx.strokeStyle=c
  for(let k=0;k<4;k++){
    ctx.globalAlpha*=k===0?.71:k===1?.52:.75
    ctx.lineWidth=w*[.82,.56,.29,.19][k]
    ctx.beginPath()
    for(let i=0;i<=Math.ceil(end);i++){
      let [x,y]=points[i]
      if(i>end){
        x+=(points[i-1][0]-x)*(i-end)
        y+=(points[i-1][1]-y)*(i-end)
      }
      const j=seed+i+k*37
      ctx.lineTo(x+w*(noise(j)*.28+(k-1.5)*.18),y+w*(noise(j+71)*.28+(k-1.5)*.19))
    }
    ctx.stroke()
  }
  ctx.restore()
}
function line(x,y,u,v,c,w=2,t=1){
  const n=Math.ceil(Math.hypot(u-x,v-y)/5)||1
  stroke(Array.from({length:n+1},(_,i)=>[x+(u-x)*i/n,y+(v-y)*i/n]),c,w,t,x)
}
function width(str,z){return Array.from(str).reduce((a,ch)=>a+glyph(ch).width*z,0)}
function label(str,x,y,c,z=1,t=1,weight=1,italic=false){
  let index=0
  for(const ch of str){
    const p=Math.min(1,t*str.length-index)
    if(p<=0)break
    const g=glyph(ch)
    if(ch!==' '){
      ctx.save()
      ctx.translate(x,y+noise(index+23)*z*1.3)
      ctx.transform(z,noise(index+11)*.065*z,-(italic ? .27 : .062)*z,z,italic?4*z:0,0)
      if(g.lines.length){
        g.lines.forEach((path,i)=>stroke(path,c,2.15*weight,p*g.lines.length-i,index))
      }else{
        ctx.beginPath();ctx.rect(-2,-6,22*p,31);ctx.clip()
        ctx.fillStyle=c;ctx.font='18px Chalkboard, sans-serif';ctx.fillText(ch,0,15,18)
      }
      ctx.restore()
    }
    x+=g.width*z
    index+=ch.length
  }
  return x
}
function wrap(text,max,z){
  const lines=[]
  let row='',len=0
  for(const word of text.split(/(\s+)/)){
    if(row && !/^\s/.test(word) && len+width(word,z)>max){lines.push(row);row='';len=0}
    for(const ch of word){
      const w=glyph(ch).width*z
      if(ch==='\n'||len+w>max){lines.push(row);row='';len=0}
      if(ch!=='\n'){row+=ch;len+=w}
    }
  }
  lines.push(row)
  return lines
}
const handlePattern=/(?<![\p{L}\p{N}_$])\$(\d+)(?![\p{L}\p{N}_$])/gu
function home(){
  const e=entries.at(-1)
  if(!e){X=centerSession(active);Y=96-active.y*scale;return}
  X=W/2-(active.x+(e.x+e.span/2)*active.factor)*scale
  Y=96-(active.y+e.top*active.factor)*scale
}
// Keep the request anchor independent of the live caret. A local note or a
// session switch may intervene before the worker returns.
function measure(s,e,top){
  const available=s.width-60-(e.parent?25:0)
  layoutEntry(e,top,available)
  e.span=e.options.map?available:Math.min(available,Math.max(120,...e.rows.map(r=>r.x+r.inkWidth+10)))
}
function moveEntry(s,e,p,time,start=time){
  const before=motionOffset(e,time)
  const dx=e.x+before.x-p.x,dy=e.top+before.y-p.top
  if(e.top!==p.top)layoutEntry(e,p.top,s.width-60-(e.parent?25:0))
  e.x=p.x
  if(dx || dy){
    e.motion={dx,dy,time:start}
    if(handleFocus?.entry===e)handleFocus=null
  }
}
function updateBounds(s){
  s.tail=0
  for(const e of s.entries){
    e.bottom=e.end
    if(e.parent)e.parent.bottom=Math.max(e.parent.end,e.end)
    s.tail=Math.max(s.tail,e.end)
  }
}
function motionOffset(e,time){
  if(!e.motion)return {x:0,y:0}
  const {dx,dy,time:start}=e.motion
  const t=clamp((time-start)/340,0,1)
  const remaining=(1-t)**3
  if(t===1)e.motion=null
  return {x:dx*remaining,y:dy*remaining}
}
// A new edit, pin or reflow can supersede a flight before impact.
function finishFlight(s){
  if(!s.entries.some(e=>e.flight))return
  for(const e of s.entries){e.flight=null;e.motion=null;e.shake=null}
}
function arrange(s,e){
  finishFlight(s)
  measure(s,e,0)
  const moves=settle(s,e,s.entries)
  rememberPlacement(s,e,moves)
  launchReply(s,e,moves)
  countUses(s,e)
  for(const [item,p] of moves){
    if(item===e){
      e.x=p.x
      if(p.top!==e.top)layoutEntry(e,p.top,s.width-60-(e.parent?25:0))
    }else moveEntry(s,item,p,e.start,e.flight?.hit)
  }
  s.reading=null
  e.sheet=s
  s.entries.push(e)
  updateBounds(s)
}
function add(title,text,c=ink,options={},s=active){
  if(s===active)place(s)
  const kind=options.kind
  const parent=['reply','end','error'].includes(kind)?s.request:null
  const anchor=options.position||s.pen
  const entry={title,text,c,options,anchor,parent,start:performance.now(),weight:Math.min(1.55,.72+size*.075)}
  if(kind==='user'){entry.handle=s.nextHandle||2;s.nextHandle=entry.handle+1}
  if(kind==='reply' && options.messageHandle){
    entry.handle=options.messageHandle
    s.nextHandle=entry.handle+1
    if(parent && options.userHandle && parent.handle!==options.userHandle){
      parent.handle=options.userHandle
      layoutEntry(parent,parent.top,s.width-60)
    }
  }
  arrange(s,entry)
  if(kind==='user' || kind==='program'){
    s.request=entry
  }
  if(parent)s.request=null
  const drafting=s.parked?.length || (s===active?input.value:s.drafts.think)
  if(!drafting && (parent?s.pen===parent.next:s.pen===anchor)){
    s.pen=entry.next={x:parent?.x??entry.x,y:parent?.bottom??entry.end}
  }
  refresh(Math.max(360,entry.duration+40))
}
function layoutEntry(entry,top,available){
  discardInk(entry)
  const {title,text,c,options}=entry,rows=[],z=1.09
  let tail=top
  let count=0
  function row(str,x,y,col,font,action,style={}){
    rows.push({str,x,y,col,font,action,style,offset:count})
    count+=(style.duration||str.length)+2
  }
  row(entry.handle?title+'  $'+entry.handle:title,0,tail,c,1.15)
  tail+=36
  if(options.map){
    const names=['Think','Human','Act','Plan']
    const captions=['Conversation','REPL','One run','Project']
    entry.mapScale=Math.min(1,available/690)
    names.forEach((name,i)=>{
      row(name,(17+177*i)*entry.mapScale,tail+39,[blue,green,plum,gold][i],1.23*entry.mapScale,()=>command('/'+name.toLowerCase()))
      row(captions[i],(17+177*i)*entry.mapScale,tail+71,ink,.88*entry.mapScale)
    })
    tail+=128
  }
  const formatted=['user','reply','preview'].includes(options.kind)
  if(formatted){
    const before=rows.length, offset=count
    try {
      entry.tokens??=marked.lexer(text)
      tail=markdownRows(entry.tokens,c,tail,row,available,entry)
    } catch(error){
      console.warn('Using plain text for this message',error)
      rows.length=before; count=offset
    }
  }
  if(!formatted || rows.length===1){
    for(const str of wrap(text.replace(/\t/g,'    '),available,z)){
      row(str,0,tail,c,z)
      tail+=30
    }
  }
  if(options.level && !options.failed){
    row('Insert $'+options.level,0,tail+8,blue,1,()=>insert(options.level))
    row('Copy value',175,tail+8,green,1,()=>navigator.clipboard.writeText(options.value))
    tail+=38
  }
  tail+=33
  entry.duration??=Math.min(2800,Math.max(300,count*13))
  for(const r of rows)r.inkWidth=width(r.str,r.font)
  entry.inkWidth=Math.max(available,...rows.map(r=>r.x+r.inkWidth))
  Object.assign(entry,{rows,count,top,end:tail})
}
function reflowSession(s,newWidth){
  if(s.width===newWidth)return
  finishFlight(s)
  s.reading=null
  s.width=newWidth
  const positions=handlePositions(s)
  const masses=massByEntry(s,positions)
  const ordered=s.entries.slice().sort((a,b)=>(masses.get(b)||0)-(masses.get(a)||0))
  const blocks=[heading]
  for(const e of ordered){
    if(!pinned(s,e)){
      measure(s,e,e.top)
      const box=boxAt(e,e.x,e.top)
      const pos=escapeBox(box,blocks,axes[0],()=>true)
      if(pos!==box)moveEntry(s,e,pos,performance.now())
    }
    blocks.push(e)
  }
  updateBounds(s)
  refresh(360)
}
function drawEntry(e,left,origin,interactive,unit,targets=links,minY=0,maxY=H-112){
  if(e.top*unit+origin>maxY || e.end*unit+origin<minY)return
  const progress=Math.min(1,(now-e.start)/e.duration)
  if(e.mapScale){
    const y=e.top+48
    line(45*e.mapScale,y,590*e.mapScale,y,ink,2,progress*4)
    for(let i=0;i<4;i++){
      const x=(45+177*i)*e.mapScale
      stroke([[x,y],[x,y+18],[x-5,y+12],[x,y+18],[x+6,y+12]],colors[i+1],2.6,progress*5-i*.4)
    }
  }
  const low=(minY-origin)/unit,high=(maxY-origin)/unit
  for(const r of e.rows){
    const style=r.style
    if((style.bottom??r.y)<low-55 || r.y>high+12)continue
    const t=(progress*e.count-r.offset)/Math.max(1,style.duration||r.str.length)
    if(t<0)break
    if(style.paint){
      style.paint(Math.min(1,t))
      if(r.action && interactive && t>=1)targets.push([left+r.x*unit,origin+r.y*unit,24*unit,24*unit,r.action])
      continue
    }
    const end=style.markdown ? markdownLabel(r,t,e.weight) : label(r.str,r.x,r.y,r.col,r.font,t,e.weight)
    function link(x,u,action){
      const baseline=r.y+22*r.font
      line(x,baseline,u,baseline-1,blue,1.8,t)
      if(interactive && t>=1)targets.push([left+x*unit,origin+(r.y-4)*unit,(u-x)*unit,(25*r.font+6)*unit,action])
    }
    if(r.action)link(r.x,end,r.action)
    else if(!style.literal)for(const m of r.str.matchAll(handlePattern)){
      const x=r.x+width(r.str.slice(0,m.index),r.font)
      if(x<end)link(x,x+width(m[0],r.font),()=>send('handle',m[1]))
    }
  }
}
function receive(data){
  const s=data.session?sessions.get(data.session):active
  if(!s && !data.activate)return
  if(data.kind || data.replay || (data.activate && !data.initial))openPaper()
  if(data.activate){
    activate(data.activate,data.initial)
  }else if(data.replay){
    s.reading=null
    s.recent=[]
    s.entries.length=0;s.tail=0;s.nextHandle=2;s.request=s.echo=null;s.uses=new Map();s.lastUse=new Map();s.pins=new Map();s.pen={x:0,y:0}
  }else if(data.map){
    const list=a=>a.join(', ')||'none'
    add('Studio  /  '+folder,
      'Think   '+list(data.think)+'\nHuman + Act   '+list(data.human)+'\n\nLast Think turn\n'+
      (data.steps.join('\n')||'No recorded steps yet.'),ink,data)
  }else if(data.kind){
    if(data.kind==='user' && s.echo===data.text){s.echo=null;return}
    if(data.kind==='user'&&!s.subject)s.subject=data.text.replace(/\s+/g,' ')
    const [title,c]=({user:['You',color],reply:['Think',ink],error:['Error',red],
      handle:['$'+data.level,plum],window:['Context',green],end:['Result',green]})[data.kind]||['Studio',plum]
    add(title,data.text||'(empty)',c,data,s)
  }else{
    ;({busy,status,writes,folder}=data)
  }
  refresh(500)
}
const help = [
  '/guide   Toggle the human system prompt',
  'Hover or Option + arrows   Place the caret',
  'Drafts float until Return. Esc cancels.',
  'Tab then P   Pin or release a handle',
  '/pin $6   Fix a handle in place. /unpin $6   Release it',
  'References add weight. New entries win ties.',
  'Arrows   Visit exchanges. Cmd + arrows   Sessions',
  'Tab   Find a handle. Return   Inspect it',
  'Shift + arrows   Move the active session',
  '/md   Draw a local Markdown note',
  '/think.new   Start beside this spot',
  'Cmd + Shift + I   Extend the last line into a divider and start a session past it',
  '/think.session   Pick a session or use a number',
  'Click tool   Drag a session or resize at a corner',
  '/think   Talk to Claude with read-only access',
  '/human   Keep variables between programs',
  '/act   Run one derive-only program',
  '/show-programs   Draw modes, access and steps',
  '/handle $1   Inspect a Think value',
  '/insert $1   Pass a reference to Think',
  '/context   Read the last model window',
  '/plan   Project tree and galaxy',
  '/history   Reopen a saved conversation',
  '/access   Workspace and permissions',
  '/runtime   Switch or roll back Think',
  '/new   Start fresh     /stop   Cancel run',
  '/size 6   Pencil width from 2 to 14',
  '/home   Latest entry     /undo   Last sketch stroke',
  'Drag to sketch. Scroll to pan. Pinch to zoom.',
  'Shift + Return adds a line. // sends a slash.'
].join('\n')
function select(next){
  drafts[mode]=input.value
  mode=next; input.value=drafts[mode]||''
  input.focus(); refresh(600)
}
function insert(n){
  select('think')
  input.value+=(input.value && !/\s$/.test(input.value)?' ':'')+'$'+n+' '
  typed=performance.now(); refresh(180)
}
function command(raw){
  const [name,arg]=raw.slice(1).trim().split(/\s+/)
  switch(name){
    case 'guide':toggleGuide();break
    case 'pin':case 'unpin':{
      const n=Number(arg?.replace(/^\$/,''))
      if(!setPin(active,n,name==='pin'))pinNotice='Choose a visible handle, e.g. /pin $2'
      else pinNotice=(name==='pin'?'Pinned $':'Released $')+n
      pinUntil=performance.now()+2000
      refresh(350)
      break
    }
    case 'md':add('Note',raw.slice(3).trim()||'# Sketchbook\nTry **bold**, *italics* or a checklist.\n- [ ] Click the box',ink,{kind:'preview'});break
    case 'think':case 'human':case 'act':select(name);break
    case 'think.new':case 'new':newSession();break
    case 'think.session':showSessions(arg);break
    case 'context':case 'plan':case 'history':case 'access':
    case 'runtime':case 'show-programs':case 'stop': send(name);break
    case 'handle':case 'insert':{
      const n=arg?.match(/^\$?([1-9]\d*)$/)?.[1]
      if(!n)add('Handles','Use /'+name+' $1',red)
      else if(name==='handle')send(name,n)
      else insert(n)
      break
    }
    case 'size':
      if(+arg>=2 && +arg<=14) localStorage.width=size=+arg
      else add('Pencil','Choose /size 2 through /size 14.',red)
      break
    case 'undo':undoMark();break
    case 'home':scale=1;home();break
    case 'help':case '':add('Sketchbook',help,ink);break
    default:add('Unknown command',raw+'   Try /help.',red)
  }
  refresh()
}
function submit(){
  if(switching||!active)return
  let text=input.value
  const parked=mode==='think'?active.parked||[]:[]
  const local=isCommand(text) && !parked.length
  if(!text.trim() && !parked.length || !local && busy)return
  input.value='';drafts[mode]='';handleFocus=exchangeFocus=null
  if(local)command(text)
  else if(mode==='think'){
    const batch=parked.slice()
    if(text.trim())batch.push({text,position:active.pen})
    active.parked=[]
    // The first mark defines the local coordinate system on a fresh sheet.
    active.pen=batch[0].position
    const origin=active.pen
    place(active)
    const dx=active.pen.x-origin.x,dy=active.pen.y-origin.y
    const notes=[]
    for(const draft of batch){
      active.pen={x:draft.position.x+dx,y:draft.position.y+dy}
      text=draft.text.replace(/^\/\//,'/')
      if(!active.subject)active.subject=text.replace(/\s+/g,' ')
      add('You',text,color,{kind:'user',live:true})
      notes.push(active.request)
    }
    active.echo=text
    send(mode,text,notes)
  }else{
    place(active)
    if(text.startsWith('//'))text=text.slice(1)
    add(mode==='human'?'Human':'Act',text,color,{kind:'program'})
    send(mode,text)
  }
  input.focus();refresh()
}
input.onkeydown=e=>{
  if(e.isComposing || !active)return
  if(!cover.inert){
    if(e.key==='Enter'){e.preventDefault();openPaper()}
    if(e.key==='Tab'){e.preventDefault();document.querySelector('#begin').focus()}
    return
  }
  if(e.metaKey && e.shiftKey && e.code==='KeyI'){e.preventDefault();divide();return}
  if(picker){picker=null;refresh();if(e.key==='Escape')return}
  const direction=directions[e.key]
  if(direction && e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey && active?.number){
    e.preventDefault()
    if(!switching && !drag){
      // A fixed screen distance keeps keyboard movement precise at any zoom.
      active.x+=direction[0]*16/scale
      active.y+=direction[1]*16/scale
      refresh()
    }
    return
  }
  if(direction && !e.shiftKey && !e.ctrlKey && (e.metaKey || !input.value || (e.altKey && mode==='think' && !isCommand(input.value)))){
    e.preventDefault()
    if(e.metaKey)navigateSession(direction)
    else if(e.altKey){
      const [x,y]=screen(active,active.pen)
      const a=x+direction[0]*24,b=y+direction[1]*24
      aim(a,b,true);see(a,b)
    }else navigateExchange(direction)
    refresh();return
  }
  if(!input.value && e.key==='Tab'){
    e.preventDefault();cycleHandle(e.shiftKey?-1:1);return
  }
  if(handleFocus && !e.metaKey && !e.ctrlKey && !e.altKey && e.key.toLowerCase()==='p'){
    e.preventDefault()
    command((active.pins?.has(+handleFocus.n)?'/unpin $':'/pin $')+handleFocus.n)
    handleFocus=null
    return
  }
  if(handleFocus && e.key==='Enter'){
    e.preventDefault()
    const h=handleFocus
    handleFocus=null
    active.pen={x:h.entry.x,y:h.entry.end}
    send('handle',h.n);return
  }
  if(e.key==='Enter'&&!e.shiftKey){e.preventDefault();submit()}
  if(e.key==='Escape'){if(mode==='think')active.parked=[];input.value=drafts[mode]='';handleFocus=exchangeFocus=null;refresh()}
  if(e.metaKey&&e.key==='z'&&!input.value){e.preventDefault();command('/undo')}
}
input.oninput=()=>{
  if(exchangeFocus)refresh()
  handleFocus=exchangeFocus=null
  if(!active)return
  typed=performance.now()
  const [x,y]=screen(active,active.pen),unit=scale*active.factor
  const lines=wrap(input.value.slice(0,input.selectionEnd),active.width-60,1.08)
  see(x+width(lines.at(-1),1.08)*unit,y+(lines.length-1)*29*unit)
  refreshEditor()
}
document.onselectionchange=()=>refreshEditor()
window.onfocus=()=>input.focus()
function pencil(x,y,c,i){
  ctx.save()
  ctx.translate(x,y)
  ctx.rotate(-.14+i*.034)
  function shape(points,paint){
    ctx.beginPath()
    for(const p of points)ctx.lineTo(...p)
    ctx.closePath();ctx.fillStyle=paint;ctx.fill()
  }
  ctx.shadowColor='#52392752';ctx.shadowBlur=5;ctx.shadowOffsetX=3;ctx.shadowOffsetY=4
  shape([[0,0],[-13,36],[-13,130],[13,130],[13,36]],c)
  ctx.shadowColor='transparent'
  const wood=ctx.createLinearGradient(-13,0,13,0)
  ;['#b47d4f','#f9d59e','#ffe6bb','#eab577','#a76540'].forEach((v,j)=>wood.addColorStop(j/4,v))
  shape([[-4,11],[0,13],[4,11],[13,36],[7,31],[0,37],[-7,31],[-13,36]],wood)
  shape([[-13,36],[-7,31],[-7,130],[-13,130]],'#ffffff45')
  shape([[7,31],[13,36],[13,130],[7,130]],'#00000040')
  shape([[-7,31],[0,37],[0,130],[-7,130]],'#ffffff13')
  for(let j=0;j<70;j++){
    const a=noise(j)*25,b=39+noise(j+3)*45+45
    ctx.fillStyle=j%2?'#ffffff1c':'#00000019'
    ctx.fillRect(a,b,.6,noise(j+9)*22)
  }
  ctx.restore()
}
function dock(){
  const y=H-68
  const t=1
  colors.forEach((c,i)=>{
    const x=49+i*37
    pencil(x,H-(!clickTool&&color===c?104:79)+[2,-3,4,0,5,-1][i],c,i)
    controls.push([x-23,H-105,36,105,()=>{color=c;clickTool=false;refresh()}])
  })
  function button(str,x,h,c,fn,z=.97){
    const end=label(str,x,h,c,z,t)
    controls.push([x-6,h-9,end-x+14,36,fn])
  }
  const toolColor=clickTool?blue:ink
  stroke([[273,y-38],[275,y-18],[281,y-23],[287,y-15],[290,y-18],[284,y-26],[291,y-28],[273,y-38]],toolColor,2,t)
  button('Click',299,y-35,toolColor,()=>{clickTool=!clickTool;refresh()},.87)
  controls.push([263,y-46,33,36,()=>{clickTool=!clickTool;refresh()}])
  if(clickTool)line(270,y-10,354,y-11,blue,2,t)
  button('-',270,y,ink,()=>command('/size '+Math.max(2,size-1)),1.35)
  line(297,y+16,323,y+6,color,size,t)
  button('+',337,y,ink,()=>command('/size '+Math.min(14,size+1)),1.35)
}
function hit(x,y){
  return [...controls,...links].find(([a,b,w,h])=>x>=a&&x<=a+w&&y>=b&&y<=b+h)
}
// Suppress WebKit's default mouse focus transfer after pointerdown.
paper.onmousedown=e=>e.preventDefault()
paper.onpointerdown=e=>{
  if(journal && drag)return
  e.preventDefault()
  const opening=!cover.inert
  if(opening){
    openPaper()
    if(e.clientX>=W || e.clientY>=paperBottom())return
  }
  input.focus({preventScroll:true})
  if(frame && !opening){cancelAnimationFrame(frame);render(performance.now())}
  const {clientX:x,clientY:y}=e
  if(x>=W && y<paperBottom())return
  const button=e.altKey&&y<H-118?null:hit(x,y)
  if(button?.[6] && y<H-118){
    const target=button[6],s=target.s
    paper.setPointerCapture(e.pointerId)
    drag={x,y,target,left:s.x,top:s.y,factor:s.factor,width:s.width,click:button[4]}
    if(target.dx)drag.beforeResize=s.entries.filter(e=>e.handle).map(e=>[e,{x:e.x,top:e.top}])
    paper.style.cursor=target.dx?button[5]:'grabbing'
    return
  }
  if(button){button[4](x,y);return}
  if(picker){picker=null;refresh();return}
  if(y>H-118)return
  const pan=clickTool||e.button!==0||e.altKey
  if(journal && !pan && (inkFrame===undefined || inkFailed))return
  paper.setPointerCapture(e.pointerId)
  drag={x,y,pan,id:e.pointerId}
  if(!drag.pan){
    const a=(x-X)/scale,b=(y-Y)/scale
    const mark={color,size,points:[[a,b],[a+.1,b]]}
    if(journal)Object.assign(drag,{mark,frame:inkFrame})
    marks.push(mark)
  }
  refresh()
}
paper.oncontextmenu=e=>e.preventDefault()
paper.onpointerleave=()=>revealInk(-Infinity,-Infinity)
paper.onpointermove=e=>{
  if(journal && drag?.id!==undefined && drag.id!==e.pointerId)return
  if(!cover.inert)return
  const {clientX:x,clientY:y}=e
  if(drag?.target){transformSession(drag,x,y);return}
  if(!drag)revealInk(x,y)
  const target=hit(x,y)
  paper.style.cursor=target?(target[5]||'pointer'):e.altKey||clickTool?'grab':'crosshair'
  if(!drag){
    if(x<W && !target && !clickTool && !e.altKey && y<paperBottom())aim(x,y)
    return
  }
  if(drag.pan){X+=x-drag.x;Y+=y-drag.y;drag.x=x;drag.y=y}
  else marks.at(-1)?.points.push([(x-X)/scale,(y-Y)/scale])
  refresh()
}
paper.onpointerup=e=>{
  const d=drag
  if(journal && d?.id!==undefined && d.id!==e.pointerId)return
  drag=null
  if(d?.mark)requestInk({op:'draw',frame:d.frame,mark:d.mark})
  if(!d?.target)return
  transformSession(d,e.clientX,e.clientY)
  finishResize(d)
  if(!d.moved)d.click()
  paper.style.cursor='grab'
  refresh()
}
paper.onlostpointercapture=paper.onpointercancel=e=>{
  if(journal && drag?.id!==undefined && drag.id!==e.pointerId)return
  if(drag?.mark){marks.pop();refresh()}
  finishResize(drag)
  drag=null
}
function zoom(x,y,next){
  next=Math.max(.18,Math.min(5,next))
  X=x-(x-X)*next/scale;Y=y-(y-Y)*next/scale;scale=next
  // Reuse existing rasters through a pinch and sharpen once it stops.
  clearTimeout(zoomTimer)
  zoomTimer=setTimeout(()=>{zoomTimer=null;refresh()},100)
  refresh()
}
paper.addEventListener('wheel',e=>{
  e.preventDefault()
  if(!cover.inert)return
  if(e.ctrlKey||e.metaKey)zoom(e.clientX,e.clientY,scale*Math.exp(-e.deltaY*.01))
  else {X-=e.deltaX;Y-=e.deltaY;refresh()}
},{passive:false})
let startZoom,zoomTimer
document.addEventListener('gesturestart',e=>{e.preventDefault();startZoom=scale})
document.addEventListener('gesturechange',e=>{e.preventDefault();zoom(e.clientX,e.clientY,startZoom*e.scale)})
window.onresize=resize
texture();resize();input.focus()
