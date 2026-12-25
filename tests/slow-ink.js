'use strict'
// The page's rules once more, slow and obvious: nothing is kept but the history, and
// everything is worked out from all of it each time. `history` is [{event, id, before}],
// `id` being the request id that was given to what the event made, if it made something, and
// `before` what this said just before the event.
//
// `reading` picks between ways to read STUDIO.md:
//   undoFromFile: 'takes' an undo from the file takes its mark away before its answer
//                 'waits' it does nothing before its answer
const ours={undoFromFile:'takes'}

function slow(history,reading=ours){
  const lines=history.map(h=>h.event.line).filter(Boolean)
  const greeting=lines.find(l=>l.log)

  // The views that were applied, in order.
  const applied=[]
  const upTo=views=>{
    const last=views.at(-1), full=views.findLastIndex(v=>v.base===null), since=views.slice(full)
    if(!last)return null
    const handles=Object.assign({},...since.map(v=>v.handles)), places={}
    for(const v of since)for(const [p,h,rank] of v.places)places[p]={h,rank}
    for(const p in places)if(places[p].h===null)delete places[p]
    return {delivery:last.view,session:last.session,state:last.state,handles,places,mine:since.flatMap(v=>v.mine)}
  }
  const needs=(name,handles)=>[name,...(handles[name]?.value.of?handles[name].parts.flatMap(p=>needs(p,handles)):[])]
  for(const v of lines){
    if(!v.view || v.session!==greeting.session || v.core!=='canvas')continue
    const now=upTo(applied)
    if(now && v.view<=now.delivery)continue
    if(v.base!==null && v.base!==now?.delivery)continue
    const handles={...(v.base===null?{}:now.handles),...v.handles}
    if(v.places.some(([,h])=>h!==null && needs(h,handles).some(n=>!handles[n])))continue
    applied.push(v)
  }
  const installed=upTo(applied)

  // The requests, and what is known of each.
  const final=id=>lines.find(l=>l.id===id && !l.view && l.error!=='busy')
  const good=a=>a && !a.error && !a.failed && !a.done?.lost && !a.done?.refused
  const requests=[]
  let pen=null, ended=false
  history.forEach(({event,id,before})=>{
    if(event.recover)for(const e of event.recover)requests.push({
      id:e.request.id,recovered:true,mark:e.request.made?.value.points && e.request.made.value,
      undoes:e.undoes,undo:e.request.made?.value.undo})
    if(event.down && !pen && !ended && before.installed)
      pen={points:[event.down,[event.down[0]+.1,event.down[1]]],...event.brush}
    if(event.move)pen?.points.push(event.move)
    if(event.cancel)pen=null
    if(event.up || event.quit){
      if(pen && id)requests.push({id,mark:pen})
      pen=null
    }
    if(event.quit)ended=true
    if(event.undo && id){
      const about=before.own.at(-1)
      requests.push({id,undoes:about.id,undo:about.act})
    }
  })
  const unknown=a=>a?.unresolved!==undefined
  const aside=r=>unknown(final(r.id)) || r.undoes && unknown(final(r.undoes))
  const dropped=r=>r.undoes && final(r.undoes) && !unknown(final(r.undoes)) && !good(final(r.undoes))
  const pending=requests.filter(r=>{
    const a=final(r.id)
    if(aside(r) || dropped(r))return false
    return !a || a.state && !installed?.mine.includes(a.act)
  })

  // The paper.
  const inside=name=>{
    const {value,parts}=installed.handles[name]
    return value.points?[value]:value.of?parts.flatMap(inside):[]
  }
  const undos=pending.filter(r=>(r.undoes || r.undo) && (!final(r.id) || good(final(r.id))) &&
    (reading.undoFromFile==='takes' || !r.recovered || final(r.id)))
  const undone=({id,act})=>undos.some(u=>u.undoes && u.undoes===id || act && (u.undo===act ||
    u.undoes && final(u.undoes)?.act===act))
  const items=[]
  if(installed)for(const [p,{h}] of Object.entries(installed.places).sort(([,a],[,b])=>a.rank-b.rank)){
    const n=+p.slice(1)
    items.push({act:installed.mine.includes(n)?n:undefined,marks:inside(h)})
  }
  for(const r of pending)
    if(r.mark && (!final(r.id) && !r.recovered || good(final(r.id))))
      items.push({id:r.id,act:final(r.id)?.act,own:true,marks:[r.mark]})
  const paper=items.filter(item=>item.marks.length && !undone(item))
  return {
    installed,pending:pending.map(r=>r.id),
    own:paper.filter(item=>item.act || item.own),
    drawn:[...paper.flatMap(item=>item.marks),...pen?[pen]:[]].map(({points,color,size})=>({points,color,size})),
    saved:pending.every(r=>final(r.id)),
    aside:requests.filter(aside).length,
  }
}
module.exports={slow,ours}
