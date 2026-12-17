import * as T from 'three'

const $ = id => document.getElementById(id)
const canvas = $('sky')
const renderer = new T.WebGLRenderer({canvas, antialias:true, alpha:false})
const scene = new T.Scene()
scene.background = new T.Color(0x040810)
const camera = new T.OrthographicCamera(-6,6,4,-4,.01,100)
camera.position.z = 20
const V = T.Vector3, tau = Math.PI*2
const clamp = (x,a,b) => Math.max(a,Math.min(b,x))
const smooth = (x,a,b) => T.MathUtils.smoothstep(x,a,b)
const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
let seed = 313
const rand = () => (seed = seed*16807%2147483647)/2147483647
const normal = () => rand()+rand()+rand()-1.5
let w,h,unit,ratio
function resize(){
  w = innerWidth; h = innerHeight
  ratio = Math.min(devicePixelRatio, 2.5)
  renderer.setPixelRatio(ratio)
  renderer.setSize(w,h)
  unit = Math.max(1,Math.min(w/12,h/8.2))
  camera.left = -w/unit/2; camera.right = -camera.left
  camera.top = h/unit/2; camera.bottom = -camera.top
  camera.updateProjectionMatrix()
}
window.onresize = resize
resize()

// Accumulate fine stars and broad, translucent filaments separately.
// The same arm coordinates drive both the particle field and its haze.
function field(parent, count, sample) {
  const points=[], colors=[], sizes=[]
  for(let i=0;i<count;i++){
    const [x,y,z,color,brightness,size] = sample(i)
    points.push(x,y,z)
    colors.push(...new T.Color(color).multiplyScalar(brightness).toArray())
    sizes.push(size)
  }
  const geo = new T.BufferGeometry()
  for(const [key,values,n] of [['position',points,3],['tint',colors,3],['radius',sizes,1]])
    geo.setAttribute(key,new T.Float32BufferAttribute(values,n))
  const mat = new T.ShaderMaterial({
    transparent:true, depthWrite:false, blending:T.AdditiveBlending,
    uniforms:{fade:{value:1}, scale:{value:1}, t:{value:0}},
    vertexShader: 'attribute vec3 tint; attribute float radius; varying vec3 v; uniform float scale,t; void main(){vec3 p=position; float r=length(p.xy); p.z+=0.09*sin(3.*p.x+r+t)*sin(p.y*2.+t); v=tint; gl_Position=projectionMatrix*modelViewMatrix*vec4(p,1.); gl_PointSize=max(1.,radius*scale);}',
    fragmentShader: 'varying vec3 v; uniform float fade; void main(){vec2 uv=gl_PointCoord-.5; float d=dot(uv,uv); gl_FragColor=vec4(v,fade*exp(-18.*d));}'
  })
  const cloud = new T.Points(geo,mat)
  parent.add(cloud)
  return mat.uniforms
}
// A single transform carries both the field and the systems, even during zoom.
const galaxy = new T.Group()
const dust = new T.Group()
galaxy.add(dust)
scene.add(galaxy)
const orientation = new T.Quaternion()
const initial = new T.Quaternion().setFromEuler(new T.Euler(.97,0,.28,'ZXY'))
const far = field(scene,6500,()=>[
  normal()*18,normal()*14,-9,rand()<.08?0xffd8ae:0x9ccaff,.18+rand()*.82,1+rand()**7*4
])
function armPoint(lane,r,spread=0,height=0){
  const ribbon = lane/24 - .5
  const a = lane%3*tau/3 + 2.98*Math.log(1+r) + ribbon*.94 + .11*Math.sin(3*r+lane*.37)
  const width = .12 + .061*r
  const s = r + spread*width
  const z = .21*Math.sin(2*a+r*1.8) + .22*Math.sin(4*r+lane*.4) + height*width
  return new V(s*Math.cos(a),s*Math.sin(a),z)
}
function arm(i,haze){
  const r = rand()**.82 * 6.3
  const lane = i%24
  const {x,y,z} = armPoint(lane,r,normal(),normal())
  const tone = r<1.1 ? 0xffcca2 : lane<5 ? 0xb896ff : lane>18 ? 0x78dfed : 0x87acff
  const falloff = (1-smooth(r,3.1,6.3))*(.45+.55*Math.sin(r*2+lane*.4)**2)
  return [x,y,z,tone,falloff*(haze?.012:.065+rand()**5*.52),haze?30+rand()*100:1+rand()*2]
}
const stars = field(dust,82000,i=>arm(i,false))
const mist = field(dust,3300,i=>arm(i,true))
const bulge = field(dust,7600,()=>[normal()*1.52,normal()*1.18,normal()*.48,
  rand()<.5?0xffb976:0xffe0be,rand()*.18,1+rand()*2.5])
