// Record pencil marks once per size so the same lines retrace on reverse scroll.
const skyline = document.querySelector('.skyline')
const pencil = skyline.getContext('2d')
const marks = []
let completed = 0
let cityProgress = 0

function drawCity(progress) {
  cityProgress = progress
  const target = Math.floor(progress * marks.length)
  if (target < completed) {
    pencil.save()
    pencil.resetTransform()
    pencil.clearRect(0,0,skyline.width,skyline.height)
    pencil.restore()
    completed = 0
  }
  while (completed < target) {
    const [path, opacity, weight] = marks[completed++]
    pencil.globalAlpha = opacity
    if (!weight) pencil.fill(path)
    else {
      pencil.lineWidth = weight
      pencil.stroke(path)
    }
  }
}

new ResizeObserver(() => {
  const w = skyline.clientWidth, h = skyline.clientHeight
  const scale = Math.min(devicePixelRatio, 2)
  skyline.width = w * scale
  skyline.height = h * scale
  marks.length = completed = 0
  const unit = h / 320
  const width = w / unit
  pencil.scale(unit * scale, unit * scale)
  pencil.lineCap = pencil.lineJoin = 'round'
  pencil.strokeStyle = '#272624'
  pencil.fillStyle = '#fcfbf7'
  let seed = 725
  const random = () => (seed = seed * 16807 % 2147483647) / 2147483647
  const jitter = (n=1) => (random() * 2 - 1) * n
  function line(x,y,a,b,opacity=.5,weight=1) {
    const path = new Path2D()
    const steps = Math.ceil(Math.hypot(a-x,b-y)/7)
    path.moveTo(x+jitter(),y+jitter())
    for(let i=1;i<=steps;i++) {
      path.lineTo(x+(a-x)*i/steps+jitter(.65),y+(b-y)*i/steps+jitter(.65))
    }
    marks.push([path,opacity,weight*(1+jitter(.23))])
  }
  function building(x,y,size,depth) {
    const right = x+size, tilt = jitter(4), slope = jitter(5)
    const edge = x+size*(.55+random()*.34)
    const shell = new Path2D()
    shell.moveTo(x,y)
    shell.lineTo(edge,y+slope)
    shell.lineTo(right,y)
    shell.lineTo(right+tilt,270)
    shell.lineTo(x+tilt,270)
    shell.closePath()
    marks.push([shell,.95,0])
    for(let i=0;i<2;i++){
      line(x-jitter(3),y,edge,y+slope,depth)
      line(edge,y+slope,right+jitter(3),y,depth)
      for(const k of [x,edge,right]) line(k,y+jitter(5),k+tilt,270+jitter(5),depth*.8)
    }
    if(random()<.35) line(x-8,y+2,right+13,y+slope,depth*.4)
    // Loose diagonal hatching and broken rows of windows.
    for(let j=y+5;j<268;j+=2+random()*3) {
      const dx = tilt*(j-y)/(270-y)
      line(edge+dx+jitter(2),j+3,right+dx+jitter(2),j-5,depth*random(),1.6)
    }
    const gap = 4+random()*5
    const vertical = random()<.26
    for(let k=x+4;k<edge-1;k+=gap) {
      if(vertical) line(k,y+5,k+tilt,270,depth*.7,1.5)
      else for(let j=y+7;j<265;j+=gap+1) {
        if(random()<.38) continue
        const dx = tilt*(j-y)/(270-y)
        line(k+dx,j,k+dx+jitter(),j+random()*5,depth*random(),2)
      }
    }
  }
  for(let layer=0;layer<3;layer++) {
    for(let x=-20;x<width;) {
      const size = 15+random()*44
      const depth = [.19,.48,.57][layer]
      const hill = Math.sin(x/width*Math.PI*2+.25)**2
      const y = 270-[45,32,9][layer]-random()*[85,124,42][layer]*(.37+hill)
      if (y<150) {
        const top = x+size*.45
        line(top+jitter(2),y-43-random()*20,top,y,depth)
        building(x+size*.31,y-26,size*.38,depth)
        building(x+size*.14,y-13,size*.72,depth)
      } else if (random()<.38) building(x+4,y-8,size*.38,depth)
      building(x,y,size,depth)
      x+=size*(.78+random()*.26)
    }
  }
  // Fit the roof to both supports, even when the sign resizes on phones.
  const sign = document.querySelector('.billboard')
  const center = sign.offsetLeft / unit
  const roof = (sign.offsetTop + sign.offsetWidth * 88 / 240) / unit
  const spanOnRoof = sign.offsetWidth * .8 / unit
  building(center-spanOnRoof/2,roof,spanOnRoof*.55,.43)
  building(center+spanOnRoof*.04,roof,spanOnRoof*.46,.38)
  // Suspension cables, piers and the pencil strokes reflected in the water.
  const span = Math.min(width*.32,410)
  const left = (width-span)/2
  for(const x of [left,left+span]) {
    for(const dx of [-6,6]) {
      for(let i=0;i<3;i++) line(x+dx,156+jitter(3),x+dx+2,275,.55,1.8)
    }
    for(let y=163;y<258;y+=24) line(x-6,y,x+6,y,.8,2.5)
  }
  const cable = t => 161+(t<0 ? 85*t*t : t>1 ? 85*(t-1)**2 : 300*t*(1-t))
  for(let i=-40;i<80;i++){
    const t = i/40, x = left+span*t
    line(x,cable(t),x+span/40,cable(t+.025),.86,1.7)
    line(x,cable(t),x+jitter(2),246,.48)
  }
  for(let i=0;i<4;i++) line(left-span,245+jitter(3),left+2*span,246+jitter(2),.54,1.5)
  for(let i=0;i<width*.8;i++){
    const x = random()*width, y = 270+random()**3*48
    line(x,y,x+random()*58,y+jitter(),random()*.55*(318-y)/48)
  }
  drawCity(cityProgress)
}).observe(skyline)
