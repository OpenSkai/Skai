const clamp=(v,min,max)=>Math.max(min,Math.min(v,max))
const paperBottom=()=>H-118
let pinNotice="",pinUntil=0
let guide=true, handleFocus=null, exchangeFocus=null
const point=(s,x,y)=>({x:(x-s.x)/s.factor,y:(y-s.y)/s.factor})
function screen(s,p){
  return [X+(s.x+p.x*s.factor)*scale,Y+(s.y+p.y*s.factor)*scale]
}
function see(x,y){
  const dx=clamp(x,42,W-80)-x,dy=clamp(y,62,paperBottom()-48)-y
  if(dx || dy){X+=dx;Y+=dy;refresh()}
}
function isCommand(text){return text.startsWith('/')&&!text.startsWith('//')}
function parkDraft(){
  if(input.value.trim())(active.parked??=[]).push({text:input.value,position:active.pen})
  input.value=drafts.think=''
}
function aim(x,y,keyboard=false){
  if(!active || drag || switching || picker)return
  const a=(x-X)/scale,b=(y-Y)/scale
  const s=ownerAt(a,b)
  if(input.value){
    if(s!==active || mode!=='think' || isCommand(input.value))return
    const [px,py]=screen(active,active.pen)
    if(!keyboard && Math.hypot(px-x,py-y)<18)return
    parkDraft()
  }
  if(s!==active && (active.parked?.length || s.parked?.length))return
  if(s===active || !s.drafts.think)s.pen=point(s,a,b)
  if(exchangeFocus)refresh()
  handleFocus=exchangeFocus=null
  if(s!==active)choose(s)
  refreshEditor()
}
// Compare the pointer and each heading against the actual finite divider
// segments. A later stroke may stop at an earlier one (a T junction).
function ownerAt(x,y,current=active){
  let best=Infinity,owner=current,inside=false
  for(const s of sessions.values()){
    if(!s.number)continue
    const ray=[s.x-x,s.y-y]
    if(dividers.some(({from,to})=>{
      const edge=[to[0]-from[0],to[1]-from[1]],den=cross(ray,edge)
      if(!den)return false
      const delta=[from[0]-x,from[1]-y]
      const t=cross(delta,edge)/den,u=cross(delta,ray)/den
      return t>0 && t<1 && u>=0 && u<=1
    }))continue
    const p=point(s,x,y)
    const d=Math.hypot(p.x-clamp(p.x,-30,s.width-30),p.y-clamp(p.y,-54,sessionHeight(s)-54))*s.factor
    if(s===current)inside=true
    if(d<best || (d===best && s===current)){owner=s;best=d}
  }
  // Blank space in the same region still belongs to the current session.
  return inside && best>0 ? current : owner
}
function navigateExchange([dx,dy]){
  const p=exchangeFocus||active.pen
  let best=Infinity,next
  for(const e of entries){
    if(e.parent || e===p)continue
    const x=e.x-p.x,y=e.top-(p.top??p.y)
    const forward=x*dx+y*dy,side=Math.abs(x*dy-y*dx)
    if(forward<=0 || forward<side)continue
    if(forward+side*2<best){best=forward+side*2;next=e}
  }
  if(!next){navigateSession([dx,dy]);return}
  handleFocus=null
  exchangeFocus=next
  active.pen={x:next.x,y:next.bottom}
  see(...screen(active,{x:next.x,y:next.top}))
  refresh()
}
function cycleHandle(step){
  const handles=[]
  for(const e of entries)for(const r of e.rows){
    if(r.style.literal || r.action)continue
    for(const m of r.str.matchAll(handlePattern)){
      handles.push({x:e.x+r.x+width(r.str.slice(0,m.index),r.font),y:r.y,n:m[1],entry:e})
    }
  }
  if(!handles.length)return
  const i=handles.findIndex(h=>h.entry===handleFocus?.entry && h.x===handleFocus.x && h.y===handleFocus.y)
  if(i<0){
    const distance=h=>Math.hypot(h.x-active.pen.x,h.y-active.pen.y)
    handleFocus=handles.reduce((a,b)=>distance(a)<distance(b)?a:b)
  }else handleFocus=handles[(i+step+handles.length)%handles.length]
  see(...screen(active,handleFocus))
  refresh()
}
function guideWidth(){return guide?Math.min(350,Math.floor(innerWidth*.30)):0}
function toggleGuide(){guide=!guide;resize()}
const guideScale=()=>Math.min(1,(guideWidth()-28)/316,(paperBottom()-99)/712)
function instructions(){
  const z=guideScale()
  ctx.save()
  ctx.translate(W,0)
  ctx.fillStyle='#f4f1e7'
  ctx.fillRect(0,0,guideWidth(),paperBottom())
  line(1,12,1,paperBottom()-8,'#bcb6a5',1.4)
  ctx.translate(16,26)
  ctx.scale(z,z)
  label('System prompt for humans',0,0,blue,1.02)
  line(0,32,302,31,blue,1.8)
  const rows=[
    ['Hover or Option + arrows',green],
    ['Move and type for another $.'],
    ['Shift + Return adds a line.'],
    ['Return sends all. Esc clears.'],
    ['Point by writing',plum],
    ['Questions and replies have a $'],
    ['handle and an (x, y) position.'],
    ['Write near a handle to give'],
    ['Think a clue. It sees offsets,'],
    ['distance and slope on send.'],
    ['Try “Reply between $2 and $3.”',blue],
    ['References keep ink dark.',plum],
    ['Replies push down unless pinned.'],
    ['Hover to read. Tab + P pins.'],
    ['/pin $2    /unpin $2',green],
    ['Tab finds a handle. Return'],
    ['opens it. Arrows visit turns.'],
    ['Cmd + arrows switch sessions.'],
    ['Draw a line, then Cmd + Shift + I'],
    ['to divide the paper.'],
    ['/md text   Local note',green],
    ['/new   Session    /help   More',green]
  ]
  rows.forEach(([text,c],i)=>{
    const y=53+i*27+(i>=4?17:0)+(i>=11?17:0)+(i>=20?15:0)
    label(text,0,y,c||ink,Math.min(c?1:.91,304/width(text,1)))
  })
  ctx.restore()
}
function drawCoordinates(){
  const z=guideScale()
  if(active.number && mode==='think' && paperBottom()>800*z+92){
    ctx.save()
    ctx.translate(W+16,26)
    ctx.scale(z,z)
    guidePositions??=handlePositions(active)
    const {x,y}=active.pen
    let h,best=Infinity
    for(const [handle,p] of guidePositions){
      if(handle===1)continue
      const dx=roundPaper(p.x-x),dy=roundPaper(p.y-y),d=dx*dx+dy*dy
      if(d<best || (d===best && handle<h.handle)){best=d;h={handle,dx,dy}}
    }
    line(0,714,294,715,'#bcb6a5',1.7)
    label('Caret   x '+roundPaper(x)+'   y '+roundPaper(y),0,730,blue,.92)
    if(h)label('Nearest $'+h.handle+'   dx '+h.dx+'   dy '+h.dy,0,760,green,.84)
    ctx.restore()
  }
}
function drawComposer(){
  if(!active)return
  if(guide)drawCoordinates()
  const [x,y]=screen(active,active.pen),unit=scale*active.factor
  const tag=(mode==='think'?'Think':mode==='human'?'Human':'Act')+' #'+(active.number||1)
  label(tag,390,H-88,blue,1.05)
  const selected=handleFocus?.n
  const note=now<pinUntil?pinNotice:selected?
    '$'+selected+'   refs '+(active.uses?.get(+selected)||0)+(active.pins?.has(+selected)?'   pinned':''):''
  if(note)label(note,540,H-86,plum,Math.min(.88,(innerWidth-810)/width(note,1)))
  label(wrap(busy?status:mode==='think'?'Type anywhere':writes?'Writes enabled':'Read only',innerWidth-690,.9)[0],390,H-54,busy?green:ink,.9)
  const button=(text,x,fn,c)=>{
    label(text,x,H-68,c,.94)
    controls.push([x-8,H-76,width(text,.94)+16,36,fn])
  }
  button('/guide',innerWidth-251,toggleGuide,plum)
  button(busy?'/stop':'/help',innerWidth-119,()=>command(busy?'/stop':'/help'),busy?red:blue)
  controls.push([385,H-98,145,32,()=>showSessions()])
  ctx.save()
  ctx.beginPath();ctx.rect(0,0,W,paperBottom());ctx.clip()
  if(mode==='think')for(const draft of active.parked||[]){
    const [a,b]=screen(active,draft.position)
    ctx.save()
    ctx.translate(a,b);ctx.scale(unit,unit)
    wrap(draft.text,active.width-60,1.08).forEach((row,i)=>{
      ctx.fillStyle='#fbf9f2'
      ctx.fillRect(-4,29*i-4,width(row,1.08)+9,28)
      label(row,0,29*i,'#727884',1.08)
      controls.push([a-4,b+(29*i-4)*unit,(width(row,1.08)+9)*unit,28*unit,()=>{
        active.parked.splice(active.parked.indexOf(draft),1)
        parkDraft()
        active.pen=draft.position
        input.value=draft.text
        refresh()
      },'text'])
    })
    ctx.restore()
  }
  if(handleFocus){
    const [a,b]=screen(active,handleFocus)
    line(a,b+25*unit,a+width('$'+handleFocus.n,1.1)*unit,b+25*unit,red,4)
  }else{
    ctx.translate(x,y);ctx.scale(unit,unit)
    const rows=wrap(input.value,active.width-60,1.08)
    let start=0,cx=0,cy=0
    ctx.globalAlpha=1
    rows.forEach((r,i)=>{
      const top=i*29
      if(input.selectionEnd>=start){
        cx=width(r.slice(0,input.selectionEnd-start),1.08)
        cy=top
      }
      if(r){
        ctx.fillStyle='#fbf9f2'
        ctx.fillRect(-4,top-4,width(r,1.08)+9,28)
        label(r,0,top,'#727884',1.08)
        const offset=start
        controls.push([x-3,y+(top-4)*unit,(width(r,1.08)+12)*unit,28*unit,px=>{
          let col=offset,pen=x
          for(const ch of r){
            const w=glyph(ch).width*1.08*unit
            if(px<pen+w/2)break
            pen+=w;col+=ch.length
          }
          input.setSelectionRange(col,col);refresh()
        },'text'])
      }
      start+=r.length
      if(input.value[start]==='\n')start++
    })
    ctx.globalAlpha=now-typed<550 || now%1100<650?1:.28
    line(cx,cy-2,cx-1,cy+21,blue,2.3/unit)
    line(cx-4,cy+21,cx+4,cy+21,blue,1.6/unit)
  }
  ctx.restore()
}
setInterval(()=>{if(document.hasFocus() && !picker)refreshEditor()},500)
