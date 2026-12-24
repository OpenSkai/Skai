const {Skai,canon,CLAIMS}=require('./loop.js'); const p=(k,v)=>console.log(k.padEnd(46),v)
let seed=1; const rnd=n=>{seed=(seed+0x6D2B79F5)|0;let t=Math.imul(seed^seed>>>15,1|seed);t=t+Math.imul(t^t>>>7,61|t)^t;return((t^t>>>14)>>>0)%n}
const same=(a,b)=>canon(a.places)===canon(b.places)&&canon([...a.open])===canon([...b.open])
// 1 the race, with X missing and then arriving
{ const s=new Skai(); s.act(s.show('human'),{path:[[0,0],[0,9]]}); const mark=s.places.page[0]
  const h=s.show('human'),a=s.show('ai'); const saw=canon(s.open.get(h).y)
  s.act(a,{erase:mark}); s.act(h,{erase:mark}); s.act(s.show('ai'),{name:'X',path:[[5,5]]})
  p('race: first / second',canon(s.places[mark])+' / '+canon(s.places['lost/human']))
  const cut=s.log.findIndex(l=>l.n===h)+1, r=Skai.replay(s.log.slice(0,cut)); p('replayed: what the human was shown is the same',canon(r.open.get(h).y)===saw&&saw.includes('["X",{"unknown"'))
  p('X now',canon(s.places.X)); p('whole replay same, complaints',[same(s,Skai.replay(s.log)),Skai.replay(s.log).bad.length].join(', ')) }
// 2 random games, cut at every line, continued
function game(n,sd){ seed=sd; const s=new Skai(),ends=[]; for(let i=0;i<n;i++){ if(!s.open.size||rnd(3)===0)s.show(rnd(2)?'human':'ai')
  else{const ks=[...s.open.keys()],k=ks[rnd(ks.length)],pg=s.places.page??[]; s.act(k,pg.length&&rnd(2)?{erase:pg[rnd(pg.length)]}:rnd(6)?{path:[[i,rnd(9)]]}:{name:'X',path:[[i,i]]})} ends.push([s.log.length,canon(s.places)]) } return[s,ends] }
let cuts=0,wrong=0,lost=0,games=0,full=0,all=0
for(let g=1;g<=20;g++){ const[s,ends]=game(25,g); games++; lost+=Object.keys(s.places).filter(k=>k.startsWith('lost')).length; full+=Buffer.byteLength(canon(s.log)); if(!same(s,Skai.replay(s.log)))wrong++
  for(let c=1;c<=s.log.length;c++){ cuts++; const r=Skai.replay(JSON.parse(JSON.stringify(s.log.slice(0,c)))).settle(); const e=ends.find(([n])=>n>=c); if(r.bad.length||canon(r.log)!==canon(s.log.slice(0,e[0]))||canon(r.places)!==e[1])wrong++ } }
p('crashes at every line: cuts / wrong',`${cuts} / ${wrong}   (${games} games, ${lost} with a loser)`)
// 3 a wrong claim about a core, and about a person
{ const s=new Skai(); s.ask('drifts',1).ask('drifts',1); p('a core that drifts',canon(Skai.replay(s.log).bad)) }
{ const c={...CLAIMS,human:true}, s=new Skai(c); s.act(s.show('human'),{path:[[1,2]]}); let r; try{r=Skai.replay(s.log,c);r=canon(r.bad)+' page: '+canon(r.places)}catch(e){r='threw '+e.message} p('a person labelled as repeating',r) }
// 4 trust as a projection of the log alone
{ const[s]=game(60,99); s.ask('drifts',1).ask('drifts',1); const t={}; for(const l of s.log)if(l.of!==undefined){const b=s.log[l.of],k=b.x+' '+b.y.a;(t[k]??={x:b.x,z:[]}).z.push(l.z.a)}
  const o={}; for(const{x,z}of Object.values(t)){const r=o[x]??={crossed:0,repeats:0,'same y, other z':0};r.crossed+=z.length;r.repeats+=z.length-1;if(new Set(z).size>1)r['same y, other z']++} console.table(o) }
