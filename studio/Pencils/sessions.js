// World coordinates stay fixed when a different conversation owns the composer.
// New sessions start in separate columns. Exchanges use session-local coordinates.
const sessions = new Map()
let active, arrowStart=0, clickTool=false, switching=false, picker=null
const frameGap=152
const sessionHeight=s=>Math.max(135,s.tail+65,s.minHeight||0)
const arrowMargin=146
// A drawn region waiting for the next session to claim it.
let region=null
function place(session){
  if(session.number)return
  const others=[...sessions.values()].filter(s=>s.number)
  session.number=others.length+1
  arrowStart=session.started=performance.now()
  if(!others.length && !region){
    session.x+=session.pen.x; session.y+=session.pen.y; session.pen={x:0,y:0}
  }else if(region){Object.assign(session,region);region=null}
  else{
    session.x=(W/2-X)/scale-345
    session.y=(Math.max(95,54*scale+35)-Y)/scale
    for(const other of others.sort((a,b)=>a.x-30*a.factor-(b.x-30*b.factor))){
      const start=other.x-30*other.factor, end=start+other.width*other.factor
      if(session.x+720+frameGap>start && session.x-30<end+frameGap)
        session.x=end+frameGap+30
    }
  }
  if(others.length)reveal(0)
  animatePaper(700)
}
// Dividers split the paper into conversations. A short stroke extends both
// ways along its direction until it meets another divider. The paper has no
// edge, so an end that meets nothing runs on indefinitely.
const dividers=[], reach=1e6
const cross=(a,b)=>a[0]*b[1]-a[1]*b[0]
function divide(){
  if(switching || !active || (journal && (inkFailed || drag?.mark)))return
  const mark=marks.at(-1), p=mark?.points||[]
  const a=p[0], b=p.at(-1)
  const length=a ? Math.hypot(b[0]-a[0],b[1]-a[1]) : 0
  if(length*scale<30){
    add('Pencil','Draw a short line, then press Command + Shift + I.',red)
    return
  }
  const d=[(b[0]-a[0])/length,(b[1]-a[1])/length], mid=[(a[0]+b[0])/2,(a[1]+b[1])/2]
  function ray(sign){
    let best=reach
    for(const {from,to} of dividers){
      const e=[to[0]-from[0],to[1]-from[1]], w=[from[0]-mid[0],from[1]-mid[1]]
      const den=sign*cross(d,e)
      if(Math.abs(den)<1e-9)continue
      const t=cross(w,e)/den, u=sign*cross(w,d)/den
      if(t>0 && u>=0 && u<=1)best=Math.min(best,t)
    }
    return best
  }
  const back=ray(-1), ahead=ray(1)
  undoMark()
  dividers.push({from:[mid[0]-d[0]*back,mid[1]-d[1]*back],to:[mid[0]+d[0]*ahead,mid[1]+d[1]*ahead],
    origin:back,color:mark.color,start:performance.now()})
  // The new conversation takes the side away from the current one, clear of
  // the divider by a fixed gap.
  let n=[-d[1],d[0]]
  if(active.number){
    // Use the same heading as ownerAt, even when a long exchange has
    // extended the bottom of the session across the new divider.
    if((active.x-mid[0])*n[0]+(active.y-mid[1])*n[1]>0)n=[-n[0],-n[1]]
  }else if(n[0]+n[1]<0)n=[-n[0],-n[1]]
  const w=750, h=200, offset=60+(Math.abs(n[0])*w+Math.abs(n[1])*h)/2
  const side=sign=>({x:mid[0]+sign*n[0]*offset-w/2+30,y:mid[1]+sign*n[1]*offset-h/2+54,open:true})
  if(!active.number){
    region=side(-1)
    place(active)
  }
  region=side(1)
  newSession()
  animatePaper(1200)
}
// Grow from the original stroke outward and visit only the stretch that
// crosses the window, so an unbounded divider costs one screen of dabs.
function drawDivider(v,i){
  const {from,to,origin,color,start}=v
  const total=Math.hypot(to[0]-from[0],to[1]-from[1])
  const d=[(to[0]-from[0])/total,(to[1]-from[1])/total]
  const grown=(now-start)*2.5, seed=(i+1)*7919
  const view=[-X/scale-20,-Y/scale-20,(W-X)/scale+20,(H-Y)/scale+20]
  let lo=Math.max(0,origin-grown), hi=Math.min(total,origin+grown)
  for(const k of [0,1]){
    if(Math.abs(d[k])<1e-9){
      if(from[k]<view[k] || from[k]>view[k+2])return
      continue
    }
    const p=(view[k]-from[k])/d[k], q=(view[k+2]-from[k])/d[k]
    lo=Math.max(lo,Math.min(p,q)); hi=Math.min(hi,Math.max(p,q))
  }
  const angle=Math.atan2(d[1],d[0])
  for(let n=Math.ceil(lo/12);n*12<=hi;n++){
    const jag=noise(seed+n*13)*3
    pencilDab(from[0]+d[0]*n*12-d[1]*jag,from[1]+d[1]*n*12+d[0]*jag,
      angle+(n%2?.35:-.35),seed+n*47,1,color,.85)
  }
}
function reveal(y){
  const x=X+active.x*scale
  const unit=scale*active.factor
  const width=active.width*unit
  X+=Math.max(arrowMargin,Math.min(W-24-width,x-30*unit))-(x-30*unit)
  const limit=paperBottom()-47
  const start=Y+active.y*scale
  const bottom=start+y*unit
  if(start>limit-35 || bottom<60)Y=Math.max(95,54*unit+35)-active.y*scale
  if(Y+active.y*scale+y*unit>limit)Y=limit-active.y*scale-y*unit
}
function activate(id,initial){
  if(active)active.drafts[mode]=input.value
  handleFocus=exchangeFocus=null
  const old=sessions.get(id)
  active=old||{id,x:0,y:0,pen:{x:0,y:0},width:750,factor:1,entries:[],tail:0,drafts:{},subject:''}
  sessions.set(id,active)
  entries=active.entries
  drafts=active.drafts
  mode='think'
  input.value=drafts.think||''
  switching=false; picker=null; busy=false
  arrowStart=performance.now()
  animatePaper(400)
  if(!initial && !old)place(active)
  input.focus()
  refresh(500)
}
function newSession(){
  if(switching)return
  picker=null
  if(!active.number){place(active);select('think');return}
  switching=true
  send('new')
}
function centerSession(s){
  const width=s.width*s.factor*scale
  return Math.max(arrowMargin,(W-width)/2)-(s.x-30*s.factor)*scale
}
function choose(session,jump=false){
  if(switching || !session)return
  picker=null
  if(jump){X=centerSession(session);Y=Math.max(95,54*scale*session.factor+35)-session.y*scale}
  if(session===active)select('think')
  else {switching=true; send('select',session.id)}
  refresh()
}
const directions={ArrowLeft:[-1,0],ArrowRight:[1,0],ArrowUp:[0,-1],ArrowDown:[0,1]}
function navigateSession([dx,dy]){
  if(!active?.number || switching || drag)return
  // Navigate by the middle of each heading row. Additional replies should
  // never move a conversation into a different direction.
  let best=Infinity, next
  for(const s of sessions.values()){
    if(!s.number || s===active)continue
    const x=s.x-active.x+(s.width/2-30)*s.factor-(active.width/2-30)*active.factor
    const y=s.y-active.y-30*(s.factor-active.factor)
    const forward=x*dx+y*dy, sideways=Math.abs(x*dy-y*dx)
    if(forward<=0 || sideways>forward)continue
    const score=forward+2*sideways
    if(score<best){best=score;next=s}
  }
  if(!next)return
  // Pan just enough to reveal the destination without disturbing zoom.
  const unit=scale*next.factor
  const left=X+next.x*scale-30*unit, top=Y+next.y*scale-54*unit
  X+=Math.max(arrowMargin,Math.min(W-24-next.width*unit,left))-left
  Y+=Math.max(36,Math.min(paperBottom()-47-135*unit,top))-top
  choose(next)
}

