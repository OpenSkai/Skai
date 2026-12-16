import * as T from 'three'
const $=id=>document.getElementById(id)
const sampleNodes=[
['Report controller','control','Receive a request, collect evidence and return a checked report.',-1,'reply'],
['Collect evidence','collect','Gather the report and its supporting notes.',0,''],
['Prepare report','prepare','Coordinate drafting and validation.',0,''],
['Read report','system/act','Read the source report through descriptor 3.',1,'read','report.txt'],
['Read notes','system/act','Read the supporting notes through descriptor 3.',1,'read','notes.txt'],
['Draft summary','draft','Summarize the evidence for the reviewer.',2,'model'],
['Check claims','check','Compare each claim with the original evidence.',0,'model']]
const calls=[[0,1,'call'],[0,2,'call'],[1,3,'spawn'],[1,4,'spawn'],[2,5,'call'],[2,6,'call']]
let view=0,sel=0,demo=0,tree=0,nodes,routes
const num=i=>String(i+1).padStart(2,'0'),pick=i=>{sel=i;if(!exploded&&target>1.1)focus=i;draw()},buttons=(names,v,action)=>names.map((n,i)=>`<button class="${i===v?'active':''}" onclick="${action==="view"?"setTab":"setTree"}(${i})">${n}</button>`).join('')
import reader from '../../../../system/examples/read.json'
import lister from '../../../../system/examples/list.json'
let galaxy=true,depth=0,spin=0,program,entry
const profile=(name,source,description,p)=>({name,source,description,p})
function sketch(name,desc,records,edges,start=0){
let Nodes={},Routes=[],Intents={}
records.forEach(([Name,Image,goal,parent,cap,path],i)=>{
let id='n'+i;Intents[id]=goal;Nodes[id]={Name,Image,Parent:parent<0?'':'n'+parent,Revision:'1',Intent:id,Directory:'.',Capabilities:cap?cap.split(','):[],Bindings:path?[{FD:3,Path:path,Rights:['read']}]:[]}})
for(let [a,b,k,Mode] of edges)Routes.push({From:'n'+a,To:'n'+b,Spawn:k==='spawn',Mode:Mode||(k==='spawn'?'async':'sync'),AnyInput:true})
return profile(name,'Design example',desc,{Nodes,Intents,Routes,Root:'n0',Entry:'n'+start,Revision:'concept-04',Limits:{Processes:3,Frames:12,Messages:8,Steps:100000,Bytes:1048576}})
}
const report=sketch('Report pipeline','Collect two sources and check a draft. Compare who owns Check claims with who calls it.',sampleNodes,calls)
report.p.Endpoints={request:{Host:true,Receivers:['n0']}}
const audit=sketch('Archive audit','Execution begins at Scan archive. The audit root owns the tree but is never called.',[
['Audit root','audit','Organize the archive checks.',-1,''],['Scan archive','scan','Read the archive index and request an assessment.',0,'read','archive/index.txt'],['Assess gaps','assess','Flag missing entries in the index.',0,'model'],['Compare dates','dates','Identify gaps in the sequence.',1,'model']],[[1,2,'call','both'],[1,3,'spawn','async']],1)
audit.p.Routes[0].AnyInput=false;audit.p.Routes[0].Input='index'
const field=profile('Field notes','YAML reconstruction','A visual reconstruction of the field notes example using Studio’s tree mapping. Select a node to see its commands and scoped descriptor.',{Root:'node-3',Entry:'node-3',Revision:'yaml-1',Nodes:{},Routes:[],Intents:{},Limits:{Frames:4096,Processes:1,Messages:1,Steps:1000000,Bytes:67108864}})
const commands=[['ls','grep','cat'],['ls'],['grep','cat'],['grep'],['cat']]
;["Summarize last night's field notes","Inventory Markdown files","Report observations with sources",'Find lines containing "sighting"','Cite each filename next to its observation'].forEach((Name,i)=>{
let FD=i+3,id='node-'+FD,Parent=['','node-3','node-3','node-5','node-5'][i],Directory=i?'archive':'.',Rights=i===0?['list','read']:i===1?['list']:['read']
field.p.Nodes[id]={Name,Parent,Image:'act',Revision:'1',Directory,Capabilities:['model','notify',...Rights],Intent:id,Bindings:[{FD,Path:Directory,Rights}]}
field.p.Intents[id]=Name
if(i)field.p.Routes.push({From:Parent,To:id,Mode:'sync',Input:''})
})
const systems=[report,field,audit,profile('File reader','examples/read.json','One Act node with read access to report.txt through descriptor 3.',reader),profile('Workspace reader','examples/list.json','One Act node with list and read rights on the workspace directory.',lister)]
const short=[null,['Field notes','Inventory','Observations','Sightings','Citations'],null,['Read one file'],['Read text files']]
let ids,records
function load(){
program=systems[demo].p
ids=[program.Root,...Object.keys(program.Nodes).filter(id=>id!==program.Root)]
entry=ids.indexOf(program.Entry);records=ids.map(id=>program.Nodes[id])
nodes=records.map((n,i)=>[short[demo]?.[i]||n.Name,n.Image,program.Intents?.[n.Intent]||'',ids.indexOf(n.Parent),n.Capabilities.join(', '),n.Bindings?.[0]?.Path])
routes=(program.Routes||[]).map(r=>[ids.indexOf(r.From),ids.indexOf(r.To),r.Spawn?'spawn':'call',r])
}
function draw(){
load()
build()
$('sample').value=galaxy?'g':String(demo)
$('back').hidden=galaxy;$('tabs').hidden=galaxy
$('hint').textContent=galaxy?'Click a star to select　·　Scroll in to open':'Scroll over a node to focus　·　Scroll out for the galaxy'
$('rev').textContent=galaxy?'Workspace　/　'+systems.length+' programs':systems[demo].source+'　/　'+program.Revision
$('name').textContent=galaxy?'Program galaxy':systems[demo].name
$('tabs').innerHTML=buttons(['Program','Impact','Coverage','Reviews'],view,'view')
let totals=[['Programs',systems.length],['Nodes',systems.reduce((n,s)=>n+Object.keys(s.p.Nodes).length,0)],['Routes',systems.reduce((n,s)=>n+(s.p.Routes||[]).length,0)]]
$('limits').innerHTML=galaxy?'<label>Workspace</label>'+totals.map(([k,v])=>'<span>'+k+' <b>'+v+'</b></span>').join(''):'<label>Program limits</label>'+Object.entries(program.Limits).map(([k,v])=>'<span>'+k+' <b>'+v.toLocaleString('en-US')+'</b></span>').join('')
refresh();if(view>=2)sheet()
inspect();controls()
}
function reach(i,seen=new Set()){if(seen.has(i))return [];seen.add(i);return [i,...routes.filter(r=>r[0]===i).flatMap(r=>reach(r[1],seen))]}
function sheet(){
let review=view===3
$('stage').innerHTML='<label>'+systems[demo].name+'</label><h2>'+(review?'Declared access':'Node coverage')+'</h2><div class=sheet><div class="line mono">'+(review?['Node','Capabilities','FD → Path','Rights','Host']:['Node','Intent','Image','From entry','Routes out']).map(t=>'<span>'+t+'</span>').join('')+'</div>'+nodes.map(([n,img,t,parent,cap,path],i)=>{
let b=records[i].Bindings?.[0]
return '<button class="line '+(sel===i?'selected':'')+'" onclick="pick('+i+')"><b>'+n+'</b>'+(review?[cap||'—',b?b.FD+' → '+path:'—',b?.Rights.join(', ')||'—',host(i)||'—']:[t?'Defined':'Optional · —',img,i===entry?'Entry':reach(entry).includes(i)?'Reachable':'No route',routes.filter(r=>r[0]===i).length]).map(x=>'<code>'+x+'</code>').join('')+'</button>'}).join('')+'</div><small>'+(review?'Human approval and live grants are separate.':'Reachability follows declared routes. Inputs may further restrict invocation.')+'</small>'
}
function host(i){return Object.entries(program.Endpoints||{}).filter(([k,e])=>e.Host&&e.Receivers.includes(ids[i])).map(([k])=>k).join(', ')}
const pair=(k,v)=>'<div class=pair>'+k+'<code>'+v+'</code></div>'
function inspect(){
if(galaxy){let s=systems[demo],p=s.p
$('info').innerHTML='<label>Program　/　'+p.Revision+'</label><h2>'+s.name+'</h2><p>'+s.description+'</p><hr>'+pair('Source',s.source)+pair('Nodes',Object.keys(p.Nodes).length)+pair('Routes',(p.Routes||[]).length)+pair('Entry',p.Nodes[p.Entry]?.Name||'—')+'<button class=link onclick="enter('+demo+')">Open program　→</button><hr><label>Programs</label>'+systems.map((x,k)=>'<button class=index onclick="pickStar('+k+')"><span style="color:'+(k===demo?'#ffdbab':'')+'">'+x.name+'</span><small>'+Object.keys(x.p.Nodes).length+(Object.keys(x.p.Nodes).length===1?' node · ':' nodes · ')+x.source+'</small></button>').join('')
return}
let [n,img,t,parent,cap]=nodes[sel],record=records[sel],connected=routes.filter(([a,b])=>a===sel||b===sel)
$('info').innerHTML='<label>'+[!sel?'Root':'',entry===sel?'Entry':'',ids[sel]].filter(Boolean).join(' / ')+'</label><h2>'+n+'</h2><p>'+(t||record.Name)+'</p>'+(!t?'<small>No intent declared</small>':'')+'<hr>'+pair('Parent',parent<0?'—':nodes[parent][0])+pair('Image',img)+pair('Directory',record.Directory)+pair('Revision',record.Revision)+(record.Implementation?pair('Implementation',record.Implementation):'')+'<hr><label>Capabilities</label><p>'+(cap||'None declared')+'</p>'+(demo===1?pair('Commands',commands[sel].join(', ')):'')+(record.Bindings||[]).map(b=>pair('FD '+b.FD+' · '+b.Path,b.Rights.join(', '))).join('')+(host(sel)?pair('Host receiver',host(sel)):'')+'<hr><label>Invocation routes</label>'+ (connected.map(([a,b,k,r])=>'<button class=link onclick="pick('+(a===sel?b:a)+')">'+(a===sel?'→ ':'← ')+nodes[a===sel?b:a][0]+'<small>'+k+' · '+r.Mode+' · '+(r.AnyInput?'any input':JSON.stringify(r.Input))+'</small></button>').join('')||'<p>None</p>')+(view===1?pair('Downstream',reach(sel).length-1):'')
}
const V=T.Vector3,PI=Math.PI,tau=PI*2
let exploded=false,yaw=0,tilt=0,zoom=.88,paused=matchMedia('(prefers-reduced-motion: reduce)').matches,w,h,unit,clock=0
const renderer=new T.WebGLRenderer({canvas:$('gl'),alpha:true,antialias:true}), scene=new T.Scene(),camera=new T.OrthographicCamera(-6,6,4,-4,.01,100)
camera.position.z=20
const world=new T.Group(),core=new T.Group(),shell=new T.Group(),hoops=new T.Group(),links=new T.Group()
scene.add(world);world.add(core,shell,hoops,links)
function sky(){
let c=$('sky'),W=c.width=innerWidth*1.5,H=c.height=innerHeight*1.5,g=c.getContext('2d'),seed=45,R=()=> (seed=seed*16807%2147483647)/2147483647
function fog(x,y,r,color){let f=g.createRadialGradient(x,y,0,x,y,r);f.addColorStop(0,color);f.addColorStop(1,'transparent');g.fillStyle=f;g.fillRect(x-r,y-r,r*2,r*2)}
g.globalCompositeOperation='lighter'
fog(W*.39,H*.46,H*.65,'#11305499')
for(let i=0;i<2400;i++){let x=R()*W;fog(x,H*(.82-.65*x/W+(R()+R()-1)*.32),H*(.01+R()*.14),i%4?'#1a4e8205':'#87516f06')}
iBlur();function iBlur(){g.globalCompositeOperation="copy";g.filter="blur(8px)";g.drawImage(c,0,0);g.filter="none";g.globalCompositeOperation="lighter"}
for(let i=0;i<5600;i++){let x=R()*W,y=R()*H,r=R()**6*1.4+.22;g.fillStyle='rgba(192,219,255,'+(R()*.7+.17)+')';g.fillRect(x,y,r,r);if(i%80===0){fog(x,y,9,'#649fff88');g.fillStyle='#fff';g.fillRect(x-1,y-1,2,2)}}
}
function curve(parent,pts,color,opacity=1,dash=false){
let m=dash?new T.LineDashedMaterial({dashSize:.075,gapSize:.06}):new T.LineBasicMaterial()
m.color.set(color);m.transparent=true;m.opacity=opacity;m.depthWrite=false
let line=new T.Line(new T.BufferGeometry().setFromPoints(pts),m);if(dash)line.computeLineDistances();parent.add(line);return line}
function orbit(p,r,alpha=.4,color=0x9ddcff,start=0,end=tau){
return curve(p,Array.from({length:193},(_,i)=>{let a=start+(end-start)*i/192;return new V(r*Math.cos(a),0,r*Math.sin(a))}),color,alpha)}
function add(p,geo,mat){let m=new T.Mesh(geo,mat);p.add(m);return m}
function light(col,p,x,y,z){let l=new T.DirectionalLight(col,p);l.position.set(x,y,z);scene.add(l)}
light(0xe3f7ff,3,-5,6,2);light(0x6196ff,2,2,-3,1);light(0xffd5a2,4,4,2,-3)
scene.add(new T.AmbientLight(0x92b3d3,.26))
function glow(parent,size,color,intensity){
let c=document.createElement('canvas');c.width=c.height=128;let ctx=c.getContext('2d'),g=ctx.createRadialGradient(64,64,0,64,64,64)
;[1,.44,.12,0].forEach((a,i)=>g.addColorStop([0,.12,.42,1][i],'rgba(255,255,255,'+a+')'));ctx.fillStyle=g;ctx.fillRect(0,0,128,128)
let spr=new T.Sprite(new T.SpriteMaterial({map:new T.CanvasTexture(c),color,opacity:intensity,transparent:true,depthWrite:false,blending:T.AdditiveBlending}));spr.scale.setScalar(size);parent.add(spr);return spr}
// Nodes are planets. A node's image picks the palette, so frames running the
// same executable look alike. Moons are rocky.
const palettes=[[0x1d4e74,0x5fa8d3,0xcfeaf5],[0x6e4227,0xd29a5c,0xf3dcb4],[0x3b3170,0x8f7fd6,0xe2dbff],[0x1f5a45,0x6cc49a,0xd6f2e3],[0x6a2b3a,0xd27f92,0xf9d9e0],[0x5a5528,0xc9bd6b,0xf3edc7]]
const tone=image=>palettes[[...image].reduce((h,c)=>(h*31+c.charCodeAt(0))>>>0,7)%palettes.length]
const surfaces={}
function surface(image,rocky){
let key=image+rocky;if(surfaces[key])return surfaces[key]
let c=document.createElement('canvas');c.width=256;c.height=128
let g=c.getContext('2d'),img=g.createImageData(256,128),[dark,mid,light]=tone(image).map(x=>new T.Color(x)),seed=[...key].reduce((h,ch)=>h+ch.charCodeAt(0),0)%97,col=new T.Color()
for(let y=0;y<128;y++)for(let x=0;x<256;x++){
let u=x/256*tau,v=y/128,t=rocky?.5+.22*Math.sin(u*3+seed)*Math.sin(v*9+seed)+.14*Math.sin(u*11+v*23+seed)+.08*Math.sin(u*29-v*41)
:.5+.3*Math.sin(v*22+seed+1.6*Math.sin(u*2+v*7+seed)+.5*Math.sin(u*5-v*3))+.13*Math.sin(v*61+Math.sin(u*3)+seed)
t=Math.max(0,Math.min(1,t));col.copy(t<.5?dark:mid).lerp(t<.5?mid:light,t<.5?t*2:t*2-1)
if(rocky)col.lerp(new T.Color(0x8d939b),.55)
let o=4*(y*256+x);img.data[o]=col.r*255;img.data[o+1]=col.g*255;img.data[o+2]=col.b*255;img.data[o+3]=255}
g.putImageData(img,0,0)
if(rocky){let q=seed+1,r=()=>(q=q*16807%2147483647)/2147483647
for(let i=0;i<22;i++){let x=r()*256,y=20+r()*88,d=2+r()**2*9,f=g.createRadialGradient(x,y,0,x,y,d);f.addColorStop(0,'#0000004d');f.addColorStop(.75,'#00000026');f.addColorStop(.9,'#ffffff30');f.addColorStop(1,'#ffffff00');g.fillStyle=f;g.fillRect(x-d,y-d,2*d,2*d)}}
let tex=new T.CanvasTexture(c);tex.colorSpace=T.SRGBColorSpace;return surfaces[key]=tex}
const halo=color=>new T.ShaderMaterial({transparent:true,depthWrite:false,blending:T.AdditiveBlending,uniforms:{c:{value:new T.Color(color)}},vertexShader:'varying vec3 n;void main(){n=normalMatrix*normal;gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);}',fragmentShader:'uniform vec3 c;varying vec3 n;void main(){float f=1.-abs(normalize(n).z);gl_FragColor=vec4(c,pow(f,2.5)*.8);}'})
function planet(p,r,image,rocky){
add(p,new T.SphereGeometry(r,48,32),new T.MeshPhongMaterial({map:surface(image,rocky),shininess:rocky?2:14,specular:0x1b2a38}))
add(p,new T.SphereGeometry(r*1.1,48,32),halo(tone(image)[2]))
}
const rim=new T.ShaderMaterial({transparent:true,depthWrite:false,blending:T.AdditiveBlending,vertexShader:'varying vec3 n;void main(){n=normalMatrix*normal;gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);}',fragmentShader:'varying vec3 n;void main(){float f=1.-abs(normalize(n).z);gl_FragColor=vec4(.30,.69,1.,.025+pow(f,3.)*.9);}'})
add(shell,new T.SphereGeometry(1.17,96,64),rim)
for(let j=-7;j<=7;j++){let y=j*.15;orbit(shell,Math.sqrt(1.17**2-y*y),.17).position.y=y}
for(let j=0;j<10;j++){let l=orbit(shell,1.17,.17);l.rotation.order='YXZ';l.rotation.x=PI/2;l.rotation.y=PI*j/10}
for(let r of [1.25,1.32,1.51,1.56,1.78])orbit(hoops,r,.44)
for(let j=0;j<120;j++){let a=tau*j/120;curve(hoops,[1.34,j%5?1.38:1.46].map(r=>new V(Math.cos(a)*r,0,Math.sin(a)*r)),0xc5edff,j%5?.38:.92)}
for(let j=0;j<4;j++)orbit(hoops,1.59,.96,0xffd199,j*PI/2,j*PI/2+.69)
glow(shell,6,0x2878e9,.42)
const backdrop=new T.Group();world.add(backdrop)
for(let r of [2.66,3.98,4.12,4.8])orbit(backdrop,r,.19)
let coords=[],depths=[],bodies=[],belts=[],built
// The root sits at the center. Its children share one orbit, split between the
// left and right so the tilted view never puts one in front of the core, and
// balanced by subtree size. Every deeper node is a moon fanned out beyond its parent.
function layout(){
coords=nodes.map(()=>[0,0,0]);depths=nodes.map(()=>0)
let kids=i=>nodes.map((n,j)=>j).filter(j=>j&&(nodes[j][3]===i||!i&&nodes[j][3]<0)),size=i=>1+kids(i).reduce((n,j)=>n+size(j),0)
let moons=(i,r,a0,depth)=>kids(i).forEach((j,k,all)=>{
let a=a0+(all.length>1?(k/(all.length-1)-.5)*2.2/depth:0),c=coords[i]
coords[j]=[c[0]+r*Math.cos(a),0,c[2]+r*Math.sin(a)];depths[j]=depth+1;moons(j,r*.56,a,depth+1)})
let sides=[[],[]],weight=[0,0]
for(let j of kids(0).sort((a,b)=>size(b)-size(a))){let side=weight[0]>weight[1]?1:0;sides[side].push(j);weight[side]+=size(j)}
sides.forEach((list,side)=>list.forEach((j,m)=>{let a=(side?0:PI)+(m-(list.length-1)/2)*.75
coords[j]=[2.66*Math.cos(a),0,2.66*Math.sin(a)];depths[j]=1;moons(j,1.49,a,1)}))
}
function build(){
if(built===demo)return;built=demo
bodies.forEach(o=>world.remove(o));belts.forEach(b=>energy.remove(b.g))
layout()
bodies=coords.map((p,i)=>{let m=new T.Group();world.add(m);m.position.set(...p);if(i){planet(m,depths[i]<2?.235:.168,nodes[i][1],depths[i]>1);orbit(m,depths[i]<2?.39:.31,.5);glow(m,1.3,tone(nodes[i][1])[2],.3)}return m})
core.clear();let root=surface(nodes[0][1],false)
add(core,new T.SphereGeometry(.6,64,48),new T.MeshPhongMaterial({map:root,emissiveMap:root,emissive:0xffffff,emissiveIntensity:.55,shininess:20}));add(core,new T.SphereGeometry(.66,48,32),halo(tone(nodes[0][1])[2]))
belts=bodies.map(belt)
}
const beacon=glow(world,1.38,0xffa444,1);let ring=orbit(world,.47,.98,0xffd393)
const axis=curve(world,[new V(0,-2.5,0),new V(0,2.55,0)],0xb7eaff,.5,true)
const dots=[-2.5,2.55].map(y=>{let s=glow(world,.34,0xffe6ba,1);s.position.y=y;return s})
function trace(a,b,color,dash){
let start=bodies[a].position,end=bodies[b].position,mid=start.clone().lerp(end,.5);mid.y+=start.x*end.x<0?3.35:.37
let path=new T.QuadraticBezierCurve3(start,mid,end)
curve(links,path.getPoints(70),color,.85,dash)
let arrow=add(links,new T.ConeGeometry(.053,.16,10),new T.MeshBasicMaterial({color}));arrow.position.copy(path.getPoint(.69));arrow.quaternion.setFromUnitVectors(new V(0,1,0),path.getTangent(.69))}
let labels=[]
function refresh(){
$('space').hidden=view>=2;$('stage').hidden=view<2
if(view!==0)exploded=false;if(view>=2||exploded)playing=false
if(exploded&&!paused)$('space').animate([{transform:'scale(.78)',opacity:.15},{transform:'scale(1)',opacity:1}],{duration:380,easing:'ease-out'})
let own=!view&&tree
$('switch').innerHTML=galaxy?'':view===0?buttons(['Routes','Ownership'],tree,'tree'):''
$('key').innerHTML=galaxy?'☀ Star　=　program　　● Planet　=　node':view===1?reach(sel).length-1+' downstream nodes':view>=2||!routes.length||exploded?'':own?'Parent → child':'<span style="color:#a9dfff">━━ Call</span>　　 <span style="color:#87efdb">┄┄ Spawn</span>'
$('goal').innerHTML=galaxy?'<label>Program　/　'+systems[demo].name+'</label><div>'+systems[demo].description+'</div>':'<label>Goal　/　'+nodes[sel][0]+'</label><div>'+(nodes[sel][2]||'No intent declared')+'</div>'
$('explode').hidden=view!==0||galaxy;$('explode').textContent=exploded?'← Whole program':'Inspect layers　↗'
$('motion').textContent=paused?'Resume':'Pause'
if(galaxy){
$('labels').innerHTML='';labels=[]
suns.forEach((s,k)=>{let el=document.createElement('button');el.className='node star'+(k===demo?' chosen':'');el.innerHTML=systems[k].name+'<small>'+s.count+' node'+(s.count===1?'':'s')+'　·　'+systems[k].p.Revision+'</small>';el.onclick=()=>k===demo?enter(k):pickStar(k);$('labels').append(el);labels.push({obj:s.g,el,off:.3,dx:0})})
resize();return}
links.children.forEach(l=>{l.material.dispose();l.geometry.dispose()});links.clear()
let connected=reach(sel);bodies.forEach((o,i)=>{o.position.set(...coords[i]);if(i>0){let depth=0,j=i;while(j>0){depth++;j=nodes[j]?.[3]??0}o.scale.setScalar(depth>1?.78:1)}})
if(own)for(let i=1;i<nodes.length;i++){
const parent=nodes[i][3];if(parent<=0)continue
const center=bodies[parent].position,d=bodies[i].position.clone().sub(center),tan=new V(-d.z,0,d.x).normalize().multiplyScalar(.68)
curve(links,Array.from({length:121},(_,j)=>center.clone().addScaledVector(d,Math.cos(tau*j/120)).addScaledVector(tan,Math.sin(tau*j/120))),0x8bd8ff,.31,true)}
for(let [a,b,k] of own?nodes.slice(1).map((n,i)=>[n[3],i+1,'parent']):routes)trace(a,b,view===1&&!connected.includes(a)?0x374659:k==='spawn'?0x87efdb:0xa9dfff,k==='spawn')
links.visible=backdrop.visible=!exploded&&nodes.length>1
beacon.visible=!exploded&&entry!==0;beacon.position.copy(bodies[entry].position);ring.visible=!!sel&&!exploded;ring.position.copy(bodies[sel].position)
$('labels').innerHTML='';labels=[]
function tag(i,obj,title,sub,off,dx=0){
let el=document.createElement('button');el.className='node'+(sel===i?' chosen':'');el.innerHTML=title+'<small>'+sub+'</small>';el.onclick=()=>{if(i===sel&&view===0){exploded=!exploded;resetCamera();target=1}pick(i)}
el.style.opacity=view===1&&!connected.includes(i)?.35:1;$('labels').append(el);labels.push({obj,el,off,dx})}
bodies.forEach((obj,i)=>{obj.visible=!exploded&&i<nodes.length;if(obj.visible)tag(i,obj,nodes[i][0],(i===entry?'ENTRY · ':own&&nodes[i][3]>0?'MOON · ':'')+nodes[i][1],i?.25:1.23)})
if(exploded){let n=nodes[sel];tag(sel,shell,'Image',n[1],-.25,1.95);tag(sel,core,demo===1?'Commands':'Execution core',demo===1?commands[sel].join(' · '):'CONCEPT',-.2,-1.95);tag(sel,hoops,'Capabilities',n[4]?.replaceAll(', ',' · ')||'None declared',-.12,2.02)}
resize()
}
function resize(){w=$('space').clientWidth;h=$('space').clientHeight;if(!w||!h)return
unit=Math.min(w/9.35,h/7.22)*zoom
renderer.setPixelRatio(Math.min(1.75,devicePixelRatio));renderer.setSize(w,h,false)
Object.assign(camera,{left:-w/2/unit,right:w/2/unit,top:h*.5/unit,bottom:-h*.5/unit});camera.updateProjectionMatrix()}
let last=0
function frame(t){
requestAnimationFrame(frame);if(t-last<32||view>=2||document.hidden)return
let dt=Math.min(75,t-last)*.001;if(dynamic)clock=cursor*1.8;else if(!paused)clock+=dt;last=t
let smooth=paused?1:1-Math.exp(-dt*8)
zoom+=(target-zoom)*smooth
unit=Math.min(w/9.35,h/7.22)*zoom
Object.assign(camera,{left:-w/2/unit,right:w/2/unit,top:h*.5/unit,bottom:-h*.5/unit});camera.updateProjectionMatrix()
// The open program sits at its star at 1/K scale. Entering magnifies the
// galaxy by K around that star while the program grows to full size.
let ease=paused?1:1-Math.exp(-dt*3),goal=galaxy?0:1
depth+=(goal-depth)*ease;if(Math.abs(goal-depth)<.002)depth=goal
let k=K**depth;if(!paused)spin+=dt*.008*(1-depth)
spiral.visible=galaxy||!exploded;spiral.scale.setScalar(k);spiral.position.set(0,0,-5)
let wide=Math.max(.12,.62-(zoom-.88)*.2),near=Math.max(.045,.44-(zoom-.64)*.43)
milky.material.opacity=wide*(1-depth)**1.5;haze.material.opacity=near*depth**2
distant.visible=depth>0&&!exploded;distant.position.z=-5;distant.rotation.order='XYZ';distant.rotation.x=.76+tilt;distant.rotation.y=yaw;haze.rotation.y=spin
spiral.rotation.order='XYZ';spiral.rotation.x=.76+tilt;spiral.rotation.y=yaw;milky.rotation.y=cosmos.rotation.y=spin
spiral.updateMatrixWorld(true)
let home=suns[demo].g.getWorldPosition(new V())
spiral.position.x-=home.x*depth;spiral.position.y-=home.y*depth;home.multiplyScalar(1-depth)
suns.forEach((s,j)=>{s.g.scale.setScalar(1/k);s.g.visible=j!==demo||depth<.03;s.planets.forEach((o,q)=>o.rotation.y=clock*.5/(q+1)+q*2.1)})
for(let [j,s] of suns.entries()){let seq=sequences[j],i=Math.min(Math.floor(cursor),seq.length-1),f=state(i,seq),[n,kind]=seq[i]
s.planets.forEach((o,q)=>{let x=dynamic&&f[q+1];o.mesh.material.color.setHex(x&&x.alive?hue[x.pid]:o.base);o.mesh.scale.setScalar(x&&x.alive&&n===q+1?1.7:1)})
s.light.material.color.setHex(!dynamic?0xffc27a:kind==='Complete'?0x7d8aa0:hue[f[n].pid])}
world.visible=depth>.03;world.scale.setScalar(k/K);world.position.set(home.x,home.y,0)
$('labels').style.opacity=galaxy?1-T.MathUtils.smoothstep(depth,0,.4):T.MathUtils.smoothstep(depth,.6,1)
world.rotation.order='XYZ';world.rotation.x=.45+tilt;world.rotation.y=yaw
core.rotation.set(.45,clock*.19,.25);shell.rotation.y=-clock*.08;hoops.rotation.y=clock*.12
shell.position.y=exploded?1.64:0;shell.scale.setScalar(exploded?.62:1);hoops.position.y=exploded?-1.53:0
bodies.forEach((o,i)=>o.rotation.y=clock*.13+i)
world.updateMatrixWorld(true)
animateEnergy(dt)
let center=galaxy?home.multiplyScalar(Math.max(T.MathUtils.smoothstep(zoom,.95,2.4),depth)):depth<.99?home:bodies[focus].getWorldPosition(new V()).multiplyScalar(exploded?0:T.MathUtils.smoothstep(zoom,.98,1.79))
camera.position.x+=(center.x-camera.position.x)*smooth;camera.position.y+=(center.y-camera.position.y)*smooth
renderer.render(scene,camera)
for(let {obj,el,off,dx} of labels){let p=obj.getWorldPosition(new V()).project(camera)
let top=h*(1-p.y)/2+off*unit
el.style.left=(w*(p.x+1)/2+dx*unit)+'px';el.style.top=top+'px';el.hidden=top<h*.115||top>h*.805}
}
let drag
const gl=$('gl')
gl.onpointerdown=e=>{drag=[e.clientX,e.clientY,yaw,tilt];gl.setPointerCapture(e.pointerId)}
gl.onpointermove=e=>{if(drag){yaw=drag[2]+(e.clientX-drag[0])*.006;tilt=Math.max(-.35,Math.min(.7,drag[3]+(e.clientY-drag[1])*.005))}}
gl.onlostpointercapture=()=>drag=null
gl.onpointerup=e=>{if(drag&&Math.hypot(e.clientX-drag[0],e.clientY-drag[1])<5&&!exploded){let r=gl.getBoundingClientRect();for(let {obj,el} of labels){let p=obj.getWorldPosition(new V()).project(camera);if(Math.hypot(e.clientX-r.left-w*(p.x+1)/2,e.clientY-r.top-h*(1-p.y)/2)<unit*(obj===bodies[0]?1.13:galaxy?.55:.38)){el.click();break}}}drag=null}
function magnify(k){target=Math.min(exploded?1.35:4.3,Math.max(.62,target*k))}
gl.onwheel=e=>{e.preventDefault()
if(galaxy){
if(e.deltaY<0&&target<=1.05){let r=gl.getBoundingClientRect(),min=Infinity,near=demo
suns.forEach((s,k)=>{let p=s.g.getWorldPosition(new V()).project(camera),dist=Math.hypot(e.clientX-r.left-w*(p.x+1)/2,e.clientY-r.top-h*(1-p.y)/2);if(dist<min){min=dist;near=k}});pickStar(near)}
magnify(Math.exp(-e.deltaY*.0022));if(target>2)enter(demo);return}
if(!exploded&&e.deltaY>0&&target<=.63)return leave()
if(!exploded&&e.deltaY<0&&target<=1.05){
let r=gl.getBoundingClientRect(),min=Infinity
for(let i=0;i<nodes.length;i++){
let p=bodies[i].getWorldPosition(new V()).project(camera),dist=Math.hypot(e.clientX-r.left-w*(p.x+1)/2,e.clientY-r.top-h*(1-p.y)/2)
if(dist<min){min=dist;focus=i}}
follow=false;$('follow').checked=false;pick(focus)}
magnify(Math.exp(-e.deltaY*.0022))}
$('labels').onwheel=e=>gl.onwheel(e)
$('more').onclick=()=>{focus=sel;magnify(1.35)};$('less').onclick=()=>magnify(1/1.15)
$('reset').onclick=()=>{resetCamera();follow=false;$('follow').checked=false}
$('motion').onclick=()=>{paused=!paused;$('motion').textContent=paused?'Resume':'Pause'}
$('sample').onchange=e=>{demo=e.target.selectedIndex;exploded=false;pick(0)}
$('explode').onclick=()=>{exploded=!exploded;$('reset').click();target=1;draw()}
Object.assign(window,{draw,pick,enter,pickStar})
// The selected program is demo in both views. The dynamic overlay and its
// cursor carry across, clamped to the selected program's run.
const K=8
function select(k){if(k!==demo){demo=k;sel=0;now=-1;cursor=Math.min(cursor,sequences[k].length-1)}}
function pickStar(k){select(k);draw()}
function enter(k){select(k);galaxy=false;view=tree=0;follow=exploded=false;$('follow').checked=false;focus=0;target=.88;draw()}
function leave(){galaxy=true;view=0;follow=exploded=false;$('follow').checked=false;focus=0;target=.88;draw()}
$('back').onclick=leave
window.setTab=(v)=>{view=v;draw()};window.setTree=(v)=>{tree=v;draw()}
const spiral=new T.Group();scene.add(spiral)
let seed=587,R=()=> (seed=seed*16807%2147483647)/2147483647
const points=[],colors=[]
// Each arm rises and falls along its length, so a tilted view shows stacked waves.
const wave=(r,arm)=>.2*Math.sin(r*1.3+arm*2.1)*Math.min(1,r/1.5)
for(let i=0;i<48000;i++){
let r=R()**.78*5.6,a=r*.93+(i%3)*tau/3+(R()+R()+R()-1.5)*(.20+.33/(.25+r))+(i%5===0?R()*tau:0)
let f=(.15+R()**5)*Math.min(1,(5.6-r)/2)
points.push(r*Math.cos(a),wave(r,i%3)+(.08+.18/(r+.3))*(R()+R()-1),r*Math.sin(a))
colors.push(...new T.Color(r<1.08?0xffd09c:R()<.08?0xe69d73:0x6aa8ff).multiplyScalar(f).toArray())
}
let dust=new T.BufferGeometry()
dust.setAttribute('position',new T.Float32BufferAttribute(points,3));dust.setAttribute('color',new T.Float32BufferAttribute(colors,3))
let milky=new T.Points(dust,new T.PointsMaterial({size:1.25,sizeAttenuation:false,vertexColors:true,opacity:.52,transparent:true,depthWrite:false,blending:T.AdditiveBlending}))
spiral.add(milky)
// Inside a program the backdrop is the whole galaxy again, unmagnified.
const distant=new T.Group(),haze=new T.Points(dust,milky.material.clone());distant.add(haze);scene.add(distant)
const cosmos=new T.Group();spiral.add(cosmos)
const suns=systems.map((s,k)=>{
let g=new T.Group(),ids=[s.p.Root,...Object.keys(s.p.Nodes).filter(id=>id!==s.p.Root)],count=ids.length,r=1.35+k*.8,a=r*.93+(k%3)*tau/3;cosmos.add(g);g.position.set(r*Math.cos(a),wave(r,k%3),r*Math.sin(a))
let light=glow(g,.7+.06*count,0xffc27a,.95);add(g,new T.SphereGeometry(.06,16,12),new T.MeshBasicMaterial({color:0xfff3dc}))
let planets=ids.slice(1).map((id,j)=>{let o=new T.Group(),d=.17+.07*j;g.add(o);orbit(g,d,.3);o.base=tone(s.p.Nodes[id].Image)[1];o.mesh=add(o,new T.SphereGeometry(.026,12,10),new T.MeshBasicMaterial({color:o.base}));o.mesh.position.x=d;return o})
return {g,count,light,planets}})
// Each beat describes a simulated transition, independent of the camera.
const sequences=[
[[0,'Boot'],[1,'Call',0],[3,'Spawn',1],[4,'Spawn',1],[3,'Read'],[4,'Read'],[3,'Exit',1],[4,'Exit',1],[1,'Return',0],[2,'Call',0],[5,'Call',2],[5,'Return',2],[6,'Call',2],[6,'Return',2],[2,'Return',0],[0,'Complete']],
[[0,'Boot'],[1,'Call',0],[1,'Return',0],[2,'Call',0],[3,'Call',2],[3,'Return',2],[4,'Call',2],[4,'Return',2],[2,'Return',0],[0,'Complete']],
[[1,'Boot'],[2,'Call',1],[2,'Return',1],[3,'Spawn',1],[3,'Exit',1],[1,'Complete']],
[[0,'Boot'],[0,'Read'],[0,'Complete']],
[[0,'Boot'],[0,'List'],[0,'Read'],[0,'Complete']]]
let dynamic=false,playing=false,cursor=0,speed=1,target=.88,focus=0,now=-1,follow=false
const hue=[0xffbb68,0x46ffdc,0xbb98ff],hex=['#ffcf86','#80ffe2','#cea8ff']
const energy=new T.Group();world.add(energy)
function aura(size,col){let s=glow(energy,size,col,1);s.material.depthTest=false;s.renderOrder=20;return s}
let flare=aura(6,hue[0]),ray=aura(1,0xffcca3)
const wakes=Array.from({length:4},(_,i)=>{let l=orbit(energy,1,1,i%2?0xff9944:0xffefad);l.rotation.x=.6+i*.04;l.material.blending=T.AdditiveBlending;return l})
function belt(){
let g=new T.Group();energy.add(g)
let lamp=glow(g,1.7,hue[0],.9);lamp.material.depthTest=false;lamp.renderOrder=9
let arcs=Array.from({length:6},(_,j)=>orbit(g,.51+j*.048,.9,0xffffff,j*.91,j*.91+1.35+j*.26))
let dot=add(g,new T.SphereGeometry(.021,12,10),new T.MeshBasicMaterial({color:0xffffff}))
return {g,lamp,arcs,dot}}
const stream=Array.from({length:36},(_,j)=>aura(.29*(1-j/43),0xffebba))
const filaments=Array.from({length:32},(_,j)=>{
let a=j%4*1.57+.52,twist=Math.sin(j*43)*.17
let coords=Array.from({length:65},(_,k)=>{
let t=k/64,r=.56+(1.19+.26*Math.sin(j*12))*Math.sin(t*PI),phi=a+.62*(t-.5)+twist*Math.sin(t*PI)
return new V(r*Math.cos(phi),r*Math.sin(phi),Math.sin(t*6.28)*.31+twist)})
let l=curve(energy,coords,0xffbf55,.5);l.material.blending=T.AdditiveBlending;return l})
let plume=new T.BufferGeometry(),sparks=new Float32Array(1800*3)
plume.setAttribute('position',new T.BufferAttribute(sparks,3))
const fire=new T.Points(plume,new T.PointsMaterial({size:1.7,sizeAttenuation:false,color:0xffb35a,opacity:.85,transparent:true,blending:T.AdditiveBlending,depthWrite:false}))
fire.frustumCulled=false;energy.add(fire)
function sequence(){return sequences[demo]}
function state(t,seq=sequence()){
let frames=[],pid=0,count=0
for(let j=0;j<=Math.floor(t);j++){
let [n,k,a]=seq[j]
if(['Boot','Call','Spawn'].includes(k))frames[n]={pid:k==='Call'?frames[a].pid:pid++,id:++count,root:k!=='Call',alive:true}
if(['Exit','Return','Complete'].includes(k))frames[n].alive=false
}
return frames
}
function transport(){
$('toggle').textContent=playing?'Ⅱ　Pause':cursor>=sequence().length-1?'↻　Replay':'▶　Play'
$('seek').value=cursor
$('seek').style.setProperty('--progress',100*cursor/(sequence().length-1)+'%')
}
function renderBeat(){
let i=Math.floor(cursor),[n,k,a]=sequence()[i],f=state(cursor),p=f[n].pid
let active=f.filter(x=>x.alive),live=new Set(active.map(x=>x.pid))
$('counter').textContent='Event '+(i+1)+' / '+sequence().length
$('event').textContent=k+' · '+nodes[n][0]
$('event').style.color=hex[p]
$('counts').textContent=live.size+' active process'+(live.size===1?'':'es')+'　/　'+active.length+' frame'+(active.length===1?'':'s')
$('processes').innerHTML=[...new Set(f.filter(Boolean).map(x=>x.pid))].map(id=>'<button onclick="locate('+f.findIndex(x=>x?.pid===id&&x.root)+')" style="color:'+hex[id]+';opacity:'+(live.has(id)?1:.48)+'">◉ P'+(id+1)+(live.has(id)?'':' exited')+'</button>').join('')
$('description').textContent='P'+(p+1)+' · F'+f[n].id+'　'+(a==null?({Boot:'Entry frame created',Read:'Read through FD 3',List:'List through FD 3',Complete:'Run finished'})[k]:['Call','Spawn'].includes(k)?'From '+nodes[a][0]:'To '+nodes[a][0])
if(follow&&!exploded&&!galaxy){focus=n;target=n?1.92:1.18}
if(galaxy)suns.forEach((s,j)=>{let seq=sequences[j],e=Math.min(i,seq.length-1),sub=labels[j]?.el.querySelector('small');if(!sub)return
sub.textContent=!dynamic?labels[j].base:seq[e][1]==='Complete'?'Complete':'Event '+(e+1)+' / '+seq.length+'　·　'+seq[e][1];sub.style.color=dynamic?hex[state(e,seq)[seq[e][0]].pid]:''})
else for(let [j,label] of labels.entries()){
if(exploded)break
let sub=label.el.querySelector('small'),frame=f[j]
sub.textContent=dynamic&&frame?'P'+(frame.pid+1)+' · F'+frame.id+' · '+(frame.alive?(j===n?'ACTIVE':'OPEN'):'DONE'):label.base
sub.style.color=dynamic&&frame?hex[frame.pid]:''
}
now=i;transport()
}
function setTime(t,run=false){
playing=run;cursor=Math.max(0,Math.min(sequence().length-1,t));renderBeat()
}
function controls(){
$('motion').hidden=dynamic;$('timeline').hidden=!dynamic||view>1
$('overlay').disabled=view>1
$('overlay').classList.toggle('on',dynamic)
$('overlay').setAttribute('aria-pressed',dynamic)
$('overlay').textContent=dynamic?'✦　Dynamic overlay　ON':'✦　Dynamic overlay'
$('seek').max=sequence().length-1
$('ticks').innerHTML=sequence().map(([n,k],i)=>'<button onclick="jump('+i+')" title="'+k+' · '+nodes[n][0]+'" aria-label="Event '+(i+1)+' '+k+'" style="left:'+100*i/(sequence().length-1)+'%;color:'+hex[state(i)[n].pid]+'">◆</button>').join('')
for(let label of labels)label.base=label.el.querySelector('small').textContent
if(dynamic)renderBeat();$('overlay').title='Show simulated process events over the static plan'
}
function animateEnergy(dt){
energy.visible=dynamic&&!exploded
if(!dynamic)return
if(playing){cursor=Math.min(sequence().length-1,cursor+dt*speed/1.8);if(cursor===sequence().length-1)playing=false}
if(Math.floor(cursor)!==now)renderBeat()
transport()
let [n,k,a]=sequence()[now],f=state(cursor),p=f[n].pid,u=cursor-now,origin=bodies[n].position
for(let [j,b] of belts.entries()){
let x=f[j];b.g.visible=!!x?.alive
if(!b.g.visible)continue
b.g.position.copy(bodies[j].position)
b.g.scale.setScalar(j?x.root?1.2:.68:2.45)
b.g.rotation.set(.28+Math.sin(j)*.45,cursor*2+j,.16*Math.cos(j))
b.lamp.material.color.setHex(hue[x.pid]);b.lamp.material.opacity=j===n?.95:.46
b.arcs.forEach((l,q)=>{l.material.color.setHex(hue[x.pid]);l.material.opacity=x.root?.93-q*.11:.45-q*.06;l.visible=x.root||q<2})
b.dot.position.set(.68,0,0)
}
let burst=k==='Boot'||k==='Spawn',z=n?.53:1
let intensity=(burst?1:.42)*(1-u)**1.4
for(let x of [flare,ray,fire,...wakes]){x.visible=k!=='Complete';x.position.copy(origin)}
flare.material.color.setHex(hue[p]);flare.material.opacity=intensity;flare.scale.setScalar(z*(4+u*5))
ray.scale.set(z*(6+u*6),.32*z,1);ray.material.opacity=intensity
wakes.forEach((l,j)=>{l.visible=burst;l.scale.setScalar(z*(.53+Math.sqrt(u+.01)*(2.6+j*.28)));l.material.opacity=intensity*(1-j*.15);l.material.color.setHex(hue[p])})
filaments.forEach((l,j)=>{l.visible=burst;l.position.copy(origin);l.scale.setScalar(z*(.54+.69*Math.sin(PI*Math.sqrt(u))));l.rotation.z=.26*u;l.material.color.setHex(hue[p]);l.material.opacity=.65*intensity;l.geometry.setDrawRange(0,Math.min(65,Math.ceil(230*u)+6))})
fire.visible=burst;fire.material.opacity=intensity;fire.material.color.setHex(hue[p])
if(burst){
for(let j=0;j<1800;j++){let angle=j*2.39996,r=z*(.49+Math.sqrt(u+.05)*(.25+2.3*(Math.sin(j*419)*.5+.5)**3)),e=Math.sin(j*13.91)*.35+.22*Math.sin(angle*5+u*4)
sparks[3*j]=r*Math.cos(angle+u*.43);sparks[3*j+1]=r*e;sparks[3*j+2]=r*Math.sin(angle+u*.43)}
plume.attributes.position.needsUpdate=true}
if(a!=null){
let src=bodies[a].position,dst=origin,mid=src.clone().lerp(dst,.5);mid.y+=src.x*dst.x<0?3.35:.37
let path=new T.QuadraticBezierCurve3(src,mid,dst),rev=k==='Exit'||k==='Return'
stream.forEach((s,j)=>{let v=u*1.32-j*.01;s.visible=v>=0&&v<=1;if(!s.visible)return
s.position.copy(path.getPoint(rev?1-v:v));s.position.y+=.033*Math.sin(j*.6+cursor*13);s.material.color.setHex(j<4?0xffffed:hue[p]);s.material.opacity=1-j/36})
}else stream.forEach(s=>s.visible=false)
}
function resetCamera(){target=.88;focus=0;yaw=tilt=0}
window.locate=i=>{follow=false;$('follow').checked=false;focus=i;target=i?2.25:1.32;pick(i)}
$('overlay').onclick=()=>{dynamic=!dynamic;playing=dynamic&&!paused&&cursor===0;now=-1;if(exploded)resetCamera();exploded=false;follow=false;$('follow').checked=false;draw()}
$('toggle').onclick=()=>{if(cursor>=sequence().length-1)cursor=0;playing=!playing;renderBeat()}
$('seek').oninput=e=>setTime(+e.target.value)
window.jump=t=>setTime(t)
$('prev').onclick=()=>setTime(Math.floor(cursor)-1)
$('next').onclick=()=>setTime(Math.floor(cursor)+1)
$('rate').onchange=e=>speed=+e.target.value
$('follow').onchange=e=>{follow=e.target.checked;if(follow)renderBeat();else resetCamera()}
$('sample').innerHTML='<option value=g>Galaxy · all programs</option>'+systems.map((x,i)=>'<option value="'+i+'">'+x.name+'</option>').join('')
$('sample').onchange=e=>e.target.value==='g'?leave():enter(+e.target.value)
window.onkeydown=e=>{if(e.key==='Escape'){if(!galaxy&&!exploded)leave();else{exploded=false;resetCamera();draw()}}if(dynamic&&view<2&&e.target===document.body){if(e.key==='ArrowLeft')$('prev').click();if(e.key==='ArrowRight')$('next').click();if(e.code==='Space'){e.preventDefault();$('toggle').click()}}}

window.onresize=()=>{sky();resize()};sky();draw();requestAnimationFrame(frame)