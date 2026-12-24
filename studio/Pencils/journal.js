// Only the opt-in WebKit bridge supplies this handler. Keep the confirmed
// projection separate from gestures still waiting for a reply.
const journal=window.webkit?.messageHandlers?.first
const pendingInk=[]
let inkFrame, inkFailed=false
function inkNotice(text){
  document.querySelector('#ink-status').textContent=text
}
function undoMark(){
  if(!journal){marks.pop();return}
  if(!marks.length || inkFailed || drag?.mark)return
  requestInk({op:'undo',target:marks.pop().id})
}
async function requestInk(request){
  if(request.op!=='load'){
    request.id=crypto.randomUUID()
    if(request.mark)request.mark.id=request.id
    pendingInk.push(request)
  }
  inkNotice(request.op==='load'?'Opening ink…':'Saving ink…')
  try{
    // Keep JS doubles as JSON all the way through Swift. The serial bridge
    // binds undo to the prefix after all preceding writes.
    const {mark}=request
    const raw=await journal.postMessage(JSON.stringify({...request,
      mark:mark && {color:mark.color,size:mark.size,points:mark.points}}))
    const result=JSON.parse(raw)
    if(request.op!=='load' && pendingInk.shift()!==request)throw Error('Out of order')
    inkFrame=result.seq
    marks=result.marks
    for(const job of pendingInk){
      if(job.mark)marks.push(job.mark)
      else marks=marks.filter(m=>m.id!==job.target)
    }
    if(drag?.mark)marks.push(drag.mark)
    if(result.status!=='ok')throw Error(result.status)
    if(request.op==='load' && marks.length)openPaper()
    if(!pendingInk.length && !inkFailed)inkNotice('')
  }catch(error){
    inkFailed=true
    inkNotice('Ink unavailable. Reopen to check saved strokes. '+error.message)
  }
  refresh()
}
if(journal)requestInk({op:'load'})
