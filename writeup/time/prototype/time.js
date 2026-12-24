const {Skai}=require('./loop.js'); let seed; const rnd=n=>{seed=(seed+0x6D2B79F5)|0;let t=Math.imul(seed^seed>>>15,1|seed);t=t+Math.imul(t^t>>>7,61|t)^t;return((t^t>>>14)>>>0)%n}
const T={}, add=(k,b,same)=>{const r=(T[k]??={})[b]??=[0,0];r[0]+=same;r[1]++}
for(let g=1;g<=30;g++){ seed=g; const s=new Skai(); for(let i=0;i<40;i++){ if(!s.open.size||rnd(3)===0)s.show(rnd(2)?'human':'ai'); else{const ks=[...s.open.keys()],k=ks[rnd(ks.length)],pg=s.places.page??[]; s.act(k,pg.length&&rnd(2)?{erase:pg[rnd(pg.length)]}:rnd(6)?{path:[[i,rnd(9)]]}:{name:'X',path:[[i,i]]})} }
  const puts={}, by={}
  for(const l of s.log){ if(l.of===undefined)continue; const b=s.log[l.of], y=s.store.get(b.y.a)
    if(b.x==='put')(puts[y[0]]??=[]).push(l.n)
    if(b.x==='open'||b.x==='text'){const key=b.x+b.y.a; for(const e of by[key]??=[]){ const same=e.z===l.z.a, d=l.n-e.n; add(b.x+', any crossings between',d<30?'a <30':d<100?'b <100':d<300?'c <300':'d 300+',same)
      if(b.x==='open'){const w=(puts[y]??[]).filter(n=>n>e.n&&n<l.n).length; add('open, writes to that place between',w>3?'4+':String(w),same)} } by[key].push({n:l.n,z:l.z.a})} } }
for(const[k,v]of Object.entries(T)){console.log(k);for(const b of Object.keys(v).sort())console.log('  ',b.padEnd(8),`${(100*v[b][0]/v[b][1]).toFixed(1)}% same of ${v[b][1]}`)}
