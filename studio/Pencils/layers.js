// The original canvas receives pointer events. Two transparent layers above
// it let moving ink and the editor repaint without disturbing settled ink.
const cover=document.querySelector('#cover')
const baseCanvas=document.querySelector('#paper')
const motionCanvas=document.querySelector('#motion')
const editorCanvas=document.querySelector('#editor')
let dirty=true,chromeKey='',paperLinks=[],dockControls=[],moving=false
let paperUntil=0,guidePositions

function sizeLayers(d){
  for(const canvas of [baseCanvas,motionCanvas,editorCanvas]){
    canvas.width=innerWidth*d;canvas.height=H*d
    canvas.style.width=innerWidth+'px';canvas.style.height=H+'px'
    const c=canvas.getContext('2d')
    c.scale(d,d)
    c.lineCap=c.lineJoin='round'
  }
  chromeKey=''
}

function refreshEditor(){
  if((cover.inert || !chromeKey) && !frame)frame=requestAnimationFrame(render)
}
function refresh(ms=0){
  dirty=true
  until=Math.max(until,performance.now()+ms)
  refreshEditor()
}
function animatePaper(ms){
  paperUntil=Math.max(paperUntil,performance.now()+ms)
  refresh(ms)
}

function world(animated){
  ctx.save()
  ctx.beginPath()
  ctx.rect(0,0,W,paperBottom())
  ctx.clip()
  ctx.translate(X,Y);ctx.scale(scale,scale)
  for(const s of sessions.values())drawSession(s,animated)
  // Fresh pencil strokes stay visible ahead of the cover eraser.
  const drawingOverCover=cover.inert && !cover.hidden && marks.length>0
  if(drawingOverCover && !animated)moving=true
  if(!animated)dividers.forEach(drawDivider)
  if(animated===drawingOverCover)marks.forEach(m=>stroke(m.points,m.color,m.size))
  if(!animated){
    ctx.setTransform(devicePixelRatio,0,0,devicePixelRatio,0,0)
    if(clickTool)drawContextArrow()
  }
  ctx.restore()
}

function render(time){
  now=time;frame=null
  ctx=baseCanvas.getContext('2d')
  const key=[color,size,clickTool,guide].join('/')
  if(key!==chromeKey){
    chromeKey=key
    ctx.clearRect(0,paperBottom(),innerWidth,118)
    controls=[]
    dock()
    dockControls=controls
    if(guide)instructions()
  }
  if(dirty){
    dirty=now<paperUntil
    guidePositions=null
    levels=readingSet()
    links=[]
    moving=false
    ctx.clearRect(0,0,W,paperBottom())
    world(false)
    paperLinks=links
    motionCanvas.getContext('2d').clearRect(0,0,innerWidth,H)
  }
  links=paperLinks
  if(moving){
    links=[]
    ctx=motionCanvas.getContext('2d')
    ctx.clearRect(0,0,W,paperBottom())
    world(true)
    links=links.concat(paperLinks)
  }
  ctx=editorCanvas.getContext('2d')
  ctx.clearRect(0,0,innerWidth,H)
  controls=dockControls.slice()
  drawComposer()
  if(picker){controls=[];links=[];drawPicker()}
  ctx=baseCanvas.getContext('2d')
  if(now<until || dirty || moving)refreshEditor()
}

// Limit backing storage to 32 MiB at 4 bytes/pixel. A tall note only
// rasterizes the visible slice and a small margin for scrolling.
const inkCache=new Map(),pixelBudget=8*1024*1024
let pixels=0
function discardInk(e){
  const old=inkCache.get(e)
  if(!old)return
  pixels-=old.image.width*old.image.height
  old.image.width=old.image.height=0
  inkCache.delete(e)
}
function settledInk(e,left,origin,interactive,unit){
  const y=origin+e.top*unit
  const height=(e.end-e.top)*unit
  if(y>paperBottom()+16 || y+height<0)return
  const d=devicePixelRatio
  const w=Math.ceil((e.inkWidth+32)*unit*d)
  const low=Math.max(-16*unit,-y),high=Math.min(height+16*unit,paperBottom()-y)
  let cached=inkCache.get(e)
  if(cached && (cached.d!==d || (!zoomTimer && cached.unit!==unit) ||
      low/unit<cached.low/cached.unit-1e-6 || high/unit>cached.high/cached.unit+1e-6)){
    discardInk(e)
    cached=null
  }
  if(!cached){
    const start=Math.floor(Math.max(-16*unit,low-180)*d)/d
    const h=Math.ceil((Math.min(height+16*unit,high+180)-start)*d)
    if(!w || h<=0 || w*h>pixelBudget || w>8192 || h>8192){
      drawEntry(e,left,origin,interactive,unit)
      return
    }
    while(pixels+w*h>pixelBudget)discardInk(inkCache.keys().next().value)
    const image=document.createElement('canvas')
    image.width=w;image.height=h
    const previous=ctx,targets=[]
    ctx=image.getContext('2d')
    try{
      ctx.scale(unit*d,unit*d)
      ctx.translate(16,-e.top-start/unit)
      ctx.lineCap=ctx.lineJoin='round'
      drawEntry(e,0,-e.top*unit,true,unit,targets,start,h/d+start)
    }finally{ctx=previous}
    pixels+=w*h
    cached={image,unit,d,low:start,high:start+h/d,targets}
  }
  inkCache.delete(e)
  inkCache.set(e,cached)
  const {image,targets,unit:resolution}=cached
  ctx.drawImage(image,-16,e.top+cached.low/resolution,image.width/(d*resolution),image.height/(d*resolution))
  const ratio=unit/resolution
  if(interactive)for(const [x,b,w,h,action] of targets){
    if(y+(b+h)*ratio>=0 && y+b*ratio<paperBottom())links.push([left+x*ratio,y+b*ratio,w*ratio,h*ratio,action])
  }
}