// Closely spaced streamlines fold over one another along the arms.
const filaments = field(dust,67000,i=>{
  const line = i%138, q=line/138
  const r=.48+rand()*5.45
  const a=line%3*tau/3+2.98*Math.log(1+r)+(q-.5)*.88+.15*Math.sin(3*r+q*6)
  const s=r+.15*Math.sin(5*r+q*11)+.023*normal()
  const z=.32*Math.sin(r*3.1+q*7)+.12*Math.sin(7*r+q*13)
  return [s*Math.cos(a),s*Math.sin(a),z,q<.3?0xffb1a1:q>.8?0xab97ff:0x91d5ff,
    .11*smooth(r,.48,1.5)*(1-smooth(r,3.3,5.93)),1.45]
})
function glowMap(){
  const c=document.createElement('canvas')
  c.width=c.height=256
  const g=c.getContext('2d'), gradient=g.createRadialGradient(128,128,0,128,128,128)
  for(const [d,a] of [[0,1],[.08,.79],[.2,.39],[.52,.082],[1,0]])
    gradient.addColorStop(d,'rgba(255,255,255,'+a+')')
  g.fillStyle=gradient; g.fillRect(0,0,256,256)
  return new T.CanvasTexture(c)
}
const glowTexture=glowMap()
function glow(parent,size,color,opacity){
  const o = new T.Sprite(new T.SpriteMaterial({map:glowTexture,color,opacity,
    transparent:true,depthWrite:false,blending:T.AdditiveBlending}))
  o.scale.setScalar(size); parent.add(o)
  return o
}
const heart=glow(dust,3.7,0xffaf6a,.75)
const bloom=glow(dust,1.5,0xffecd7,.85)
const sphere = new T.SphereGeometry(1,128,96)
const palette = {folder:0x927af9, function:0x55e2d2, 'doc.text':0x4899ff, missing:0xff9357}
const gold=0xffc572, mint=0x5dfbd9
// All detail is sampled in sphere coordinates, including at maximum zoom.
function planet(group,slot,index){
  const color=palette[slot.kind] ?? 0xedaa6b
  const mat=new T.ShaderMaterial({
    uniforms:{tint:{value:new T.Color(color)},phase:{value:index*.9}},
    vertexShader:'varying vec3 p,n;void main(){p=position;n=normalMatrix*normal;gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);}',
    fragmentShader: `
      varying vec3 p,n;
      uniform vec3 tint;
      uniform float phase;
      float hash(vec2 a){vec3 q=fract(a.xyx*vec3(.1031,.103,.0973));q+=dot(q,q.yzx+33.33);return fract((q.x+q.y)*q.z);}
      float noise(vec2 a){
        vec2 i=floor(a),u=fract(a);u=u*u*(3.-2.*u);
        return mix(mix(hash(i),hash(i+vec2(1.,0.)),u.x),mix(hash(i+vec2(0.,1.)),hash(i+1.),u.x),u.y);
      }
      float flow(vec2 a){
        float v=0.,w=.5;
        for(int i=0;i<6;i++){v+=w*noise(a);a=a*2.06+4.3;w*=.51;}return v;
      }
      void main(){
        vec3 N=normalize(n);
        vec2 uv=vec2(p.x+.56*p.z,p.y)*vec2(2.5,5.)+phase;
        float f=flow(uv);
        float g=flow(uv*vec2(1.,2.7)+f*2.8);
        float band=.5+.5*sin(uv.y*5.+f*8.+g*3.);
        vec3 base=mix(tint*.27,tint*1.38,g*.65+band*.35);
        base=mix(base,vec3(.98,.96,1.),smoothstep(.57,.84,g)*.8);
        float light=max(0.,dot(N,normalize(vec3(-.78,.67,.38))));
        float rim=pow(1.-max(N.z,0.),3.);
        gl_FragColor=vec4(base*(.055+light*1.55)+rim*(.18+tint)*.83,1.);
        #include <colorspace_fragment>
      }`
  })
  const ball=new T.Mesh(sphere,mat)
  ball.rotation.z=.35; group.add(ball)
  return {ball,color}
}


