'use strict'
// Ends a test and everything it started when its time is over, and what it left behind when
// it has ended before that. This watches from a process of its own, so it also works if the
// test is stuck, was stopped, or was killed.
//   require('./limit.js')(seconds, folder)          for this process
//   node limit.js PID SECONDS [FOLDER] >/dev/null 2>&1 &     for a shell script, PID being $$
// Children are found by their parent. Programs that were started by macOS have another one,
// so all whose path begins with FOLDER belong to the test too.
const {spawn,spawnSync}=require('child_process')

const alive=pid=>{try{process.kill(pid,0);return true}catch(e){return e.code==='EPERM'}}
const pgrep=(...flags)=>spawnSync('/usr/bin/pgrep',flags,{encoding:'utf8'}).stdout.split('\n').filter(Boolean).map(Number)
const children=pid=>pgrep('-P',String(pid)).flatMap(child=>[child,...children(child)])
function inside(folder){
  if(!folder)return []
  // Foundation leaves /private out of a path.
  const plain=folder.replace(/^\/private(?=\/(tmp|var)\/)/,'').replace(/[\\^$.*+?()[\]{}|]/g,'\\$&')
  return pgrep('-f','^(/private)?'+plain+'/')
}

async function watch(pid,seconds,folder){
  const sleep=()=>new Promise(done=>setTimeout(done,500))
  const end=Date.now()+seconds*1000
  let started=[]
  while(alive(pid) && Date.now()<end){
    started=children(pid)
    await sleep()
  }
  const late=alive(pid)
  // The test first, and again for what was being started meanwhile.
  for(let again=0;again<4;again++){
    const all=[...late?[pid,...children(pid)]:[],...started,...inside(folder)].filter(p=>p!==process.pid)
    for(const p of all)try{process.kill(p,'SIGKILL')}catch{}
    await sleep()
  }
}

module.exports=(seconds,folder='')=>
  spawn(process.execPath,[__filename,process.pid,seconds,folder],{detached:true,stdio:'ignore'}).unref()
if(require.main===module){
  const [pid,seconds,folder]=process.argv.slice(2)
  watch(+pid,+seconds,folder)
}
