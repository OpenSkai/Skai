const stillCover=matchMedia('(prefers-reduced-motion: reduce)')

function writeTitle(){
  const brush=cover.querySelector('h1 canvas').getContext('2d')
  brush.scale(2,2)
  brush.lineCap=brush.lineJoin='round'
  const logo=new Image()
  const artwork=document.createElement('canvas')
  artwork.width=brush.canvas.width
  artwork.height=brush.canvas.height
  // Trace the source artwork in a 610 by 179.4 coordinate space.
  const strokes=[
    ['M94 34C40 21 4 142 68 126C119 114 142 28 84 34',36,390],
    ['M154 69L145 167',26,125],['M151 84C190 46 216 111 152 108',24,170],
    ['M214 90C282 78 232 40 215 85Q206 133 255 99',26,185],
    ['M276 70L273 111Q303 39 314 113',24,180],
    ['M405 44C390 3 316 53 367 69C457 100 359 155 338 111',32,310],
    ['M438 38L431 129',23,110],['M476 66L436 99L482 127',22,120],
    ['M535 77C512 42 465 143 526 98L534 82Q537 112 550 112',23,190],
    ['M574 69Q568 102 575 124',25,85],['M572 42L575 40',25,55]
  ]
  const line=cover.querySelector('.underline')
  if(!stillCover.matches)line.style.clipPath='inset(0 100% 0 0)'
  const paths=strokes.map(([d,width,duration])=>{
    const guide=document.createElementNS('http://www.w3.org/2000/svg','path')
    guide.setAttribute('d',d)
    return {stroke:new Path2D(d),length:guide.getTotalLength(),width,duration}
  })

  // Advance only the active stroke. A busy launch frame shouldn't skip a letter.
  let last,index=0,elapsed=0
  function draw(time){
    if(cover.inert)return
    elapsed+=last===undefined?0:Math.min(time-last,32)
    last=time
    // Paint real pixels every frame. WebKit can cache an HTML element's
    // SVG mask even while the underlying stroke offsets are changing.
    brush.globalCompositeOperation='source-over'
    while(index<paths.length && elapsed>=paths[index].duration){
      elapsed-=paths[index++].duration
    }
    brush.clearRect(0,0,610,180)
    if(index===paths.length){
      brush.drawImage(artwork,0,0,610,179.5)
      line.animate([{clipPath:line.style.clipPath},{clipPath:'inset(0)'}],
        {duration:230,fill:'forwards'}).onfinish=()=>{
          if(!cover.inert)cover.querySelector('.doodles').hidden=false
        }
      return
    }
    for(let i=0;i<=index;i++){
      const {stroke,length,width,duration}=paths[i]
      if(i===index && !elapsed)break
      brush.lineWidth=width
      brush.setLineDash(i===index?[length*elapsed/duration,length+1]:[])
      brush.stroke(stroke)
    }
    brush.globalCompositeOperation='source-in'
    brush.drawImage(artwork,0,0,610,179.5)
    requestAnimationFrame(draw)
  }
  logo.onload=()=>{
    // Lift the JPEG background to white so multiply preserves the paper grain.
    const c=artwork.getContext('2d')
    c.scale(2,2)
    c.drawImage(logo,-280.6,-113.9,1171.2,390.4)
    c.globalCompositeOperation='lighter'
    c.fillStyle='#080808'
    c.fillRect(0,0,610,180)
    if(stillCover.matches)brush.drawImage(artwork,0,0,610,179.5)
    else requestAnimationFrame(()=>requestAnimationFrame(draw))
  }
  logo.src='wordmark.jpg'
}
writeTitle()