// The workspace is paged by sibling group. Each star owns a miniature
// system that grows in place as the camera approaches it.
const layer=new T.Group()
galaxy.add(layer)
const limit=6
let root,base,selected,systems=[],slots=new Map(),page=0,inside=null,focus=null
let clock=0,paused=reduced,dynamic=false,playing=false,cursor=0,follow=false
let zoom=1,target=1,drag=null,pointer=null,hover=null
let home=new V(),look=new V(),last=0,lastBeat=-1
const anchors=[new V(),armPoint(11,3.8),armPoint(10,3.8),armPoint(12,3.8),
  armPoint(10,2.3),armPoint(11,2.3)]
function ring(group,r,color,opacity){
  const pts=Array.from({length:256},(_,i)=>new V(Math.cos(i*tau/256)*r,Math.sin(i*tau/256)*r,0))
  const line=new T.LineLoop(new T.BufferGeometry().setFromPoints(pts),
    new T.LineBasicMaterial({color,transparent:true,opacity,depthWrite:false}))
  group.add(line)
  return line
}
function makeBody(parent,slot,i){
  const container=new T.Group()
  parent.add(container)
  const {ball,color}=planet(container,slot,i)
  const radius=i?.34:.83
  ball.scale.setScalar(radius)
  const light=glow(container,radius*4,color,.46)
  const halo=ring(container,radius*1.33,0x99ceff,.33)
  const label=document.createElement('button')
  label.className='node'
  label.setAttribute('aria-label',slot.name)
  label.textContent=slot.name
  const caption=document.createElement('small')
  label.append(caption)
  $('labels').append(label)
  const body={container,slot,ball,color,radius,halo,light,label,caption}
  label.onclick=()=>activate(body)
  label.onfocus=()=>{if(label.matches(':focus-visible')) pointer=null}
  return body
}
function makeSystem(slot,k,branchPage=0){
  const group=new T.Group()
  layer.add(group)
  group.position.copy(anchors[k])
  const sun=glow(group,12,0xffc578,.9)
  const spark=glow(group,2.2,0xfff9e9,1)
  const orbit=ring(group,3.56,0x9aceff,.25)
  const outer=ring(group,4.14,0x82acff,.15)
  const children=slot.children.slice(branchPage*limit,branchPage*limit+limit)
  const bodies=[slot,...children].map((s,i)=>makeBody(group,s,i))
  const shell=ring(group,1.26,0xacf5ff,.46)
  const belt=ring(group,1.8,0xbdaaff,.38)
  belt.rotation.x=1.19; belt.rotation.z=-.28
  const events=[{i:0,name:'Start'}]
  children.forEach((_,i)=>{
    events.push({i:i+1,name:'Visit'},{i:i+1,name:'Return'})
  })
  events.push({i:0,name:'Complete'})
  const system={slot,group,sun,spark,orbit,outer,shell,belt,bodies,events,branchPage}
  bodies.forEach(b=>b.system=system)
  return system
}
function dispose(s){
  s.bodies.forEach(b=>b.label.remove())
  s.group.traverse(o=>{
    if(o.isLine) o.geometry.dispose()
    if(o.material) o.material.dispose()
  })
  layer.remove(s.group)
}
function build(folder,k=0){
  systems.forEach(dispose)
  base=folder
  page=k
  const choices=base.children.length?base.children:[base]
  systems=choices.slice(page*limit,page*limit+limit).map((s,i)=>makeSystem(s,i))
  inside=focus=hover=null
  target=zoom=1; look.set(0,0,0)
  lastBeat=-1
  controls()
}
function choose(slot,notify=true){
  selected=slot
  if(notify) window.webkit?.messageHandlers?.select.postMessage(slot.id)
  controls()
}
function enter(s,notify=true){
  inside=s; focus=null
  target=follow&&dynamic?13:8
  choose(s.slot,notify)
  hover=null
  controls()
}
function leave(){
  if(!inside)return
  choose(inside.slot)
  inside=focus=hover=null
  target=1
  controls()
}
function openBranch(slot){
  if(!slot.children.length)return
  build(slot)
  choose(slot)
}
function activate(b){
  if(!inside){
    if(selected===b.slot)enter(b.system)
    else choose(b.slot)
  }else{
    if(selected===b.slot && b.slot.children.length && b.slot!==base) openBranch(b.slot)
    else {focus=b;choose(b.slot)}
  }
}
window.loadTree=(data,id)=>{
  root=data; slots.clear()
  function index(s,p){
    slots.set(s.id,s)
    s.parent=p
    s.children.forEach(c=>index(c,s))
  }
  index(root,null)
  window.reveal(id)
  // WebKit suspends animation frames for fully occluded windows. Paint the
  // initial state as well, so a background launch has a valid first frame.
  if(document.hidden)render(performance.now())
}
window.reveal=id=>{
  const s=slots.get(id)||root
  if(!systems.some(g=>g.slot===s)||inside){
    const p=s.parent||root
    build(p,Math.max(0,Math.floor(p.children.indexOf(s)/limit)))
  }
  choose(s,false)
}
function currentSystem(){
  return inside||systems.find(s=>s.slot===selected)||systems[0]
}
function controls(){
  if(!base)return
  $('back').hidden=!inside&&!base.parent
  $('back').textContent=inside?'← Galaxy':'← Up'
  $('title').textContent=inside?'':base.name
  $('open').hidden=inside?!selected.children.length:!systems.some(s=>s.slot===selected)
  $('open').textContent=inside?'Explore branch →':'Open system →'
  const count=(inside?.slot||base).children.length
  $('page').hidden=count<=limit
  const p=inside?.branchPage??page
  $('pages').textContent=(p+1)+' / '+Math.ceil(count/limit)
  $('left').disabled=p===0
  $('right').disabled=(p+1)*limit>=count
  $('motion').hidden=dynamic
  $('motion').textContent=paused?'Resume':'Pause'
  $('overlay').classList.toggle('on',dynamic)
  $('overlay').setAttribute('aria-pressed',dynamic)
  $('overlay').textContent=dynamic?'✦　Dynamic overlay　On':'✦　Dynamic overlay'
  $('playback').hidden=!dynamic
  lastBeat=-1
  if(dynamic)beat()
}
function turnPage(delta){
  if(!inside){build(base,page+delta);choose(base);return}
  const k=systems.indexOf(inside)
  const {slot,branchPage}=inside
  dispose(inside)
  systems[k]=makeSystem(slot,k,branchPage+delta)
  enter(systems[k])
}
$('left').onclick=()=>turnPage(-1)
$('right').onclick=()=>turnPage(1)
$('open').onclick=()=>inside?openBranch(selected):enter(currentSystem())
$('back').onclick=()=>{
  if(inside)return leave()
  if(base.parent){window.reveal(base.id);choose(selected)}
}
$('motion').onclick=()=>{paused=!paused;controls()}

