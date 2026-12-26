#!/bin/bash
# scripts/limit.js: a stuck test, with a child, a grandchild and a program under a folder
# that has another parent, is ended after 2 seconds. So is what a killed test left behind.
# Appends to runs.jsonl.
set -u
node "$(dirname "$0")/../scripts/limit.js" $$ 30 >/dev/null 2>&1 &
cd "$(dirname "$0")/.."
work=$(mktemp -d "$TMPDIR/limit.XXXXXX")
cp /bin/sleep "$work/program"; codesign -f -s - "$work/program" 2>/dev/null
result=0
for how in stuck killed; do
  ("$work/program" 47 >/dev/null 2>&1 &)   # its parent is gone
  SECONDS=0
  node -e '
    require("./scripts/limit.js")(2,process.argv[1])
    require("child_process").spawn("/bin/bash",["-c","sleep 48; true"],{stdio:"ignore"})
    setTimeout(()=>{if(process.argv[2]==="killed")process.kill(process.pid,"SIGKILL");for(;;);},700)' "$work" $how >/dev/null 2>&1
  status=$?; took=$SECONDS
  sleep 3
  left=$(pgrep -fl "^sleep 48|^$work/program|^${work#/private}/program" | wc -l | tr -d ' ')
  node -e 'const [how,status,took,left]=process.argv.slice(1);require("fs").appendFileSync("runs.jsonl",JSON.stringify({case:"time limit, "+how,function:"scripts/limit.js",input:{seconds:2},output:{status:+status,seconds:+took,left:+left},spec:"After any way of ending, a program that was started is still running"})+"\n")' $how $status $took "$left"
  echo "$how: status $status after $took seconds, $left left"
  [ "$status" = 137 ] && [ "$left" = 0 ] || result=1
done
exit $result
