// A handle follows the entry showing it. Values start at their reply or their
// inline reference. A pinned position takes precedence over later inspections.
function handlePositions(s,items=s.entries){
  const positions=new Map([[1,{x:0,y:-38}]])
  for(const e of items){
    const origin={x:e.x,y:e.top,entry:e}
    if(e.handle)positions.set(e.handle,origin)
    if(e.options.kind==='reply' && e.handle && e.parent?.handle){
      const first=e.parent.handle+1
      for(let n=first;n<e.handle;n++)positions.set(n,origin)
      for(const r of e.rows){
        if(r.style.literal || r.style.code || r.action)continue
        for(const m of r.str.matchAll(handlePattern)){
          const n=Number(m[1])
          if(n>=first && n<e.handle)
            positions.set(n,{x:e.x+r.x+width(r.str.slice(0,m.index),r.font),y:r.y,entry:e})
        }
      }
    }
    if(e.options.kind==='handle' && !e.options.failed && e.options.level>0)
      positions.set(e.options.level,origin)
  }
  for(const [n,p] of s.pins||[])positions.set(n,p)
  return positions
}
const roundPaper=n=>Math.round(n*10)/10
function observation(s,origin=s.pen,items=s.entries){
  const {x,y}=origin
  const nearby=Array.from(handlePositions(s,items),([handle,p])=>({
    handle,dx:roundPaper(p.x-x),dy:roundPaper(p.y-y)
  }))
  nearby.sort((a,b)=>Math.hypot(a.dx,a.dy)-Math.hypot(b.dx,b.dy)||a.handle-b.handle)
  return {x:roundPaper(x),y:roundPaper(y),nearby:nearby.slice(0,40)}
}

function countUses(s,e){
  s.uses??=new Map()
  s.lastUse??=new Map()
  const use=n=>{
    s.uses.set(n,(s.uses.get(n)||0)+1)
    s.lastUse.set(n,s.entries.length)
  }
  if(e.options.kind==='handle' && !e.options.failed)use(e.options.level)
  if(!['user','reply','preview'].includes(e.options.kind))return
  // Exclude the generated heading (which names the entry itself), code
  // samples and buttons. Count once at commit, never on redraw or resize.
  for(const r of e.rows.slice(1)){
    if(r.style.literal || r.style.code || r.action)continue
    for(const m of r.str.matchAll(handlePattern))use(Number(m[1]))
  }
}
function setPin(s,n,on){
  s.reading=null
  s.pins??=new Map()
  if(!on){
    if(!s.pins.delete(n))return false
    rememberChange(s,{kind:'unpin',handle:n})
    return true
  }
  if(s.pins.has(n))return true
  const p=handlePositions(s).get(n)
  if(!p?.entry)return false
  if(s.entries.some(e=>e.flight))finishFlight(s)
  s.pins.set(n,p)
  rememberChange(s,{kind:'pin',handle:n})
  p.entry.motion=null
  return true
}
function pinned(s,e){
  for(const p of s.pins?.values()||[])if(p.entry===e)return true
  return false
}
function massByEntry(s,positions){
  const masses=new Map()
  for(const [n,p] of positions){
    if(p.entry)masses.set(p.entry,(masses.get(p.entry)||0)+(s.uses?.get(n)||0))
  }
  for(const p of s.pins?.values()||[])masses.set(p.entry,Infinity)
  return masses
}