// A single overlay belongs to the current selection, never to the sketch
// layer. Repainting removes the old arrow without touching freehand marks.
function drawContextArrow(){
  if(!active?.number)return
  const unit=scale*active.factor
  const t=(now-arrowStart)/390
  const left=X+(active.x-30*active.factor)*scale
  const right=left+active.width*unit
  const top=Y+(active.y-54*active.factor)*scale
  const bottom=top+sessionHeight(active)*unit
  if(bottom<0 || top>H-118 || right<0 || left>W)return
  const size=Math.min(1,Math.max(.68,scale))
  const fromRight=left<135*size && W-right>=135*size
  const y=Math.min(bottom-5,Math.max(48,top+Math.max(27,26*unit)))
  ctx.save()
  ctx.translate(fromRight?right+8:left-8,y)
  ctx.scale(fromRight?-size:size,size)
  // Several passes give the shaft and broad arrowhead a waxy pencil edge.
  const shaft=[[ -116,-31],[-109,-25],[-101,-19],[-91,-13],[-80,-8],[-68,-4],
    [-55,-1],[-42,1],[-28,2],[-14,1],[0,0]]
  stroke(shaft,red,8.5,t*1.65,31)
  stroke(shaft.map(([x,y])=>[x,y+2]),red,3.8,(t-.04)*1.65,57)
  stroke([[-31,-21],[-22,-14],[-12,-8],[0,0],[-10,8],[-20,16],[-29,24]],
    red,9,(t-.59)*2.5,76)
  stroke([[-21,-10],[-5,0],[-21,13]],red,5,(t-.78)*4.6,85)
  ctx.restore()
}
function showSessions(arg){
  const all=[...sessions.values()].filter(s=>s.number)
  if(arg){
    const session=all.find(s=>s.number===Number(arg.replace(/^#/,'')))
    if(session){choose(session,true);return}
  }
  picker={all,page:0,time:performance.now()}
  refresh(500)
}
function drawPicker(){
  const {all,page,time}=picker
  const x=W/2-225,y=72,t=(now-time)/350
  const items=all.slice(page*8,page*8+8)
  const bottom=y+83+items.length*39
  ctx.save()
  ctx.shadowColor='#3d392424';ctx.shadowBlur=16
  ctx.fillStyle='#fcfaf2';ctx.fillRect(x-24,y-20,500,bottom-y+80)
  ctx.restore()
  function option(str,a,b,c,action){
    const end=label(str,a,b,c,1,t)
    controls.push([a-4,b-8,end-a+10,34,action])
  }
  label('Think sessions',x,y,ink,1.2,t)
  option('Close',x+386,y,ink,()=>{picker=null;refresh()})
  line(x,y+34,x+445,y+32,'#94918b',1.6,t)
  items.forEach((s,i)=>{
    const str='Think #'+s.number+'   '+(s.subject||'Empty').slice(0,22)
    option(str,x,y+54+39*i,s===active?blue:ink,()=>choose(s,true))
  })
  option('+ New',x,bottom,blue,newSession)
  option('History',x+112,bottom,green,()=>{picker=null;send('history');refresh()})
  if(page)option('Back',x+296,bottom,ink,()=>{picker.page--;refresh()})
  if(all.length>(page+1)*8)option('Next',x+382,bottom,ink,()=>{picker.page++;refresh()})
}
// Each touch leaves a short graphite stroke and loose grains at its edges.
// Seed the pressure and spacing by position so finished marks stay put.
function pencilDab(x,y,angle,seed,pressure,c,alpha){
  const length=2.7+noise(seed+1)*2
  ctx.save()
  ctx.translate(x+noise(seed+2)*2.3,y+noise(seed+3)*2.3)
  ctx.rotate(angle+noise(seed+4)*.55)
  ctx.globalAlpha=alpha*pressure
  ctx.fillStyle=c
  stroke([[-length/2,.3],[0,-.2],[length/2,0]],c,3.4+noise(seed+5),1,seed)
  ctx.globalAlpha*=.65
  for(let k=0;k<18;k++){
    const j=seed+6+k*2
    ctx.fillRect(noise(j)*(length+4),noise(j+1)*4.7,.85,.58)
  }
  ctx.restore()
}
function pencilBorder(number,current,height,top,progress,unit,frameWidth){
  const graphite=current?'#5f6266':'#787673'
  const half=height/2
  ctx.save()
  const dab=(x,y,vertical,seed,pressure)=>
    pencilDab(x,y,vertical?Math.PI/2:0,seed,pressure,graphite,current?.78:.59)
  const seed=number*100003
  if(top-54*unit>=-6){
    const dots=Math.ceil(frameWidth/12)
    for(let i=0;i<=dots;i++){
      const t=i/dots
      if(t>progress/.6)break
      dab(-30+frameWidth*t,-54+Math.sin(t*13)*.9,false,seed+i*47,1)
    }
  }
  // Only draw the visible part of long conversations. Ease off the
  // pencil during the last few dots before the halfway point.
  const first=Math.max(1,Math.floor((54-top/unit-6)/12))
  const end=Math.min(half*(progress-.6)/.4,54+(H-top)/unit+6)
  for(let i=first;i*12<=end;i++){
    const d=i*12
    const pressure=Math.min(1,(half-d+6)/Math.min(60,half*.5))
    dab(-30+Math.sin(i*.4),-54+d,true,seed+4000+i*47,pressure)
    dab(frameWidth-30+Math.sin(i*.5),-54+d,true,seed+8000+i*47,pressure)
  }
  ctx.restore()
}
function drawSession(s,animated){
  if(!s.number || (animated && !s.moving?.length))return
  const left=X+s.x*scale, top=Y+s.y*scale
  const unit=scale*s.factor, height=sessionHeight(s),frameWidth=s.width

  const progress=Math.min(1,Math.max(0,(now-s.started)/520))
  const current=s===active
  ctx.save()
  ctx.translate(s.x,s.y)
  ctx.scale(s.factor,s.factor)
  const start=links.length
  if(!animated){
    s.moving=[]
    // Sessions opened by a divider are framed by the dividers themselves.
    if(clickTool && !s.open)pencilBorder(s.number,current,height,top,progress,unit,frameWidth)
    label('Think #'+s.number,0,-38,current?blue:ink,1.08,progress)
    if(current)line(0,-12,98,-13,blue,1.9,progress)
    if(!clickTool)links.push([left-20*unit,top-54*unit,148*unit,48*unit,()=>choose(s)])
  }
  for(const entry of animated?s.moving:s.entries){
    const inMotion=entry.start+entry.duration>now || entry.animatingUntil>now ||
      entry.shake+210>now || entry.motion?.time+340>now || entry.flight?.hit+dustTime>now
    if(!animated && inMotion){
      s.moving.push(entry)
      moving=true
      continue
    }
    // Transfer the finished entry and its targets back to paper next frame.
    if(animated && !inMotion)dirty=true
    if(entry.flight && now>=entry.flight.hit+dustTime)entry.flight=null
    const offset=entry.flight?flightOffset(entry,now):motionOffset(entry,now)
    if(entry.flight?.bounce)rejectionTrace(entry,left,top,unit)
    if(entry.shake && now>=entry.shake){
      const t=(now-entry.shake)/210
      if(t>=1)entry.shake=null
      else offset.x+=Math.sin(t*Math.PI*6)*4*(1-t)
    }
    const x=entry.x+offset.x
    if(x*unit+left>W+16 || (x+entry.span)*unit+left<0)continue
    ctx.save()
    ctx.translate(x,offset.y)
    if(offset.lift || offset.squash)liftInk(entry,offset)
    if(animated && (entry.flight || entry.start+entry.duration>now || entry.animatingUntil>now)){
      drawEntry(entry,left+x*unit,top+offset.y*unit,current && !offset.lift && !offset.squash,unit)
    }
    else{
      ctx.globalAlpha=inkOpacity(entry)
      settledInk(entry,left+x*unit,top+offset.y*unit,current,unit)
      ctx.globalAlpha=1
    }
    if(entry.flight){
      const bounce=entry.flight.bounce
      graphite(entry,offset.age,bounce ? (bounce.fixed ? .35 : .55) : 1)
    }
    if(pinned(s,entry)){
      const y=entry.top+8
      line(-13,y,-19,y+14,red,2.4)
      stroke([[-16,y-5],[-9,y-2],[-11,y+5],[-18,y+2],[-16,y-5]],red,4)
    }
    if(entry===exchangeFocus)line(-12,entry.top,-12,entry.top+24,red,3)
    ctx.restore()
  }
  if(clickTool && animated){
    for(let i=start;i<links.length;i++)links[i][6]={s}
  }else if(clickTool){
    // Hit-test in screen pixels so the grips remain usable when zoomed out.
    const bounds=[left-30*unit,top-54*unit,frameWidth*unit,height*unit]
    const targets=[]
    for(const dx of [-1,1])for(const dy of [-1,1]){
      const x=dx<0 ? -30 : frameWidth-30, y=dy<0 ? -54 : height-54
      ctx.save()
      ctx.translate(x,y)
      ctx.scale(1/unit,1/unit)
      stroke([[-dx*10,0],[0,0],[0,-dy*10]],current?blue:ink,2.6,progress)
      ctx.restore()
      targets.push([left+x*unit-12,top+y*unit-12,24,24,()=>choose(s),
        dx===dy?'nwse-resize':'nesw-resize',{s,dx,dy,height}])
    }
    // A side drag rewraps the text without changing the pencil size.
    for(const dx of [-1,1]){
      const x=dx<0?-30:frameWidth-30
      const h=Math.min(height*unit/2,110)
      line(x,-54+(h-8)/unit,x,-54+(h+8)/unit,current?blue:ink,2.8/unit,progress)
      targets.push([left+x*unit-9,bounds[1]+12,18,bounds[3]-24,()=>choose(s),'ew-resize',{s,dx,dy:0,height}])
    }
    // Preserve short clicks on embedded links. Dragging them moves the sheet.
    for(const link of links.splice(start)){
      link[6]={s}
      targets.push(link)
    }
    targets.push([...bounds,()=>choose(s),'grab',{s}])
    links.unshift(...targets)
  }
  ctx.restore()
}

function transformSession(d,x,y){
  const {s,dx,dy,height}=d.target
  const u=(x-d.x)/scale,v=(y-d.y)/scale
  if(!d.moved && Math.hypot(x-d.x,y-d.y)<4)return
  d.moved=true
  if(!dx){
    paper.style.cursor='grabbing'
    s.x=d.left+u
    s.y=d.top+v
  }else{
    const w=clamp(d.width*d.factor+u*dx,96,6000)
    const h=Math.max(45,height*d.factor+v*dy)
    // Side grips preserve lettering size. Corners track both axes, adjusting
    // the letter scale only as needed to fit the requested height.
    if(!dy){
      reflowSession(s,clamp(w/d.factor,384,6000))
      s.minHeight=0
    }else{
      s.factor=clamp(h/height,.25,Math.min(4,w/384))
      reflowSession(s,w/s.factor)
      const fit=h/Math.max(135,s.tail+65)
      if(fit<s.factor){
        s.factor=Math.max(.25,fit)
        reflowSession(s,w/s.factor)
      }
      s.minHeight=h/s.factor
    }
    const fixedX=d.left+(dx>0?-30:d.width-30)*d.factor
    s.x=fixedX-(dx>0?-30:s.width-30)*s.factor
    if(dy){
      const fixedY=d.top+(dy>0?-54:height-54)*d.factor
      s.y=fixedY-(dy>0?-54:sessionHeight(s)-54)*s.factor
    }
  }
  refresh()
}
