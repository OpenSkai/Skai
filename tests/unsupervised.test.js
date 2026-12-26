'use strict'
// node tests/unsupervised.test.js FOLDER, or PENCILS_BEFORE=FOLDER
// FOLDER has the Pencils files from before this work. The same random gestures go to their
// pencil.js and sessions.js and to the ones here, without a supervisor, and what is on the
// paper is compared after each. Appends to runs.jsonl.
require('../scripts/limit.js')(60)
const fs=require('fs'), path=require('path'), page=require('./page.js')
const here=path.join(__dirname,'../studio/Pencils')

const [before,now]=[process.argv[2]??process.env.PENCILS_BEFORE,here].map(folder=>page(folder))
let x=12345, differences=[], done=0
const random=n=>{x=(x*1103515245+12345)%2147483648;return Math.floor(x/65536)%n}
const steps=3000
for(let step=0;step<steps;step++){
  const at=`clientX:${100+random(700)},clientY:${100+random(500)},pointerId:1,button:0,altKey:${!random(12)},preventDefault(){}`
  const roll=random(20)
  const event=roll<4?`paper.onpointerdown({${at}})`:roll<12?`paper.onpointermove({${at}})`:roll<16?`paper.onpointerup({${at}})`:
    roll<17?'paper.onpointercancel({pointerId:1})':roll<18?'command("/undo")':roll<19?`command('/size ${2+random(12)}')`:'divide()'
  const [a,b]=[before,now].map(run=>{
    let error=null
    try{run(event)}catch(e){error=e.message}
    return run('JSON.stringify([marks,dividers.length,sessions.size,entries.map(e=>e.text),color,size,X,Y])')+error
  })
  done++
  if(a!==b){differences.push({step,event,before:a,now:b});break}
}
const marks=JSON.parse(now('JSON.stringify([marks.length,dividers.length,entries.length])'))
fs.appendFileSync(path.join(__dirname,'../runs.jsonl'),JSON.stringify({case:'unsupervised, random',function:'the page before and now',
  input:{seed:12345,steps},output:{done,differences,marks:marks[0],dividers:marks[1],entries:marks[2]},
  spec:'With the supervisor absent, Studio does anything else than before this work'})+'\n')
console.log(done,'steps,',differences.length,'differences,',marks,JSON.stringify(differences).slice(0,1500))
process.exit(differences.length?1:0)
