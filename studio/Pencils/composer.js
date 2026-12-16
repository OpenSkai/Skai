// Store the margins relative to the window so the dock follows window resizes.
let composerMargins=null, composerRect
const clamp=(v,min,max)=>Math.max(min,Math.min(max,v))
function composerLayout(){
  const m=composerMargins
  const left=m?clamp(m.left,370,W-284):Math.min(Math.max(390,W/2-200),470)-15
  const right=m?clamp(W-m.right,left+268,W-16):Math.min(W-126,left+720)
  const rows=wrap(input.value,right-left-74,1.08)
  const bottom=m?clamp(H-m.bottom,272,H-14):H-26
  const top=m?clamp(H-m.top,194,bottom-78):bottom-84-28*Math.min(3,rows.length-1)
  return {left,right,top,bottom,rows}
}
// Keep incoming replies above a manually expanded input area.
function paperBottom(){
  return composerMargins?Math.min(H-118,composerLayout().top-10):H-118
}
function resizeComposer(d,x,y){
  const {left,right,top,bottom}=d.box
  const u=x-d.x,v=y-d.y
  composerMargins={
    left:d.dx<0?clamp(left+u,370,right-268):left,
    right:W-(d.dx>0?clamp(right+u,left+268,W-16):right),
    top:H-(d.dy<0?clamp(top+v,194,bottom-78):top),
    bottom:H-(d.dy>0?clamp(bottom+v,top+78,H-14):bottom)
  }
  refresh()
}
function drawComposer(t,p){
  const {left:L,right:R,top:T,bottom:B,rows}=composerRect
  const left=L+15,right=R-14
  const tag=busy?status:mode==='think'?(active?.number?'Think #'+active.number:'Think'):
    (mode==='human'?'Human':'Act')+(writes?'  /  writes enabled':'  /  read only')
  const tagText=wrap(tag,right-left-90,.87)[0]
  label(tagText,left,T+12,busy?green:ink,.87,Math.min(p,t))
  if(!busy && mode==='think')controls.push([left-4,T+6,width(tagText,.87)+10,25,()=>showSessions()])
  label(busy?'/stop':'/help',right-57,T+12,busy?red:ink,.86,t)
  controls.push([right-64,T+5,66,26,()=>command(busy?'/stop':'/help')])
  line(left,B-11,right,B-12,color,2.6,t)

  const offsets=[]
  let offset=0
  for(const r of rows){
    offsets.push(offset)
    offset+=r.length
    if(input.value[offset]==='\n')offset++
  }
  const caret=offsets.findLastIndex(start=>start<=input.selectionEnd)
  const capacity=Math.max(1,1+Math.floor((B-T-78)/28))
  const first=Math.max(0,Math.min(rows.length-capacity,caret))
  const visible=rows.slice(first,first+capacity)
  const top=T+38
  if(!input.value)label('Message or /help',left,top,'#797366',1.07,t)
  else visible.forEach((r,i)=>label(r,left,top+i*28,color,1.08,i+first===caret?
    1-Math.max(0,1-(now-typed)/90)/Math.max(1,r.length):1))
  controls.push([left-6,top-7,right-left-32,B-top-5,(x,h)=>{
    const i=first+clamp(Math.round((h-top-10)/28),0,visible.length-1)
    let col=offsets[i], pen=left
    for(const ch of rows[i]){
      const w=glyph(ch).width*1.08
      if(x<pen+w/2)break
      pen+=w;col+=ch.length
    }
    input.setSelectionRange(col,col)
    refresh()
  },'text'])
  const cx=left+width(input.value.slice(offsets[caret],input.selectionEnd),1.08)
  const cy=top+28*(caret-first)
  if(t>1)line(cx,cy,cx-1,cy+20,color,1.6)
  const y=B-42
  stroke([[right-25,y+12],[right-4,y+12],[right-13,y+4],[right-4,y+12],[right-13,y+21]],color,2.8,t)
  controls.push([right-34,y-7,37,36,busy?()=>send('stop'):submit])

  // Fixed-size corner marks and edge targets stay independent of canvas zoom.
  const edges=[]
  for(const dx of [-1,1]){
    const x=dx<0?L:R
    for(const dy of [-1,1]){
      const h=dy<0?T:B
      stroke([[x-11*dx,h],[x,h],[x,h-11*dy]],'#888581',2.3,t)
      edges.push([x-10,h-10,20,20,null,dx===dy?'nwse-resize':'nesw-resize',null,{dx,dy}])
    }
    line(x,(T+B)/2-7,x,(T+B)/2+7,'#aaa39b',2.2,t)
    edges.push([x-8,T+10,16,B-T-20,null,'ew-resize',null,{dx,dy:0}])
  }
  for(const dy of [-1,1])edges.push([L+10,(dy<0?T:B)-6,R-L-20,12,null,'ns-resize',null,{dx:0,dy}])
  controls.unshift(...edges)
  controls.push([L,T,R-L,B-T,()=>{}])
}