const axes=[[0,1],[0,-1],[1,0],[-1,0]]
const heading={x:0,span:110,top:-54,end:0}
function intersects(a,b){
  return a.x<b.x+b.span+16 && a.x+a.span+16>b.x && a.top<b.end-.001 && a.end>b.top+.001
}
function boxAt(e,x,top){
  return {entry:e,x,top,span:e.span,end:top+(e.end-e.top)}
}
function direction(x,y){
  return Math.abs(x)>Math.abs(y)?[Math.sign(x),0]:[0,Math.sign(y)||1]
}
// The two facing edges define a slot. A heavier endpoint holds its edge;
// equal endpoints share the displacement. Pins remain absolute constraints.
function between(a,b,e,mass){
  const horizontal=Math.abs(a.x-b.x)>Math.abs(a.top-b.top)
  const start=o=>horizontal?o.x:o.top
  const end=o=>horizontal?o.x+o.span:o.end
  if(start(a)>start(b))[a,b]=[b,a]
  const size=horizontal?e.span+32:e.end-e.top
  const gap=start(b)-end(a)
  const t=gap>=size || mass(a)===mass(b) ? 0.5 : mass(a)>mass(b) ? 0 : 1
  const slot=end(a)+(gap-size)*t
  const x=horizontal?slot+16:(a.x+b.x)/2
  const y=horizontal?(a.top+b.top)/2:slot
  const axis=horizontal?[1,0]:[0,1]
  return {x,y,between:true,pressure:new Map([[a,axis.map(v=>-v)],[b,axis]])}
}
function targetFor(e,positions,mass){
  if(!e.parent)return {x:e.anchor.x,y:e.anchor.y}
  const p=e.options.placement
  const lookup=key=>/^\$[1-9]\d*$/.test(key)?positions.get(Number(key.slice(1))):null
  if(p?.between?.length===2){
    // $1 has a label origin for offsets, but a fixed box for collisions.
    const [a,b]=p.between.map(key=>key==='$1'?heading:lookup(key)?.entry)
    if(a && b && a!==b)return between(a,b,e,mass)
  }
  if(p && Number.isFinite(p.x) && Number.isFinite(p.y)){
    const ref=lookup(p.relative_to||'$'+e.parent.handle)
    if(ref){
      const axis=direction(p.x,p.y)
      return {x:ref.x+p.x,y:ref.y+p.y,axis,pressure:new Map([[ref.entry,axis.map(v=>-v)]])}
    }
  }
  return {x:e.parent.x,y:e.parent.end,axis:axes[0]}
}

// Each sweep crosses a blocking edge at most once, even in a dense stack.
function sweep(box,blocks,[dx,dy]){
  const p={...box},height=box.end-box.top
  const edge=dx ? (dx<0?b=>b.x:b=>b.x+b.span) : (dy<0?b=>b.top:b=>b.end)
  for(const b of blocks.slice().sort((a,b)=>(dx||dy)*(edge(a)-edge(b)))){
    if(!intersects(p,b))continue
    if(dx)p.x=dx<0?b.x-p.span-16:b.x+b.span+16
    else {p.top=dy<0?b.top-height:b.end;p.end=p.top+height}
  }
  return p
}
function distance(a,b){return Math.hypot(a.x-b.x,a.top-b.top)}
function escapeBox(box,blocks,axis,allowed,strict=false,partner){
  if(!blocks.some(b=>intersects(box,b)))return box
  const preferred=axis && sweep(box,blocks,axis)
  if(strict && preferred && allowed(preferred))return preferred
  // A weak spring favors preserving the spacing within an exchange.
  // It only influences an entry already displaced by contact.
  const score=p=>distance(p,box)+(partner ? 0.25*Math.hypot(
    p.x-box.x-(partner.x-partner.entry.x),
    p.top-box.top-(partner.top-partner.entry.top)) : 0)
  const closest=axes.map(d=>sweep(box,blocks,d)).filter(allowed)
    .sort((a,b)=>score(a)-score(b))[0]
  if(preferred && allowed(preferred) && (!closest || distance(preferred,box)<=distance(closest,box)*1.6+32))
    return preferred
  return closest
}