// Keep the rightmost edge of every rub. A return stroke can take away
// more ink, but it must never bring an erased letter back.
function eraseCover(finish){
  const title=cover.querySelector('h1').getBoundingClientRect()
  const top=title.top-12, bottom=cover.querySelector('nav').getBoundingClientRect().bottom
  const span=bottom-top, step=4, radius=title.width*.083
  const rows=new Float32Array(Math.ceil(span/step)+1)
  rows.fill(Math.max(0,title.left-110))
  const curls=document.createElement('canvas')
  const margin=140
  curls.width=(title.width+2*margin)*2
  curls.height=(span+2*margin)*2
  Object.assign(curls.style,{left:title.left-margin+'px',top:top-margin+'px',
    width:curls.width/2+'px',height:curls.height/2+'px',pointerEvents:'none'})
  cover.after(curls)
  const c=curls.getContext('2d')
  c.scale(2,2)
  c.translate(margin-title.left,margin-top)
  c.lineCap='round'
  const crumbs=[]
  function scatter(x,y,dir,time){
    const rand=Math.random
    crumbs.push({x,y,time,dx:8+rand()*25,dy:dir*(6+rand()*20),
      spin:(rand()-.5)*6,size:.55+rand()*.75})
  }
  function paintCrumbs(time){
    c.clearRect(title.left-margin,top-margin,curls.width/2,curls.height/2)
    while(crumbs.length && time-crumbs[0].time>490)crumbs.shift()
    for(const p of crumbs){
      const age=(time-p.time)/490, travel=1-(1-age)**4
      c.save()
      c.translate(p.x+p.dx*travel,p.y+p.dy*travel+age*age*14)
      c.rotate(p.spin*travel)
      c.scale(p.size,p.size)
      c.globalAlpha=.8*Math.min(1,(1-age)*2)
      c.beginPath()
      c.moveTo(-4,1)
      c.bezierCurveTo(-1,-5,1,5,4,-1)
      c.strokeStyle='#665e54'
      c.lineWidth=2.2
      c.stroke()
      c.strokeStyle='#c8baaa'
      c.lineWidth=1.1
      c.stroke()
      c.restore()
    }
  }

  const strokes=14, duration=strokes*132
  let elapsed=0,last,previous,travel=0
  function draw(time){
    elapsed+=last===undefined?0:Math.min(32,time-last)
    last=time
    const t=Math.min(1,elapsed/duration)
    const v=(1-Math.cos(t*strokes*Math.PI))/2
    const y=top+span*v
    const slant=85+36*Math.cos(t*13)
    const x=title.left-105+(title.width+185)*t+(0.5-v)*slant+9*Math.sin(t*19)
    if(!previous)previous={x,y}
    const distance=Math.hypot(x-previous.x,y-previous.y)
    const samples=Math.max(1,Math.ceil(distance/5))
    for(let n=1;n<=samples;n++){
      const a=previous.x+(x-previous.x)*n/samples
      const b=previous.y+(y-previous.y)*n/samples
      for(let i=0;i<rows.length;i++){
        const dy=top+i*step-b
        if(Math.abs(dy)<radius)rows[i]=Math.max(rows[i],a+Math.sqrt(radius*radius-dy*dy))
      }
      travel+=distance/samples
      if(travel>26 && a+radius>title.left && a+radius<title.right){
        scatter(a+radius-6,b,Math.sign(y-previous.y),elapsed)
        travel=0
      }
    }
    previous={x,y}
    // Continue the wipe to both window edges, including on wide displays.
    const lead=Math.max(0,1-t/.105)**2
    const tail=Math.max(0,(t-.895)/.105)**2
    const front=x=>Math.round(x*(1-lead)*(1-tail)+innerWidth*tail)+'px'
    const edge=Array.from(rows,(x,i)=>front(x)+' '+(top+i*step)+'px')
    cover.style.clipPath='polygon(100% 0,100% 100%,'+front(rows.at(-1))+' 100%,'+
      edge.reverse().join(',')+','+front(rows[0])+' 0)'
    paintCrumbs(elapsed)
    if(t<1)requestAnimationFrame(draw)
    else{
      curls.remove()
      finish()
    }
  }
  requestAnimationFrame(draw)
}

function openPaper(){
  if(cover.inert)return
  cover.inert=true
  refresh()
  input.focus()
  const finish=()=>{
    cover.hidden=true
    cover.replaceChildren()
    refresh()
  }
  if(stillCover.matches){finish();return}
  document.querySelectorAll('.underline,.doodles svg *').forEach(el=>{
    for(const animation of el.getAnimations())animation.pause()
  })
  eraseCover(finish)
}
document.querySelector('#begin').onclick=openPaper
document.querySelector('#history').onclick=()=>{openPaper();send('history')}
input.addEventListener('input',openPaper)
