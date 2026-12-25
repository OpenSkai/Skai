'use strict'
// All rules about the marks on the page: ../../STUDIO.md, "What the page holds" and
// "The part that can be checked alone". It touches no window and no clock. Everything
// that happens goes into on(), and everything that has to be done comes out of it.
//
// A request, once made, is `{entry, sent, answered, failed, act, state}`.
// `entry` is what the recovery file has for it: `{"request"}`, or `{"undoes","request"}`
// while it is an undo that waits for the number of what it undoes.
function Ink({id}){
  const core='canvas', longest=4*1024*1024, most=32
  let who=null          // the greeting: session, actor, log
  let installed=null    // the last view applied
  let pending=[]        // requests that `installed` does not show yet, in the order they were made
  let live=null         // the mark being drawn, and the scene from when it began
  let looking=null      // the full look that was asked for and has not come
  let ended=false       // no more gestures
  let aside=0           // requests that were put aside
  let effects=[], painted=false

  const send=line=>effects.push({send:line})
  const keep=r=>effects.push({keep:r.entry})
  const drop=r=>effects.push({drop:r.entry.request.id})
  const tell=text=>effects.push({tell:text})
  const byID=name=>pending.find(r=>r.entry.request.id===name)
  const words=why=>typeof why==='string' ? why : JSON.stringify(why)

  // What a request is about.
  const markOf=r=>r.entry.request.made?.value?.points && r.entry.request.made.value
  const isUndo=r=>r.entry.undoes!==undefined || r.entry.request.made?.value?.undo!==undefined
  const nameOf=r=>(isUndo(r)?'An undo':'A stroke')+(r.recovered?' from last time':'')

  function look(){
    if(looking)return
    looking=id()
    send({id:looking,op:'look',session:who.session,core,follow:true})
  }

  // A combined thing is drawn as the marks in it. A lost act has none.
  function marksIn(handles,name){
    const {value,parts}=handles.get(name)
    if(value?.points)return [{points:value.points,color:value.color,size:value.size}]
    return value?.of ? parts.flatMap(part=>marksIn(handles,part)) : []
  }
  function hasAll(view,old,name){
    const handle=view.handles[name]??old?.handles.get(name)
    return !!handle && (!handle.value?.of || handle.parts.every(part=>hasAll(view,old,part)))
  }
  function apply(view){
    if(view.id!==undefined && view.id===looking)looking=null
    if(view.session!==who?.session || view.core!==core)return
    if(installed && view.view<=installed.delivery)return
    const full=(view.base??null)===null
    const old=full?null:installed
    if(!full && view.base!==installed?.delivery ||
       !view.places.every(([,name])=>name===null || hasAll(view,old,name))){look();return}
    const places=new Map(old?.places), handles=new Map(old?.handles), mine=new Set(old?.mine)
    for(const name in view.handles)handles.set(name,view.handles[name])
    for(const [place,name,rank] of view.places)
      if(name===null)places.delete(place)
      else places.set(place,{name,rank})
    for(const n of view.mine)mine.add(n)
    const items=[...places].sort(([,a],[,b])=>a.rank-b.rank).map(([place,{name}])=>{
      const n=/^#\d+$/.test(place) ? +place.slice(1) : null
      return {act:mine.has(n)?n:null,marks:marksIn(handles,name)}
    }).filter(item=>item.marks.length)
    installed={session:view.session,delivery:view.view,state:view.state,places,handles,mine,items}
    painted=true
    send({op:'installed',session:view.session,view:view.view})
    settle()
    advance()
  }

  // Finished: it has an answer, and if that made a state, `installed` has its act.
  function settle(){
    pending=pending.filter(r=>!r.answered || r.state!==null && !installed.mine.has(r.act))
  }
  // Requests go in the order they were made. What was made after an undo that waits,
  // waits behind it.
  function advance(){
    if(!installed)return
    let flying=pending.filter(r=>r.sent && !r.answered).length
    for(const r of pending){
      if(r.sent)continue
      if(r.entry.undoes!==undefined || flying===most)break
      flying++
      r.sent=true
      send(r.entry.request)
    }
  }
  function make(entry){
    const r={entry}
    pending.push(r)
    keep(r)
    painted=true
    advance()
  }

  function answer(line){
    if(line.id===null){tell('Something that was sent was not understood. '+words(line.error));return}
    if(line.id===looking && line.error!==undefined){
      looking=null
      if(line.error==='busy')look()
      else tell('The paper cannot be shown. '+words(line.error))
      return
    }
    const r=byID(line.id)
    if(!r?.sent || r.answered)return
    if(line.error==='busy'){send(r.entry.request);return}
    painted=true
    if(line.unresolved!==undefined){
      // Put aside, with the undos that wait for it. Without a drop, Studio keeps them.
      tell(nameOf(r)+' has no known outcome yet. It is kept, and asked for again at the next start.')
      const left=pending.filter(u=>u!==r && u.entry.undoes!==line.id)
      aside+=pending.length-left.length
      pending=left
      advance()
      return
    }
    const why=line.error??line.failed??line.done?.lost??line.done?.refused
    Object.assign(r,{answered:true,act:line.act,state:line.state??null,failed:why!==undefined})
    drop(r)
    if(r.failed)tell(nameOf(r)+' was not saved. '+words(why))
    for(const u of pending.filter(u=>u.entry.undoes===line.id)){
      if(r.failed)giveUp(u)
      else{
        u.entry={request:{...u.entry.request,made:{value:{undo:r.act}}}}
        keep(u)
      }
    }
    settle()
    advance()
  }
  function giveUp(undo){
    tell(nameOf(undo)+' was dropped, since what it was about was not saved.')
    drop(undo)
    pending=pending.filter(r=>r!==undo)
  }

  // Everything on the paper but the live mark, in order: `{act, marks}` from `installed`,
  // then `{request, marks}` from `pending`, less what undos in `pending` take away.
  function paper(){
    if(!installed)return []
    const undos=pending.filter(r=>isUndo(r) && !r.failed).map(r=>r.entry)
    const acts=new Set(undos.filter(u=>!u.undoes).map(u=>u.request.made.value.undo))
    const requests=new Set(undos.filter(u=>u.undoes).map(u=>u.undoes))
    const waiting=pending.filter(r=>markOf(r) && !r.failed && (r.answered || !r.recovered))
    return [
      ...installed.items.filter(item=>!acts.has(item.act)),
      ...waiting.filter(r=>!requests.has(r.entry.request.id) && !acts.has(r.act))
        .map(r=>({request:r,marks:[markOf(r)]})),
    ]
  }
  // What an undo would be about: the last thing on the paper that is this actor's.
  const lastOwn=()=>paper().findLast(item=>item.request || item.act!==null)

  // What an act says it was looking at. Everything in it is a copy.
  function sight({view,brush}){
    return {
      session:installed.session,delivery:installed.delivery,
      scene:{value:{scene:{view:{...view},brush:{...brush}},pending:pending.map(r=>r.entry.request.id)},
        parts:[installed.state]},
    }
  }
  const act=({session,delivery,scene})=>({id:id(),op:'act',session,delivery,core,by:who.actor,scene})

  function down({down:[x,y],view,brush}){
    if(ended || live || !installed)return
    live={mark:{points:[[x,y],[x+.1,y]],color:brush.color,size:brush.size},seen:sight({view,brush})}
    painted=true
  }
  function up(){
    if(!live)return
    const {mark,seen}=live
    live=null
    painted=true
    const request={...act(seen),made:{value:mark}}
    // The newline counts too.
    if(new TextEncoder().encode(JSON.stringify(request)).length+1>longest)
      tell('This stroke is too long to be saved, so it was taken off the paper.')
    else make({request})
  }
  function undo(event){
    if(ended || !installed)return
    const about=lastOwn()
    if(!about)return
    const request=act(sight(event)), n=about.request ? about.request.act : about.act
    if(n===undefined)make({undoes:about.request.entry.request.id,request})
    else make({request:{...request,made:{value:{undo:n}}}})
  }
  function recover(entries){
    for(const entry of entries){
      const r={entry,recovered:true}
      keep(r)
      if(entry.undoes!==undefined && !byID(entry.undoes))giveUp(r)
      else pending.push(r)
    }
    advance()
  }
  function hear(line){
    if(line.ping!==undefined)send({op:'pong',ping:line.ping})
    else if(line.view!==undefined)apply(line)
    else if(line.log!==undefined){
      who={session:line.session,actor:line.actor}
      look()
    }else if(line.id!==undefined)answer(line)
  }

  return {
    on(event){
      effects=[]
      painted=false
      if(event.line)hear(event.line)
      else if(event.recover)recover(event.recover)
      else if(event.down)down(event)
      else if(event.move){
        if(live){live.mark.points.push(event.move.slice());painted=true}
      }else if(event.up)up()
      else if(event.cancel){
        if(live){live=null;painted=true}
      }else if(event.undo)undo(event)
      else if(event.quit){up();ended=true}
      if(painted)effects.push({paint:true})
      return effects
    },
    drawn(){
      const marks=paper().flatMap(item=>item.marks)
      if(live)marks.push({...live.mark,points:live.mark.points.slice()})
      return marks
    },
    saved:()=>pending.every(r=>r.answered),
    aside:()=>aside,
    // The mark that an undo would take away. The page extends it into a divider.
    last:()=>lastOwn()?.marks.at(-1),
  }
}
if(typeof module==='object')module.exports=Ink