// Replay is a simulated traversal of the visible slots, never a kernel run.
// One clock drives every star, including while the camera is travelling.
function end(){return Math.max(...systems.map(s=>s.events.length-1))}
function eventAt(s){return s.events[Math.min(Math.floor(cursor),s.events.length-1)]}
function beat(){
  cursor=clamp(cursor,0,end())
  const s=currentSystem(), e=eventAt(s)
  if(cursor===end())playing=false
  $('seek').max=end()
  $('seek').value=cursor
  if(lastBeat===Math.floor(cursor))return
  lastBeat=Math.floor(cursor)
  $('event').textContent=e.name+' · '+s.bodies[e.i].slot.name
  $('count').textContent=(lastBeat+1)+' / '+(end()+1)
  $('play').textContent=playing?'Pause':cursor===end()?'Replay':'Play'
  if(follow && inside)focus=s.bodies[e.i]
}
function seek(t,run=false){cursor=t;playing=run;lastBeat=-1;beat()}
$('overlay').onclick=()=>{
  dynamic=!dynamic
  playing=dynamic&&!reduced&&cursor===0
  controls()
}
$('play').onclick=()=>seek(cursor===end()?0:cursor,!playing)
$('prev').onclick=()=>seek(Math.floor(cursor)-1)
$('next').onclick=()=>seek(Math.floor(cursor)+1)
$('seek').oninput=e=>seek(+e.target.value)
$('follow').onchange=e=>{
  follow=e.target.checked
  if(inside)target=follow?13:8
  lastBeat=-1;beat()
}


