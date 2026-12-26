'use strict'
// Freehand marks. Under a supervisor ink.js has the rules, and `marks` is what it says is
// drawn. Without one the marks live in this window only.
const studioInk=window.webkit?.messageHandlers?.ink
const inkRules=studioInk && Ink({
  id:()=>Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('')
})
const inkStatus=inkRules && document.body.appendChild(document.createElement('output'))
if(inkStatus){
  inkStatus.id='ink-status'
  inkStatus.style.cssText=
    "position:absolute;right:16px;bottom:10px;color:#354152;font:13px 'Chalkboard SE',sans-serif;pointer-events:none"
}

let inkSaved=true   // as Studio was told, which waits for it before it quits
function happened(event){
  const toStudio=[]
  for(const {send,keep,drop,tell,paint} of inkRules.on(event)){
    if(send)toStudio.push({send:JSON.stringify(send)})
    if(keep)toStudio.push({keep:keep.request.id,entry:JSON.stringify(keep)})
    if(drop)toStudio.push({drop})
    if(tell)tellPerson(tell)
    if(paint){marks=inkRules.drawn();refresh()}
  }
  if(inkSaved!==inkRules.saved()){
    inkSaved=!inkSaved
    toStudio.push({saved:inkSaved?'yes':'no'})
  }
  if(toStudio.length)studioInk.postMessage(toStudio)
  inkStatus.textContent=inkSays()
}
// "Saved" would be wrong for as long as this page is open once something was put aside.
function inkSays(){
  const aside=inkRules.aside(), says=[]
  if(!inkSaved)says.push('Saving…')
  if(aside)says.push(aside+(aside===1?' change was not saved and is':' changes were not saved and are')+' kept for the next start')
  return says.join(' ') || inkStatus.textContent && 'Saved'
}

// Studio calls these four.
function fromSupervisor(line){happened({line:JSON.parse(line)})}
function recoverInk(file){happened({recover:file ? JSON.parse(file).requests : []})}
function tellPerson(text){
  openPaper()
  add('Pencil',text,red)
}
function quitInk(){
  happened({quit:true})
  studioInk.postMessage([{ended:'yes'}])
}

const inkView=()=>({view:{x:X,y:Y,scale,width:W,height:H},brush:{color,size}})
function beginMark(x,y){
  if(inkRules)happened({down:[x,y],...inkView()})
  else marks.push({color,size,points:[[x,y],[x+.1,y]]})
}
function moveMark(x,y){
  if(inkRules)happened({move:[x,y]})
  else marks.at(-1)?.points.push([x,y])
}
function finishMark(){if(inkRules)happened({up:true})}
function cancelMark(){if(inkRules)happened({cancel:true})}
// The mark that dropMark takes away: an undo, or a line that becomes a divider.
function lastMark(){return inkRules ? inkRules.last() : marks.at(-1)}
function dropMark(){
  if(inkRules)happened({undo:true,...inkView()})
  else marks.pop()
}
