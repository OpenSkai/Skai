// Reserve the final layout immediately. Only the drawing travels.
const flightTime=440, dustTime=480
function launchReply(s,e,moves){
  if(moves.size<2 || e.options.kind!=='reply' || !e.parent?.options.live ||
     s!==active || matchMedia('(prefers-reduced-motion: reduce)').matches)return
  const dest=moves.get(e), blocks=[heading,...s.entries]
  const unit=scale*s.factor
  const left=-(X+s.x*scale)/unit, top=-(Y+s.y*scale)/unit
  const right=left+W/unit, bottom=top+(H-118)/unit
  // Prefer a visible writing spot even if another edge is closer.
  const score=p=>distance(dest,p)+5*(Math.max(0,left-p.x)+Math.max(0,p.x+p.span-right)+
    Math.max(0,top-p.top)+Math.max(0,p.end-bottom))
  const visible=boxAt(e,Math.max(left+8,Math.min(dest.x,right-e.span-8)),
    Math.max(top+8,Math.min(dest.top,bottom-(dest.end-dest.top)-8)))
  const stage=[dest,visible].flatMap(box=>axes.map(axis=>sweep(box,blocks,axis)))
    .filter(p=>distance(dest,p)>1 && ownerAt(s.x+p.x*s.factor,s.y+p.top*s.factor,s)===s)
    .sort((a,b)=>score(a)-score(b))[0]
  if(!stage)return
  const hit=e.start+e.duration+flightTime
  e.flight={dx:stage.x-dest.x,dy:stage.top-dest.top,hit}
  refresh(hit-e.start+dustTime+40)
}
function flightOffset(e,time){
  const {dx,dy,hit}=e.flight
  const t=clamp(1+(time-hit)/flightTime,0,1)
  const remaining=1-t*t*(3-2*t)
  const lift=4*t*(1-t)
  return {x:dx*remaining,y:dy*remaining-72*lift,lift,age:time-hit}
}
function liftInk(e,lift){
  const x=e.span/2,y=(e.top+e.end)/2
  ctx.save()
  ctx.fillStyle='rgba(53,49,42,'+(.105*lift)+')'
  ctx.beginPath()
  ctx.ellipse(x+10*lift,y+72*lift,e.span*.46,Math.min(32,(e.end-e.top)*.22),0,0,2*Math.PI)
  ctx.fill()
  ctx.restore()
  ctx.translate(x,y)
  ctx.rotate(.045*lift*(e.flight.dx<0?1:-1))
  ctx.scale(1+.115*lift,1+.115*lift)
  ctx.translate(-x,-y)
}
function graphite(e,age){
  const t=age/dustTime
  if(t<0 || t>=1)return
  ctx.save()
  ctx.fillStyle=ink
  for(let i=0;i<60;i++){
    const seed=e.handle*97+i*13
    const u=Math.min(1,t*(1.35+noise(seed)))
    const side=i%3===0, sign=i%2?1:-1
    const spread=(1-(1-u)**3)*(38+noise(seed+1)*54)
    const x=side ? (sign>0?e.span:0)+sign*spread :
      (.5+noise(seed+2))*e.span+spread*noise(seed+3)
    const y=(side?e.top+(.5+noise(seed+4))*(e.end-e.top-24):
      sign>0?e.end-28:e.top)+spread*(side?noise(seed+5):sign*.5)-52*u*(1-u)+14*u*u
    const r=(1-u)*(.5+noise(seed+6)+.55)
    ctx.globalAlpha=(1-u)*.68
    ctx.beginPath()
    ctx.ellipse(x,y,2.3*r,r,noise(seed+7)*6,0,2*Math.PI)
    ctx.fill()
  }
  ctx.restore()
}
