const fs=require('fs'),s=require('esbuild').buildSync({entryPoints:['time.js'],bundle:true,minify:true,write:false}).outputFiles[0].text
fs.writeFileSync('Continuum.html',fs.readFileSync('time.html','utf8')+'<script>'+s.replaceAll('</script','<\\/script')+'</script>')
