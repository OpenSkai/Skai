// node build.cjs [iteration] bundles one iteration (default: the latest),
// captures the same named states as every other iteration and rebuilds compare.html.
const fs=require('fs'),path=require('path'),{chromium}=require('playwright-core')
const root=path.join(__dirname,'iterations'),all=fs.readdirSync(root).filter(d=>fs.statSync(path.join(root,d)).isDirectory()).sort()
const arg=process.argv[2],name=arg?all.find(d=>d===arg||d.startsWith(arg+'-')):all.at(-1)
if(!name){console.error('no iteration '+arg);process.exit(1)}
const dir=path.join(root,name),shots=path.join(dir,'shots')
const s=require('esbuild').buildSync({entryPoints:[path.join(dir,'time.js')],bundle:true,minify:true,write:false}).outputFiles[0].text
fs.writeFileSync(path.join(dir,'Continuum.html'),fs.readFileSync(path.join(dir,'time.html'),'utf8')+'<script>'+s.replaceAll('</script','<\\/script')+'</script>')
fs.rmSync(shots,{recursive:true,force:true});fs.mkdirSync(shots)
;(async()=>{let b=await chromium.launch({channel:'chrome',args:['--enable-unsafe-swiftshader']});try{let p=await b.newPage({viewport:{width:1440,height:960}});p.setDefaultTimeout(3800);p.on('pageerror',e=>console.log('page error:',e.message));await p.goto('file://'+path.join(dir,'Continuum.html'))
// A fixed order numbers each state the same in every iteration, so compare.html lines rows up.
const states=['Galaxy','Boot','Replay','File reader','Zoom','Impact','Coverage','Reviews']
let shot=async label=>{await p.waitForTimeout(750);await p.screenshot({path:path.join(shots,String(states.indexOf(label)+1).padStart(2,'0')+'-'+label+'.png')})}
if(await p.locator('#sample option[value=g]').count()){await p.selectOption('#sample','g');await p.waitForTimeout(900);await shot('Galaxy')}
await p.selectOption('#sample','0')
await p.click('#overlay');await p.waitForTimeout(330)
await p.evaluate(()=>jump(.28));await shot('Boot')
await p.evaluate(()=>jump(3.43));await shot('Replay')
console.log(await p.innerText('#counts'))
await p.click('#prev');console.log(await p.innerText('#counts'))
await p.click('#next');await p.check('#follow')
await p.click('#toggle');await p.waitForTimeout(500);await p.click('#toggle')
for(let i=0;i<5;i++){
await p.selectOption('#sample',String(i));let s=await p.evaluate(()=>{let states=[];for(let j=+document.querySelector('#seek').max;j>=0;j--){jump(j);states.push(document.querySelector('#counts').innerText)}return states})
console.log(i,s.length,s[0],s.at(-1))
}
await p.selectOption('#sample','3');await p.evaluate(()=>jump(+document.querySelector('#seek').max));await shot('File reader')
await p.selectOption('#sample','0')
await p.click('#overlay');await p.mouse.move(240,340);await p.mouse.wheel(0,-490);await p.waitForTimeout(700)
await p.click('#overlay');await p.evaluate(()=>jump(3.43));await shot('Zoom')
await p.click('#reset');await p.click('#overlay')
for(let i of [1,2,3,0]){await p.locator('#tabs button').nth(i).click();if(i)await shot(await p.locator('#tabs button').nth(i).innerText())}
await p.click('#explode');await p.keyboard.press('Escape')
}finally{await b.close()}
compare();console.log('built '+name)})()

// One row per captured state, one column per iteration, headed by the first line of its notes.
function compare(){
const cols=all.filter(d=>fs.existsSync(path.join(root,d,'shots')))
const rows=[...new Set(cols.flatMap(d=>fs.readdirSync(path.join(root,d,'shots'))))].sort()
const note=d=>{try{return fs.readFileSync(path.join(root,d,'NOTES.md'),'utf8').split('\n').find(l=>l.trim()&&!l.startsWith('#'))||''}catch{return ''}}
const esc=t=>t.replace(/[&<>"]/g,c=>'&#'+c.charCodeAt(0)+';')
fs.writeFileSync(path.join(__dirname,'compare.html'),`<!doctype html><meta charset=utf-8><title>Continuum iterations</title>
<style>body{margin:0;background:#060a12;color:#eff5ff;font:14px "Helvetica Neue",sans-serif}table{border-collapse:collapse}th,td{padding:10px;vertical-align:top;text-align:left}thead th{position:sticky;top:0;background:#060a12;width:560px}th small{display:block;color:#9cb1c8;font-weight:400;margin-top:4px}tbody th{font:12px Menlo,monospace;color:#9cdfff;writing-mode:vertical-rl;transform:rotate(180deg)}img{width:560px;display:block;border:1px solid #ffffff14}a{color:inherit}</style>
<table><thead><tr><th></th>${cols.map(d=>`<th><a href="iterations/${d}/Continuum.html">${esc(d)}</a><small>${esc(note(d))}</small></th>`).join('')}</tr></thead><tbody>
${rows.map(r=>`<tr><th>${esc(r.replace(/^\d+-|\.png$/g,''))}</th>${cols.map(d=>fs.existsSync(path.join(root,d,'shots',r))?`<td><a href="iterations/${d}/shots/${r}"><img src="iterations/${d}/shots/${r}"></a></td>`:'<td></td>').join('')}</tr>`).join('\n')}
</tbody></table>`)}