function nearest(x,y,strict=false){
  let best=null,d=Infinity
  for(const s of systems){
    if(inside && inside!==s)continue
    for(const b of inside?s.bodies:[s.bodies[0]]){
      const dist=Math.hypot(x-b.x,y-b.y)
      if(dist<d&&(!strict||dist<Math.max(20,b.pixels+9))){
        d=dist;best=b
      }
    }
  }
  return best
}
function magnify(factor,x,y){
  if(!systems.length)return
  const picked=x==null?null:nearest(x,y)
  if(!inside){
    if(factor>1&&target<1.15)focus=picked||currentSystem().bodies[0]
    target=clamp(target*factor,.65,4)
    if(target>=2)enter(focus?.system||currentSystem())
  }else{
    if(factor>1&&target<=8.2){
      follow=$('follow').checked=false
      focus=picked||inside.bodies.find(b=>b.slot===selected)||inside.bodies[0]
      choose(focus.slot)
    }
    target=clamp(target*factor,4,30)
    if(target<5.6)leave()
  }
}
let switchTime=-Infinity
function gesture(factor,e){
  e.preventDefault()
  if(performance.now()-switchTime<500)return
  const before=inside
  magnify(factor,e.clientX,e.clientY)
  if(inside!==before)switchTime=performance.now()
  if(document.hidden)render(performance.now())
}
window.addEventListener('wheel',e=>{
  if(e.target===canvas||e.target.closest('.node'))
    gesture(Math.exp(-e.deltaY*(e.ctrlKey?.012:.0038)),e)
},{passive:false})
let pinch=1
window.addEventListener('gesturestart',e=>{e.preventDefault();pinch=1})
window.addEventListener('gesturechange',e=>{gesture(e.scale/pinch,e);pinch=e.scale})
$('plus').onclick=()=>magnify(1.46)
$('minus').onclick=()=>magnify(1/1.46)
$('reset').onclick=()=>{
  focus=null; orientation.identity();target=inside?8:1
  follow=$('follow').checked=false
}
canvas.onpointerdown=e=>{
  drag={x:e.clientX,y:e.clientY,moved:false}
  canvas.setPointerCapture(e.pointerId)
}
window.onpointermove=e=>{
  pointer=[e.clientX,e.clientY]
  if(drag){
    const dx=e.clientX-drag.x, dy=e.clientY-drag.y
    const distance=Math.hypot(dx,dy)
    if(!distance||(!drag.moved&&distance<5))return
    // Rotate about screen axes, so dragging stays intuitive beyond either pole.
    const axis=new V(-dy,dx,0).normalize()
    const angle=distance*tau/Math.max(500,Math.min(w,h)*1.5)
    orientation.premultiply(new T.Quaternion().setFromAxisAngle(axis,angle)).normalize()
    drag={x:e.clientX,y:e.clientY,moved:true}
  }
}
canvas.onpointerup=e=>{
  if(drag&&!drag.moved){
    const b=nearest(e.clientX,e.clientY,true)
    if(b)activate(b)
  }
  drag=null
}
canvas.onlostpointercapture=()=>drag=null
document.documentElement.onpointerleave=()=>{pointer=null;hover=null}
window.onkeydown=e=>{
  if(e.key==='Escape')inside?leave():$('reset').click()
  if(e.key==='+'||e.key==='=')$('plus').click()
  if(e.key==='-')$('minus').click()
  if(dynamic&&e.target===document.body){
    if(e.key==='ArrowLeft')$('prev').click()
    if(e.key==='ArrowRight')$('next').click()
    if(e.code==='Space'){e.preventDefault();$('play').click()}
  }
}
function pose(s,k,depth,time){
  // Match the particle vertex shader’s vertical displacement at this anchor.
  const {x,y,z}=anchors[k]
  const t=time*.19
  s.group.position.z=z+.09*Math.sin(3*x+Math.hypot(x,y)+t)*Math.sin(2*y+t)
  const active=s===inside
  const scale=.125
  s.group.scale.setScalar(scale)
  s.group.visible=active||depth<.99
  const e=eventAt(s)
  const running=dynamic&&e.name!=='Complete'
  const tint=running?(e.i?mint:gold):0xffca87
  s.sun.material.color.setHex(tint)
  s.sun.material.opacity=(1-depth)*.98
  s.spark.material.opacity=1-depth
  s.spark.position.set(0,0,.19).applyQuaternion(galaxy.quaternion.clone().invert())
  s.spark.scale.setScalar(4.6)
  s.shell.visible=s.belt.visible=active
  const count=s.bodies.length-1
  s.orbit.visible=s.outer.visible=count>0
  for(const [i,b] of s.bodies.entries()){
    if(i){
      const a=(i-1)*tau/count+(dynamic?cursor:clock)*.033
      b.container.position.set(3.56*Math.cos(a),3.56*Math.sin(a),0)
    }
    b.halo.quaternion.copy(galaxy.quaternion).invert()
    b.ball.rotation.y=(dynamic?cursor:clock)*.062+i*.92
    const live=running&&(i===0||e.i===i)
    const hot=live&&e.i===i
    const color=live?(i?mint:gold):b.color
    b.ball.material.uniforms.tint.value.setHex(color)
    b.light.material.color.setHex(color)
    b.light.material.opacity=hot?1:.4
    b.light.scale.setScalar(b.radius*(hot?7+Math.sin(cursor*tau):4))
    b.halo.visible=active&&(hot||selected===b.slot||hover===b)
    b.halo.material.color.setHex(hot?color:0xffd297)
    b.halo.material.opacity=.8
    b.halo.scale.setScalar(hot?1.25+.16*Math.sin(cursor*tau):1)
  }
}
const pulse=glow(scene,1,mint,1)
function render(now){
  if(!systems.length)return
  const dt=Math.min(.065,(now-last)/1000)
  last=now
  if(dynamic&&playing){cursor+=dt*Number($('speed').value)/1.55;beat()}
  if(!paused&&!dynamic)clock+=dt
  const time=dynamic?cursor*1.55:clock
  const ease=reduced||document.hidden?1:1-Math.exp(-dt*7)
  zoom+=(target-zoom)*ease
  const depth=smooth(zoom,1.1,7.9)
  galaxy.quaternion.copy(orientation).multiply(initial)
  galaxy.rotateZ(time*.018)
  for(const f of [stars,bulge,mist,filaments]){
    f.t.value=time*.19
    f.fade.value=1-depth*.82
    f.scale.value=ratio*(f===mist?unit/85:1)*Math.min(1.6,Math.sqrt(zoom))
  }
  far.scale.value=ratio
  heart.material.opacity=.72*(1-depth)
  bloom.material.opacity=.8*(1-depth)
  systems.forEach((s,k)=>pose(s,k,depth,time))
  const subject=inside||focus?.system||currentSystem()
  subject.group.getWorldPosition(home)
  home.multiplyScalar(smooth(zoom,1,2.7))
  if(inside&&focus&&focus.system===inside){
    home.lerp(focus.container.getWorldPosition(new V()),smooth(zoom,8,13))
  }
  // Track in galaxy space so rotating cannot drag a focused star off center.
  look.lerp(galaxy.worldToLocal(home),ease)
  galaxy.localToWorld(home.copy(look))
  const framing=dynamic?.81:1
  const normal=new V(0,0,1).applyQuaternion(galaxy.quaternion)
  const extent=Math.sqrt(Math.max(0,1-normal.y*normal.y))
  const fit=Math.min(1,h/(unit*(10.4*extent+1)))
  camera.zoom=zoom*framing*T.MathUtils.lerp(fit,1,depth)
  camera.position.x=home.x
  camera.position.y=home.y-(dynamic?.54:0)/zoom
  camera.updateProjectionMatrix()
  camera.updateMatrixWorld()
  pulse.visible=false
  if(dynamic&&inside){
    const e=eventAt(inside)
    if(e.i){
      const t=cursor%1
      pulse.visible=true
      pulse.position.copy(inside.group.getWorldPosition(new V()))
        .lerp(inside.bodies[e.i].container.getWorldPosition(new V()),e.name==='Visit'?t:1-t)
      pulse.scale.setScalar(.17)
    }
  }
  renderer.render(scene,camera)
  const level=String(Math.round(zoom))
  if(canvas.dataset.zoom!==level)canvas.dataset.zoom=level
  if(!canvas.dataset.ready)canvas.dataset.ready="true"
  for(const s of systems)for(const [i,b] of s.bodies.entries()){
    const show=inside?s===inside:i===0
    b.label.hidden=!show
    if(!show)continue
    const p=b.container.getWorldPosition(new V()).project(camera)
    b.x=w*(1+p.x)/2; b.y=h*(1-p.y)/2
    b.pixels=unit*camera.zoom*b.radius*s.group.scale.x
  }
  hover=pointer&&!drag?nearest(...pointer,true):null
  canvas.style.cursor=drag?'grabbing':hover?'pointer':'grab'
  for(const s of systems)for(const b of s.bodies){
    if(b.label.hidden)continue
    const visible=hover===b||b.label.matches(':focus-visible')
    b.label.style.opacity=visible?1:0
    b.label.style.pointerEvents='none'
    if(!visible)continue
    b.label.style.left=clamp(b.x,w*.135,w*.865)+'px'
    b.label.style.top=clamp(b.y+b.pixels+4,42,h-(dynamic?166:94))+'px'
    b.label.classList.toggle('selected',selected===b.slot)
    b.caption.textContent=dynamic?eventAt(s).name:b.slot.children.length===1?'1 child':b.slot.children.length+' children'
  }
}
renderer.setAnimationLoop(render)

