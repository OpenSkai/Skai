'use strict'
const fs=require('fs'), path=require('path'), vm=require('vm'), {webcrypto}=require('crypto')

// page(folder, ink) → run(source): the files of a Pencils folder, loaded in Node without a
// window, with everything of a page that loading them and drawing marks needs. `ink` gets
// what the page posts to Studio. Without it the page has no supervisor.
module.exports=function page(folder,ink){
  const nothing=()=>{}
  const anything=()=>new Proxy(function(){},{
    get:(t,k)=>k in t?t[k]:k===Symbol.toPrimitive?()=>0:k==='style'?{setProperty:nothing}:k==='width'||k==='height'?0:t[k]??=anything(),
    set:(t,k,v)=>{t[k]=v;return true},apply:()=>anything()})
  const elements={}
  const find=name=>elements[name]??=Object.assign(anything(),{inert:true,hidden:true,value:''})
  const sandbox={
    console,Math,TextEncoder,crypto:webcrypto,performance:{now:()=>1000},requestAnimationFrame:()=>1,cancelAnimationFrame:nothing,setTimeout:()=>1,setInterval:()=>1,clearTimeout:nothing,
    innerWidth:1200,innerHeight:800,devicePixelRatio:2,localStorage:{},navigator:{},matchMedia:()=>({matches:true}),Image:function(){},Path2D:function(){},
    document:{querySelector:find,querySelectorAll:()=>[],createElement:()=>Object.assign(anything(),{textContent:''}),createElementNS:()=>anything(),addEventListener:nothing,
      body:{style:{setProperty:nothing},appendChild:made=>{if(!ink)throw Error('added to the page');return made}}},
    webkit:{messageHandlers:{studio:{postMessage:nothing},...ink && {ink:{postMessage:ink}}}},
  }
  sandbox.window=sandbox
  vm.createContext(sandbox)
  for(const name of [...fs.readFileSync(path.join(folder,'index.html'),'utf8').matchAll(/<script src="([\w.]+)"/g)].map(m=>m[1])){
    const file=path.join(folder,name)
    if(name!=='doodles.js' && fs.existsSync(file))vm.runInContext(fs.readFileSync(file,'utf8'),sandbox,{filename:file})
  }
  const run=source=>vm.runInContext(source,sandbox)
  run('render=()=>{};controls=[];links=[];activate("one",true);X=55;Y=90')
  return run
}
