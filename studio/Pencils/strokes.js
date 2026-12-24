'use strict'
// Freehand marks when the Skai3 switch is on. The canvas core holds them. This page
// shows what it was last told, then what it sent and has no answer for, then the
// mark being drawn. Off, `skai3` is undefined and marks live in the page as before.
const skai3 = window.skai3 && {
  frame:null,       // the last state this page was shown
  acts:new Map(),   // without an answer, by request id
  looks:new Map(),
  live:null,        // the mark being drawn
}
function requestID(){
  return Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('')
}
function toSkai(request){
  window.webkit.messageHandlers.studio.postMessage({action:'skai3',line:JSON.stringify(request)})
}
function look(then){
  const id=requestID()
  skai3.looks.set(id,shown=>{showCanvas(shown);then?.()})
  toSkai({id,op:'look',by:'human',core:'canvas'})
}
function sendAct(a){
  a.frame??=skai3.frame
  if(a.frame)toSkai({id:a.id,op:'act',by:'human',core:'canvas',frame:a.frame,made:{value:a.value}})
}
// An act keeps its id until it is answered, so sending it again cannot draw it twice.
function act(value,mark){
  return new Promise(answered=>{
    const a={id:requestID(),value,mark,answered}
    skai3.acts.set(a.id,a)
    sendAct(a)
  })
}
// The helper is up, for the first time or again. What was sent is either in the log,
// and answered from there, or new.
function skaiOpened(){
  skai3.looks.clear()
  look(()=>skai3.acts.forEach(sendAct))
}
function fromSkai(line){
  const answer=JSON.parse(line), {id,error}=answer
  const shown=skai3.looks.get(id), a=skai3.acts.get(id)
  if(shown){
    skai3.looks.delete(id)
    if(error)strokeTrouble(error)
    else shown(answer)
  }else if(a && error && !a.again){
    // Another frame may do, if this one is not in the log. Look and send once more.
    a.again=true
    a.frame=null
    look(()=>sendAct(a))
  }else if(a){
    skai3.acts.delete(id)
    if(answer.frame)skai3.frame=answer.frame
    a.answered(answer)
  }
}
// A combined thing is drawn as the marks in it. A lost act has none.
function marksIn(handle,handles){
  const {value,parts}=handles[handle]
  if(value?.points)return [value]
  return value?.of ? parts.flatMap(part=>marksIn(part,handles)) : []
}
// Place #17 holds what act 17 put there, so its name says what to undo.
function showCanvas({state,places,mine,handles}){
  skai3.frame=state
  const sent=[...skai3.acts.values()].flatMap(a=>a.mark && !a.mark.dropped ? [a.mark] : [])
  const held=places.flatMap(([place,handle])=>marksIn(handle,handles).map(({points,color,size})=>({points,color,size,act:mine.find(n=>'#'+n===place)})))
  marks=[...held,...sent,...skai3.live?[skai3.live]:[]]
  refresh()
}
function strokeTrouble(why){add('Pencil','This drawing is not saved. '+why,red)}
const problem=({error,failed,done})=>error||failed||done?.lost||done?.refused||'Its outcome is not known.'

function beginMark(mark){
  marks.push(mark)
  if(skai3)skai3.live=mark
}
// Pen up. The mark stays on the paper while it is being saved.
function finishMark(){
  const mark=skai3?.live
  if(!mark)return
  skai3.live=null
  const {points,color,size}=mark
  mark.saved=act({points,color,size},mark).then(answer=>{
    if(answer.done?.landed){mark.act=answer.act;return}
    marks=marks.filter(m=>m!==mark)
    strokeTrouble(problem(answer))
    refresh()
  })
}
function cancelMark(){
  if(!skai3?.live)return
  marks=marks.filter(m=>m!==skai3.live)
  skai3.live=null
  refresh()
}
// Undo, and a line that becomes a divider.
async function dropMark(){
  const mark=marks.pop()
  if(!skai3 || !mark)return
  mark.dropped=true
  await mark.saved
  if(!mark.act)return
  const answer=await act({undo:mark.act})
  if(answer.done?.undone===undefined)strokeTrouble(problem(answer))
  look()
}
