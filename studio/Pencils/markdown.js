// Use the lexer only. No message is inserted into the DOM or interpreted as HTML.
// Reuse tokens on reflow. Text, decorations and hit regions share the same
// session-local coordinates and animation timeline as the rest of the paper.
function markdownRows(tokens,base,top,row,right,entry){
  function paint(y,draw,duration=6,bottom=y,x=0,action){
    row('',x,y,null,1,action,{paint:draw,duration,bottom})
  }
  function inline(tokens,style,emit){
    for(const token of tokens){
      const nested=extra=>inline(token.tokens,{...style,...extra},emit)
      switch(token.type){
        case 'strong':nested({bold:true});break
        case 'em':nested({italic:true});break
        case 'del':nested({strike:true});break
        case 'codespan':emit(token.text,{...style,code:true});break
        case 'br':emit('\n',style);break
        case 'checkbox':break
        case 'link':case 'image':{
          const href=token.href
          const action=/^https?:\/\//i.test(href)?()=>send('url',href):null
          if(token.type==='image')emit('Image / ',{...style,italic:true})
          if(token.tokens?.length)nested({action})
          else emit(token.text||href,{...style,action})
          if(!action && token.text!==href)emit(' ('+href+')',style)
          break
        }
        default:
          if(token.tokens)nested({})
          else emit(token.text??token.raw,style)
      }
    }
  }

  // Wrap the styled words together, then merge adjacent runs of like lettering.
  function prose(tokens,x,y,limit=right,style={},align='left'){
    const z=style.font||1.09, leading=Math.ceil(27*z)
    let pen=0, runs=[], longest=0
    function flush(){
      const shift=align==='right'?limit-x-pen:align==='center'?(limit-x-pen)/2:0
      for(const run of runs){
        const s=run.style
        const color=s.action?blue:s.code?plum:s.color||base
        row(run.text,x+shift+run.x,y,color,z,s.action,s)
      }
      longest=Math.max(longest,pen)
      runs=[];pen=0;y+=leading
    }
    inline(tokens,{...style,markdown:true},(text,s)=>{
      for(const word of text.replace(/\t/g,'    ').split(/(\s+)/)){
        if(!word)continue
        if(pen && !/^\s/.test(word) && pen+width(word,z)>limit-x)flush()
        for(const ch of word){
          if(ch==='\n'){flush();continue}
          const w=glyph(ch).width*z
          if(pen && pen+w>limit-x)flush()
          if(!pen && ch===' ')continue
          if(runs.at(-1)?.style!==s)runs.push({text:'',style:s,x:pen})
          runs.at(-1).text+=ch
          pen+=w
        }
      }
    })
    if(runs.length)flush()
    return {y,longest}
  }

  function marker(item,number,x,y){
    if(item.task){
      let checked=item.checked, changed=-Infinity
      paint(y,t=>{
        stroke([[x+1,y+2],[x+17,y+1],[x+18,y+18],[x,y+19],[x+1,y+2]],ink,2.2,t*1.5)
        const elapsed=Math.min(1,(now-changed)/175)
        const tick=checked?Math.min(elapsed,(t-.5)*2):1-elapsed
        stroke([[x+3,y+9],[x+9,y+16],[x+22,y-3]],green,3.8,tick)
      },5,y+24,x,()=>{
        item.checked=checked=!checked
        changed=performance.now()
        discardInk(entry)
        entry.animatingUntil=changed+175
        refresh(200)
      })
    }else if(number!==null){
      row(number+'.',x,y,blue,1)
    }else{
      paint(y,t=>stroke([[x+1,y+10],[x+8,y+5],[x+15,y+10],[x+8,y+15],[x+1,y+10],[x+12,y+10]],gold,3,t))
    }
  }

  function table(block,x,y){
    // Split particularly wide tables into bands before a cell gets too narrow.
    const n=Math.max(1,Math.floor((right-x)/93))
    for(let start=0;start<block.header.length;start+=n){
      const cols=Math.min(n,block.header.length-start), cell=(right-x)/cols
      const grid=[block.header,...block.rows]
      const first=y
      for(let i=0;i<grid.length;i++){
        const at=y
        if(!i)paint(at,t=>wax(x,at+11,right-x,green,22,t),10)
        let bottom=at+25
        for(let j=0;j<cols;j++){
          const data=grid[i][start+j]
          const result=prose(data.tokens,x+cell*j+8,at,x+cell*(j+1)-8,
            {font:.91,color:i?base:green,heavy:!i},data.align)
          bottom=Math.max(bottom,result.y)
        }
        paint(bottom,t=>line(x,bottom+1,right,bottom, i?'#b2b1a7':green,i?1.2:2.1,t))
        y=bottom+10
      }
      for(let j=1;j<cols;j++){
        const a=x+cell*j,end=y-9
        paint(first,t=>line(a,first-3,a+1,end,'#acb7b0',1.25,t),6,end)
      }
      y+=8
    }
    return y
  }

  function blocks(tokens,x,y,style={}){
    for(const block of tokens){
      const start=y
      switch(block.type){
        case 'space':case 'checkbox':break
        case 'heading':{
          const font=[0,1.78,1.43,1.24,1.16,1.09,1.03][block.depth]
          const color=block.depth===1?blue:block.depth===2?green:plum
          const a=x+(block.depth===1?43:0)
          if(block.depth===1)paint(y,t=>star(x+15,start+15,15,t))
          const result=prose(block.tokens,a,y,right,{font,color,heavy:true})
          const end=result.y-7
          if(block.depth<=2)paint(end,t=>{
            line(a,end,a+result.longest,end-2,color,2.8,t)
            line(a+3,end+4,a+result.longest*.62,end+2,gold,1.9,t)
          },10)
          y=result.y+12
          break
        }
        case 'blockquote':{
          const a=Math.min(x+35,right-205)
          paint(start,t=>{
            for(const dx of [3,14])stroke([[x+dx+6,start],[x+dx,start+7],[x+dx,start+14],[x+dx+5,start+11]],plum,3,t)
          })
          y=blocks(block.tokens,a,y,{...style,color:plum,italic:true})
          const end=y-9
          if(end-start>40)paint(start,t=>line(x+9,start+23,x+8,end,plum,3,t),5,end)
          y+=7
          break
        }
        case 'list':
          for(const [i,item] of block.items.entries()){
            const number=block.ordered?block.start+i:null
            marker(item,number,x,y)
            const indent=number===null?32:Math.max(32,width(number+'.',1)+9)
            y=blocks(item.tokens,Math.min(x+indent,right-205),y,style)
          }
          y+=6
          break
        case 'code':{
          const lang=block.lang?.split(/\s/)[0]?.slice(0,12)||'code'
          row(lang,x+15,y,plum,.84)
          row('Copy',right-53,y,blue,.84,()=>send('copy',block.text))
          y+=28
          for(const text of wrap(block.text.replace(/\t/g,'    '),right-x-33,.98)){
            const at=y
            paint(at,t=>line(x+4,at+23,right,at+23,'#b6cad6',1.3,t),3)
            row(text,x+18,y,ink,.98,null,{literal:true})
            y+=28
          }
          const end=y-3
          paint(start,t=>line(x+5,start,x+5,end,red,2.3,t),6,end)
          y+=13
          break
        }
        case 'hr':{
          const mid=(x+right)/2
          paint(y,t=>{
            line(x,start+9,mid-25,start+10,green,2,t*2)
            star(mid,start+9,10,t)
            line(mid+25,start+10,right,start+9,green,2,t)
          },16)
          y+=37
          break
        }
        case 'table':y=table(block,x,y);break
        default:
          y=prose(block.tokens||[block],x,y,right,style).y+(block.type==='text'?4:10)
      }
    }
    return y
  }
  return blocks(tokens,0,top)
}

function star(x,y,r,t){
  const points=[0,2,4,1,3,0].map(i=>{
    const a=i*2*Math.PI/5-1.68
    return [x+r*Math.cos(a),y+r*Math.sin(a)]
  })
  stroke(points,gold,2.8,t)
}

// Translucent, uneven passes keep the paper grain visible through the color.
function wax(x,y,w,color,h,t){
  ctx.save()
  ctx.globalAlpha=.14
  for(let i=0;i<5;i++){
    const v=y+h*(i-2)/5
    line(x+noise(i)*5,v,x+w+noise(23+i)*5,v+noise(i+1)*3,color,h*.38,t)
  }
  ctx.restore()
}
function markdownLabel(r,t,weight){
  const s=r.style,w=width(r.str,r.font)
  if(s.bold || s.code)wax(r.x,r.y+11*r.font,w,s.code?plum:'#efa71d',16*r.font,t)
  const end=label(r.str,r.x,r.y,r.col,r.font,t,weight*(s.bold?1.48:s.heavy?1.22:1),s.italic)
  if(s.strike)line(r.x,r.y+10*r.font,end,r.y+9*r.font,red,2.2,t)
  return end
}
