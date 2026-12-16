'use strict'
const paper = document.querySelector('canvas'), ctx = paper.getContext('2d')
const input = document.querySelector('textarea')
const colors = ['#354152','#2159b3','#118375','#da8020','#ca4244','#864ca5']
const [ink,blue,green,gold,red,plum] = colors
let W,H,scale=1,X,Y,mode='think',color=blue,size=+localStorage.width || 4
let entries=[],marks=[],links=[],controls=[],drag,busy=false,status='',writes=false,folder=''
let frame,now,until=0,typed=0,cue=performance.now(),drafts={}
const send = (action,text='') => window.webkit.messageHandlers.studio.postMessage({action,text,session:active?.id})
function refresh(ms=0) {
  until=Math.max(until,performance.now()+ms)
  if (!frame) frame=requestAnimationFrame(render)
}
function resize(){
  const d=devicePixelRatio
  X=X===undefined ? innerWidth/2-345 : X+(innerWidth-W)/2
  Y=Y??90
  W=innerWidth; H=innerHeight
  paper.width=W*d; paper.height=H*d
  paper.style.width=W+'px'; paper.style.height=H+'px'
  ctx.scale(d,d)
  ctx.lineCap=ctx.lineJoin='round'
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
function home(){
  if(!active.number)return
  X=centerSession(active)
  Y=Math.min(95,paperBottom()-102-active.tail*scale*active.factor)-active.y*scale
}
function add(title,text,c=ink,options={}){
  place(active)
  const entry={title,text,c,options,start:performance.now(),weight:Math.min(1.55,.72+size*.075)}
  layoutEntry(entry,active.tail,active.width-60)
  entries.push(entry)
  active.tail=entry.end
  reveal(Math.min(entry.end,entry.top+Math.max(80,paperBottom()-172)/(scale*active.factor)))
  refresh(entry.duration+40)
}
function layoutEntry(entry,top,available){
  const {title,text,c,options}=entry,rows=[],z=1.09
  let tail=top
  let count=0
  function row(str,x,y,col,font,action,style={}){
    rows.push({str,x,y,col,font,action,style,offset:count})
    count+=(style.duration||str.length)+2
  }
  row(title,0,tail,c,1.15)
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
      tail=markdownRows(entry.tokens,c,tail,row,available)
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
  Object.assign(entry,{rows,count,top,end:tail})
}
function reflowSession(s,newWidth){
  if(s.width===newWidth)return
  s.width=newWidth
  s.tail=0
  for(const entry of s.entries){
    layoutEntry(entry,s.tail,newWidth-60)
    s.tail=entry.end
  }
}
function drawEntry(e,left,origin,interactive,unit){
  if(e.top*unit+origin>H || e.end*unit+origin<0)return
  const progress=Math.min(1,(now-e.start)/e.duration)
  if(e.mapScale){
    const y=e.top+48
    line(45*e.mapScale,y,590*e.mapScale,y,ink,2,progress*4)
    for(let i=0;i<4;i++){
      const x=(45+177*i)*e.mapScale
      stroke([[x,y],[x,y+18],[x-5,y+12],[x,y+18],[x+6,y+12]],colors[i+1],2.6,progress*5-i*.4)
    }
  }
  const low=-origin/unit,high=(H-112-origin)/unit
  for(const r of e.rows){
    const style=r.style
    if((style.bottom??r.y)<low-55 || r.y>high+12)continue
    const t=(progress*e.count-r.offset)/Math.max(1,style.duration||r.str.length)
    if(t<0)break
    if(style.paint){
      style.paint(Math.min(1,t))
      if(r.action && interactive && t>=1)links.push([left+r.x*unit,origin+r.y*unit,24*unit,24*unit,r.action])
      continue
    }
    const end=style.markdown ? markdownLabel(r,t,e.weight) : label(r.str,r.x,r.y,r.col,r.font,t,e.weight)
    function link(x,u,action){
      const baseline=r.y+22*r.font
      line(x,baseline,u,baseline-1,blue,1.8,t)
      if(interactive && t>=1)links.push([left+x*unit,origin+(r.y-4)*unit,(u-x)*unit,(25*r.font+6)*unit,action])
    }
    if(r.action)link(r.x,end,r.action)
    else if(!style.literal)for(const m of r.str.matchAll(/(?<![\p{L}\p{N}_$])\$(\d+)(?![\p{L}\p{N}_$])/gu)){
      const x=r.x+width(r.str.slice(0,m.index),r.font)
      if(x<end)link(x,x+width(m[0],r.font),()=>send('handle',m[1]))
    }
  }
}
function receive(data){
  if(data.activate){
    activate(data.activate,data.initial)
  }else if(data.replay){
    entries.length=0;active.tail=0
  }else if(data.map){
    const list=a=>a.join(', ')||'none'
    add('Studio  /  '+folder,
      'Think   '+list(data.think)+'\nHuman + Act   '+list(data.human)+'\n\nLast Think turn\n'+
      (data.steps.join('\n')||'No recorded steps yet.'),ink,data)
  }else if(data.kind){
    if(data.kind==='user'&&!active.subject)active.subject=data.text.replace(/\s+/g,' ')
    const [title,c]=({user:['You',color],reply:['Think',ink],error:['Error',red],
      handle:['$'+data.level,plum],window:['Context',green],end:['Result',green]})[data.kind]||['Studio',plum]
    add(title,data.text||'(empty)',c,data)
  }else{
    if(data.status!==status||data.busy!==busy)cue=performance.now()
    ;({busy,status,writes,folder}=data)
  }
  refresh(500)
}
const help = [
  'Arrow keys   Select a nearby session',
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
  input.focus(); cue=performance.now(); refresh(600)
}
function insert(n){
  select('think')
  input.value+=(input.value && !/\s$/.test(input.value)?' ':'')+'$'+n+' '
  typed=performance.now(); refresh(180)
}
function command(raw){
  const [name,arg]=raw.slice(1).trim().split(/\s+/)
  switch(name){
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
    case 'undo':marks.pop();break
    case 'home':scale=1;home();break
    case 'help':case '':add('Sketchbook',help,ink);break
    default:add('Unknown command',raw+'   Try /help.',red)
  }
  refresh()
}
function submit(){
  let text=input.value
  if(!text.trim()||switching||!active)return
  const local=text.startsWith('/')&&!text.startsWith('//')
  if(!local&&busy)return
  input.value='';drafts[mode]=''
  if(local)command(text)
  else{
    if(text.startsWith('//'))text=text.slice(1)
    if(mode!=='think')add(mode==='human'?'Human':'Act',text,color)
    send(mode,text)
  }
  input.focus();refresh()
}
input.onkeydown=e=>{
  if(e.isComposing)return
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
  if(direction && !e.shiftKey && !e.ctrlKey &&
    ((!input.value && !e.metaKey && !e.altKey) || (e.metaKey && e.altKey))){
    e.preventDefault()
    navigateSession(direction)
    return
  }
  if(e.key==='Enter'&&!e.shiftKey){e.preventDefault();submit()}
  if(e.key==='Escape'){input.value='';refresh()}
  if(e.metaKey&&e.key==='z'&&!input.value){e.preventDefault();command('/undo')}
}
input.oninput=()=>{typed=performance.now();refresh(160)}
document.onselectionchange=()=>refresh()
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
  const t=now/650, p=(now-cue)/400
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
  drawComposer(t,p)
}
function render(time){
  now=time;frame=null;links=[];controls=[]
  ctx.clearRect(0,0,W,H)
  ctx.save()
  composerRect=composerLayout()
  const {left,right,top,bottom}=composerRect
  ctx.beginPath()
  ctx.rect(0,0,W,H-118)
  if(top<H-118)ctx.rect(left-9,top-9,right-left+18,Math.min(H-118,bottom+9)-top+9)
  ctx.clip('evenodd')
  ctx.translate(X,Y);ctx.scale(scale,scale)
  sessions.forEach(drawSession)
  dividers.forEach(drawDivider)
  marks.forEach(m=>stroke(m.points,m.color,m.size))
  ctx.setTransform(devicePixelRatio,0,0,devicePixelRatio,0,0)
  drawContextArrow()
  ctx.restore()
  dock()
  if(picker){controls=[];links=[];drawPicker()}
  if(now<until)refresh()
}
function hit(x,y){
  return [...controls,...links].find(([a,b,w,h])=>x>=a&&x<=a+w&&y>=b&&y<=b+h)
}
// Suppress WebKit's default mouse focus transfer after pointerdown.
paper.onmousedown=e=>e.preventDefault()
paper.onpointerdown=e=>{
  e.preventDefault()
  input.focus({preventScroll:true})
  if(frame){cancelAnimationFrame(frame);render(performance.now())}
  const {clientX:x,clientY:y}=e
  const button=e.altKey&&y<H-118?null:hit(x,y)
  if(button?.[7]){
    paper.setPointerCapture(e.pointerId)
    drag={x,y,box:composerRect,...button[7]}
    paper.style.cursor=button[5]
    return
  }
  if(button?.[6] && y<H-118){
    const target=button[6],s=target.s
    paper.setPointerCapture(e.pointerId)
    drag={x,y,target,left:s.x,top:s.y,factor:s.factor,width:s.width,click:button[4]}
    paper.style.cursor=target.dx?button[5]:'grabbing'
    return
  }
  if(button){button[4](x,y);return}
  if(picker){picker=null;refresh();return}
  if(y>H-118)return
  paper.setPointerCapture(e.pointerId)
  drag={x,y,pan:clickTool||e.button!==0||e.altKey}
  if(!drag.pan){
    const a=(x-X)/scale,b=(y-Y)/scale
    marks.push({color,size,points:[[a,b],[a+.1,b]]})
  }
  refresh()
}
paper.ondblclick=e=>{
  if(hit(e.clientX,e.clientY)?.[7]){
    composerMargins=null
    refresh()
  }
}
paper.oncontextmenu=e=>e.preventDefault()
paper.onpointermove=e=>{
  const {clientX:x,clientY:y}=e
  if(drag?.box){resizeComposer(drag,x,y);return}
  if(drag?.target){transformSession(drag,x,y);return}
  const target=hit(x,y)
  paper.style.cursor=target?(target[5]||'pointer'):e.altKey||clickTool?'grab':'crosshair'
  if(!drag)return
  if(drag.pan){X+=x-drag.x;Y+=y-drag.y;drag.x=x;drag.y=y}
  else marks.at(-1)?.points.push([(x-X)/scale,(y-Y)/scale])
  refresh()
}
paper.onpointerup=e=>{
  const d=drag
  drag=null
  if(d?.box){resizeComposer(d,e.clientX,e.clientY);return}
  if(!d?.target)return
  transformSession(d,e.clientX,e.clientY)
  if(!d.moved)d.click()
  paper.style.cursor='grab'
  refresh()
}
paper.onlostpointercapture=paper.onpointercancel=()=>drag=null
function zoom(x,y,next){
  next=Math.max(.18,Math.min(5,next))
  X=x-(x-X)*next/scale;Y=y-(y-Y)*next/scale;scale=next
  refresh()
}
paper.addEventListener('wheel',e=>{
  e.preventDefault()
  if(e.ctrlKey||e.metaKey)zoom(e.clientX,e.clientY,scale*Math.exp(-e.deltaY*.01))
  else {X-=e.deltaX;Y-=e.deltaY;refresh()}
},{passive:false})
let startZoom
document.addEventListener('gesturestart',e=>{e.preventDefault();startZoom=scale})
document.addEventListener('gesturechange',e=>{e.preventDefault();zoom(e.clientX,e.clientY,startZoom*e.scale)})
window.onresize=resize
texture();resize();input.focus()
