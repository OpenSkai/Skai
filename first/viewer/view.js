const $ = s => document.querySelector(s)
function add(parent, tag, text, action) {
  const el = document.createElement(tag)
  el.textContent = text
  if (action) el.onclick = action
  parent.append(el)
  return el
}
const components = [
  [0,'Studio · WebKit','Pointer samples, brush and transient preview. Renders acknowledged marks.','../../studio/Pencils/pencil.js'],
  [1,'Swift bridge → private pipes','Opt-in child process. Serializes commands and receives projections.','../../studio/Sources/Studio/PencilCanvas.swift'],
  [2,'Go host · actor/studio','Binds the actor and exposes only draw, undo and load.','../cmd/skai-first/main.go'],
  [3,'Supervisor · Do','Binds versions, supplies selected cells, checks ownership and revisions.','../loop.go'],
  [4,'Pure Go cores · mark/1 · char/1 · undo/1','One input → one proposal. No runtime access. Same process, trusted code.','../canvas/canvas.go'],
  [4,'Effect runtime','Default deny. Sync intent before calling an authorized adapter outside the lock. None installed in Studio.','../loop.go'],
  [4,'Publication → disk','Exclusive writer. Checksummed batches, sync before reply, unresolved intents survive.','../journal.go'],
  [4,'Store · live workspace','Apply recorded publications to current cells and retry index. Recovery uses the same path.','../store.go'],
  [3,'Immutable handles','JSON values and ordered parts used throughout.','../handle.go'],
  [0,'Viewer · separate browser','Reads saved bytes only. No connection to the running store.','log.js']
]
const branches = [$('#tree')]
const nodes = components.map(([level,label,body,path]) => {
  const a=add(branches[level],'a','')
  a.href=path
  a.target='_blank'
  a.className='node'
  add(a,'b',label)
  add(a,'span',body)
  branches[level+1]=add(branches[level],'div','')
  branches[level+1].className='branch'
  return a
})
function context(show) {
  $('#context').hidden=!show
  $('main').hidden=show
  $('#map').classList.toggle('current',show)
  $('#history').classList.toggle('current',!show)
}
$('#history').onclick=()=>context(false)
$('#map').onclick=()=>context(true)
context(false)
let journal, current, generation=0
const label = c=>String(c.fn.value)
function links(name, numbers) {
  const box=add($('#graph'),'div','')
  box.className='links'
  add(box,'small',name)
  for (const n of numbers) add(box,'button','#'+n+' '+label(journal.rows[n-1].c),()=>select(n))
  if (box.children.length===1) add(box,'small','—')
}
function inspect(parent,name,h,open=false) {
  if (!h) return
  const d=add(parent,'details','')
  d.open=open
  add(d,'summary',name+' · '+JSON.stringify(h.value).slice(0,68))
  add(d,'pre',JSON.stringify(h.value,null,2))
  h.parts?.forEach((part,i)=>inspect(d,'Part '+(i+1),part))
}
function select(n) {
  const {rows,forward}=journal
  const {c,batch,line,key,raw}=rows[n-1]
  current=n
  $('#list .selected')?.classList.remove('selected')
  const item=$('#r'+n)
  if(item) {
    item.classList.add('selected')
    $('#list').scrollTop=item.offsetTop-$('#list').offsetTop-80
  }
  $('#position').textContent='#'+n+' of '+rows.length+' · batch '+batch.seq+' · '+batch.reply.Status
  $('#back').disabled=n===1
  $('#next').disabled=n===rows.length
  $('#title').textContent=label(c)
  $('#raw').textContent=line
  $('#graph').replaceChildren()
  links('Incoming →',parents(c))
  add($('#graph'),'code','#'+n+'  '+label(c)+' (input) → '+(c.output?'output':'no recorded output here'))
  links('→ Outgoing',forward.get(n)||[])
  if(key) links('Same function & input',rows.filter(r=>r.c.n!==n && r.key===key).map(r=>r.c.n))
  if(raw?.output) {
    const value=JSON.stringify(raw.output)
    const matches=rows.filter(r=>r.c.n!==n && JSON.stringify(r.raw.output)===value)
    if(matches.length) links('Equal output · comparison only',matches.map(r=>r.c.n))
  }
  const values=$('#values')
  values.replaceChildren()
  inspect(values,'Function',c.fn)
  inspect(values,'Input',raw?.input || c.input,true)
  if(c.output) inspect(values,'Output',raw?.output || c.output,true)
  else add(values,'p',rows.some(r=>r.c.of===n)?'See linked completion.':'Unresolved in this log.').className='bad'
  const frame=batch.request.Frame
  if(frame>0 && frame<batch.seq){
    const d=add(values,'details','')
    add(d,'summary','Frame · recorded prefix through batch '+frame)
    d.ontoggle=()=>{
      if(d.open && !d.querySelector('pre')) add(d,'pre',journal.batches.slice(0,frame).map(b=>b.line).join('\n'))
    }
  }
  nodes.forEach(a=>a.classList.remove('selected'))
  const f=label(c)
  const i=f==='publish'?6:f==='actor/studio'?2:f.startsWith('effect/')?5:
    ['core/mark/1','core/char/1','core/undo/1'].includes(f)?4:3
  nodes[i].classList.add('selected')
}
function list(){
  const filter=$('#filter').value.toLowerCase()
  $('#list').replaceChildren()
  for(const {c,batch} of journal.rows){
    const status=batch.reply.Status
    if(![label(c),status,batch.request.ID].join(' ').toLowerCase().includes(filter)) continue
    const el=add($('#list'),'button','#'+c.n+'  '+label(c),()=>select(c.n))
    el.id='r'+c.n
    el.classList.toggle('selected',c.n===current)
    add(el,'br','')
    add(el,'small','Batch '+batch.seq+' · '+status+(c.output?'':' · intent')).className=status==='ok'?'':'bad'
  }
}
$('#filter').oninput=list
$('#back').onclick=()=>select(current-1)
$('#next').onclick=()=>select(current+1)
$('#source').onclick=()=>context(true)
async function load(input,name) {
  const id=++generation
  let log
  try { log=await readLog(await input) }
  catch(error) { log={rows:[],batches:[],warning:String(error)} }
  if(id!==generation)return
  journal=log
  current=0
  $('#filter').value=''
  $('#warning').hidden=!log.warning
  $('#warning').textContent=log.warning
  $('#summary').textContent=(name ? name+' · ' : '')+log.batches.length+' batches · '+log.rows.length+' occurrences'
  list()
  $('article').hidden=!log.rows.length
  nodes.forEach(a=>a.classList.remove('selected'))
  if(log.rows.length)select(1)
  else for(const selector of ['#graph','#values','#raw','#title','#position']) $(selector).replaceChildren()
}
const cases=$('#cases')
cases.onchange=()=>load(fetch('../logs/'+encodeURIComponent(cases.value)).then(r=>r.text()))
$('#file').onchange=e=>{
  const file=e.target.files[0]
  if(file){cases.selectedIndex=-1; load(file.text(),file.name); e.target.value=''}
}
if(location.protocol==='file:'){
  cases.hidden=true
  $('#summary').textContent='Choose a .jsonl file from first/logs'
} else fetch('../logs/').then(r=>r.text()).then(text=>{
  const dir=new DOMParser().parseFromString(text,'text/html')
  for(const a of dir.links) if(a.textContent.endsWith('.jsonl')) cases.add(new Option(a.textContent,a.textContent))
  if(cases.length && !generation) {
    if([...cases.options].some(o=>o.value==='origins.jsonl')) cases.value='origins.jsonl'
    cases.onchange()
  }
})