// Resolve once per emission in priority order. Positioned blocks only push
// lower priority blocks, so a chain cannot bounce back into its source.
function settle(s,e,previous){
  const positions=handlePositions(s,previous)
  const masses=massByEntry(s,positions)
  const mass=item=>item===heading?Infinity:masses.get(item)||0
  const allowed=p=>ownerAt(s.x+p.x*s.factor,s.y+p.top*s.factor,s)===s
  let target=targetFor(e,positions,mass)
  if(e.parent && !allowed({x:target.x,top:target.y}))
    target={x:e.parent.x,y:e.parent.end,axis:axes[0]}
  const incoming=boxAt(e,target.x,target.y)
  const others=previous.map(item=>boxAt(item,item.x,item.top))
  if(allowed(incoming) && !intersects(incoming,heading) && !others.some(b=>intersects(incoming,b)))
    return new Map([[e,incoming]])
  // Default replies open a row immediately below the request. Keep the
  // entire stack in column order, regardless of reference counts.
  if(e.options.kind==='reply' && e.parent && !e.options.placement){
    const fixed=[heading,...others.filter(b=>pinned(s,b.entry) || b.entry===e.parent)]
    const moves=new Map()
    const blocks=[...fixed]
    for(const box of [incoming,...others.filter(b=>!fixed.includes(b)).sort((a,b)=>a.top-b.top)]){
      const pos=sweep(box,blocks,axes[0])
      if(!allowed(pos))break
      blocks.push(pos)
      if(box===incoming || pos.top!==box.top)moves.set(box.entry,pos)
    }
    if(blocks.length===others.length+2)return moves
  }
  // A named gap is an explicit request to separate its endpoints. Reserve
  // the gap before resolving secondary collisions, even when both handles
  // have been cited. Fixed endpoints never take part in the split.
  if(target.between){
    for(const box of others){
      const axis=target.pressure.get(box.entry)
      if(!axis || mass(box.entry)===Infinity || !intersects(box,incoming))continue
      const pos=sweep(box,[incoming],axis)
      if(allowed(pos))Object.assign(box,pos,{push:axis})
    }
  }
  const ordered=[incoming,...others].sort((a,b)=>
    mass(b.entry)-mass(a.entry) || Number(b===incoming)-Number(a===incoming) ||
    (target.between && Number(target.pressure.has(b.entry))-Number(target.pressure.has(a.entry))) ||
    distance(a,incoming)-distance(b,incoming))
  // Keep the attempted position for the animator, even if only the
  // newcomer moves. A resolved position is still the sole logical origin.
  function result(moves){
    const dest=moves.get(e)
    if(e.options.placement && distance(dest,incoming)>.01){
      const blocker=others.find(b=>target.pressure?.has(b.entry) && intersects(b,incoming))
        || others.find(b=>intersects(b,incoming))
      if(blocker || intersects(incoming,heading))
        dest.rejection={x:incoming.x,top:incoming.top,blocker:blocker?.entry,
          fixed:!blocker || mass(blocker.entry)===Infinity}
    }
    return moves
  }
  const blocks=[heading],moves=new Map()
  for(const box of ordered){
    const item=box.entry
    let pos=box
    if(mass(item)!==Infinity){
      const hit=blocks.find(b=>intersects(b,box))
      if(hit){
        const explicit=target.pressure?.get(item)
        const axis=box===incoming?target.axis:explicit||hit.push
        // Keep the requested relationship unless a third obstacle would
        // force the reference past another row or column.
        const direct=explicit && sweep(box,[incoming],explicit)
        const strict=box===incoming?!!e.options.placement:
          direct && (target.between || !blocks.some(b=>intersects(direct,b)))
        const partner=blocks.find(b=>b.entry && b.entry!==e &&
          (b.entry===item.parent || b.entry.parent===item))
        pos=escapeBox(box,blocks,axis,allowed,strict,partner)
        if(!pos){
          // No legal path through the dividers. Leave the sheet untouched
          // and place only the newcomer in a free gap.
          const fixed=[heading,...previous]
          const fallback=escapeBox(incoming,fixed,null,allowed)||sweep(incoming,fixed,axes[0])
          return result(new Map([[e,fallback]]))
        }
        pos.push=direction(pos.x-box.x,pos.top-box.top)
      }
    }
    if(box===incoming)pos.push=target.axis
    blocks.push(pos)
    if(box===incoming || pos.x!==item.x || pos.top!==item.top)moves.set(item,pos)
  }
  return result(moves)
}

// Store values, never entry references. A later collision must not rewrite
// an earlier landing. Group all the shifts caused by one action together.
const paperPoint=p=>({x:roundPaper(p.x),y:roundPaper(p.top)})
function rememberChange(s,change){
  s.recent??=[]
  s.recent.push(change)
  if(s.recent.length>5)s.recent.shift()
}
function recordShift(change,e,from,to){
  if(!e.handle)return
  const a=paperPoint(from),b=paperPoint(to)
  if(a.x===b.x && a.y===b.y)return
  change.moved??=[]
  if(change.moved.length<5)change.moved.push({handle:e.handle,from:a,to:b})
  else change.more=(change.more||0)+1
}
function rememberPlacement(s,e,moves){
  const dest=moves.get(e)
  const change={kind:'layout'}
  if(e.handle){
    Object.assign(change,{kind:e.options.kind,handle:e.handle,at:paperPoint(dest)})
    if(e.parent?.handle)change.parent=e.parent.handle
    if(dest.rejection){
      change.attempt=paperPoint(dest.rejection)
      change.blocker=dest.rejection.blocker?.handle||0
      change.fixed=dest.rejection.fixed
    }
  }else if(e.options.kind==='handle' && !e.options.failed && e.options.level>0){
    Object.assign(change,{kind:'inspect',handle:e.options.level,at:paperPoint(dest)})
  }
  for(const [other,pos] of moves)if(other!==e)recordShift(change,other,other,pos)
  if(change.handle || change.moved)rememberChange(s,change)
}
function finishResize(d){
  if(!d?.beforeResize)return
  const change={kind:'resize'}
  for(const [e,before] of d.beforeResize)recordShift(change,e,before,e)
  if(change.moved)rememberChange(d.target.s,change)
}
