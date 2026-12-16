// node new.cjs slug [from] starts the next iteration from a copy of [from] (default: the latest).
const fs=require('fs'),path=require('path')
const root=path.join(__dirname,'iterations'),all=fs.readdirSync(root).filter(d=>fs.statSync(path.join(root,d)).isDirectory()).sort()
const [slug,arg]=process.argv.slice(2),from=arg?all.find(d=>d===arg||d.startsWith(arg+'-')):all.at(-1)
if(!/^[a-z0-9-]+$/.test(slug||'')||!from){console.error('usage: node new.cjs slug [from]');process.exit(1)}
const name=String(Math.max(0,...all.map(d=>parseInt(d)))+1).padStart(2,'0')+'-'+slug,dir=path.join(root,name)
fs.mkdirSync(dir)
for(let f of ['time.html','time.js'])fs.copyFileSync(path.join(root,from,f),path.join(dir,f))
fs.writeFileSync(path.join(dir,'NOTES.md'),`# ${name}\n\nFrom ${from}. What this tries, in one line.\n\n## Why\n\n## Verdict\n\nOpen.\n`)
console.log('iterations/'+name)
