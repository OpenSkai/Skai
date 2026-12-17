// Reading priority is independent of collision mass. A mention restarts the
// age clock, with diminishing returns for repeated references.
function readingAge(age,references){
  return Math.max(0,age-6*Math.log2(1+references))
}
function inkLevels(notes,budget){
  const levels=new Map()
  let used=0
  for(const n of notes.sort((a,b)=>a.rank-b.rank)){
    // Soften the boundary over a quarter of the budget. Count only the
    // fraction of this entry visible inside the paper viewport.
    const pressure=clamp((used+n.chars/2-budget)/(.25*budget)+.5,0,1)
    const age=clamp((n.rank-8)/12,0,1)
    // Even when the newest notes alone fill the screen, give heavily
    // referenced writing some contrast over older, untouched writing.
    const crowding=pressure*clamp((n.rank+4)/12,0,1)
    const fade=budget===Infinity || n.protected?0:Math.max(age,crowding)
    levels.set(n.entry,1-.72*fade)
    used+=n.chars
  }
  return levels
}
function visibleLetters(e,left,top,unit){
  if(left>W || left+unit*e.inkWidth<0 || top+e.top*unit>paperBottom() || top+e.end*unit<0)return 0
  let chars=0
  for(const r of e.rows){
    const y=top+r.y*unit
    if(!r.str || y>paperBottom() || y+26*unit<0)continue
    const x=left+r.x*unit,w=r.inkWidth*unit
    if(w>0)chars+=r.str.length*Math.max(0,Math.min(W,x+w)-Math.max(0,x))/w
  }
  return chars
}
function readingSet(){
  const visible=[]
  for(const s of sessions.values()){
    if(!s.number)continue
    const unit=scale*s.factor,left=X+s.x*scale,top=Y+s.y*scale
    if(!s.reading){
      const positions=handlePositions(s)
      const mass=massByEntry(s,positions),last=new Map()
      for(const [handle,p] of positions){
        const index=s.lastUse?.get(handle)
        if(p.entry && index!==undefined)last.set(p.entry,Math.max(index,last.get(p.entry)??0))
      }
      s.reading=s.entries.map((entry,i)=>{
        const age=s.entries.length-1-Math.max(i,last.get(entry)??0)
        const keep=age<4 || pinned(s,entry)
        return {entry,protected:keep,rank:keep?-1:readingAge(age,mass.get(entry)||0)}
      })
    }
    for(const n of s.reading){
      const chars=visibleLetters(n.entry,left+n.entry.x*unit,top,unit)
      if(chars)visible.push({...n,chars})
    }
  }
  return inkLevels(visible,budgetValue())
}

const slider=document.querySelector('#budget')
const budgetValue=()=>slider.value===slider.max?Infinity:Number(slider.value)
function showBudget(){
  const amount=budgetValue()
  const text=amount===Infinity?'All':amount.toLocaleString()+' chars'
  document.querySelector('#amount').textContent=text
  slider.setAttribute('aria-valuetext',text)
}
slider.value=localStorage.inkBudget||'2000'
showBudget()
slider.oninput=()=>{
  localStorage.inkBudget=slider.value
  showBudget()
  refresh()
}
slider.onpointerup=()=>input.focus({preventScroll:true})
slider.onkeydown=e=>{
  if(e.key==='Escape'||e.key==='Enter'){e.preventDefault();input.focus()}
}

let hoveredInk=null
function revealInk(x,y){
  let next=null
  for(const [e,level] of levels){
    if(level===1)continue
    const s=e.sheet
    const [a,b]=screen(s,{x:e.x,y:e.top}),unit=scale*s.factor
    if(x>=a && x<a+e.span*unit && y>=b && y<b+(e.end-e.top)*unit)next=e
  }
  if(next!==hoveredInk){hoveredInk=next;refresh()}
}
let levels=new Map()
function inkOpacity(e){
  const level=e===hoveredInk || e===exchangeFocus || e===handleFocus?.entry?1:levels.get(e)??1
  if(level===1 && e.goal===undefined)return 1
  if(e.goal!==level){
    e.fadeFrom=e.opacity??1
    e.goal=level
    e.fadeStart=now
  }
  if(e.opacity===level)return level
  const duration=level>e.fadeFrom?130:420
  const t=matchMedia('(prefers-reduced-motion: reduce)').matches?1:clamp((now-e.fadeStart)/duration,0,1)
  if(t<1)dirty=true
  e.opacity=t===1?level:e.fadeFrom+(level-e.fadeFrom)*t*t*(3-2*t)
  return e.opacity
}
