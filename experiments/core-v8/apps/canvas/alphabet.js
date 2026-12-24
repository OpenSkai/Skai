// Single-line lettering, from studio/Pencils/letters.js. Each M lifts the tip.
// Cap height 14, baseline 15.
const alphabet = {
 A:'M0 15L5 1L10 15M2 10L8 10', B:'M1 15L1 1C11 -1 11 7 2 7Q12 6 10 12Q9 16 1 15',
 C:'M10 3C0 -6 -4 22 10 13',D:'M1 15L1 1C13 0 13 15 1 15',
 E:'M9 1L1 1L1 15L10 15M1 8L8 8', F:'M1 15L1 1L10 1M1 8L8 8',
 G:'M10 3C0 -5 -4 21 10 14L10 9L6 9',H:'M1 1V15M10 1V15M1 8L10 7',
 I:'M1 1H8M5 1V15M1 15H9',J:'M3 1H10M8 1V11Q7 18 0 13',
 K:'M1 1V15M10 1L1 9L10 15',L:'M1 1L1 15L10 15',M:'M0 15L1 1L6 11L11 1L12 15',
 N:'M1 15V1L10 15V1',O:'M6 1C-1 0 -2 15 5 15C12 16 13 1 6 1',
 P:'M1 15V1C12 -1 13 9 1 9',Q:'M6 1C-1 0 -2 15 5 15C12 16 13 1 6 1M6 11L11 17',
 R:'M1 15V1C12 -1 12 9 1 8L10 15',S:'M10 3C6 -3 -5 4 4 8C16 11 7 19 0 13',
 T:'M0 1H11M6 1L5 15',U:'M1 1C1 6 -2 16 5 15Q11 16 10 1',
 V:'M0 1L5 15L11 1',W:'M0 1L3 15L7 5L10 15L14 1',X:'M0 1L10 15M10 1L0 15',
 Y:'M0 1L5 8L10 1M5 8V15',Z:'M0 1H10L0 15H10',
 a:'M8 7C2 2 -2 15 3 15Q6 15 8 7Q7 14 9 15',b:'M1 0V15C2 3 9 4 9 10Q8 16 1 15',
 c:'M8 7C2 2 -4 19 8 14',d:'M8 7C0 2 -2 19 5 14Q9 12 9 0L9 15',
 e:'M1 11Q11 10 7 6C0 3 -3 20 9 14',f:'M2 19Q1 -3 7 1M0 7H6',
 g:'M8 7C1 2 -3 18 4 14Q8 12 8 6Q10 26 0 19',h:'M1 0V15C2 6 9 1 8 13L9 15',
 i:'M2 6L2 15M2 2V2.4',j:'M4 6Q6 24 -1 19M4 2V2.4',k:'M1 0V15M8 6L1 11L8 15',
 l:'M2 0Q1 15 3 15',m:'M1 6V15C2 5 8 2 7 15C8 5 14 2 13 15',
 n:'M1 6L1 15C2 6 9 1 9 15',o:'M5 6C0 5 -2 15 4 15C10 16 11 6 5 6',
 p:'M1 6V21M1 11C7 -2 15 14 1 15',q:'M9 7C2 1 -3 18 4 14Q8 12 9 6V21',
 r:'M1 6V15Q2 5 7 6',s:'M8 7C4 3 -3 9 4 10C13 12 6 18 0 14',
 t:'M3 2Q1 19 7 14M0 7L7 6',u:'M1 6C-1 19 7 17 8 6L9 15',
 v:'M0 6L4 15L9 6',w:'M0 6L3 15L7 7L10 15L14 6',x:'M0 6L9 15M9 6L0 15',
 y:'M0 6L5 15M9 6Q4 22 0 20',z:'M0 6H8L0 15H9',
 0:'M5 1C0 0 -2 15 4 15C10 16 12 0 5 1M2 13L8 3',1:'M1 5L6 1V15M1 15H9',
 2:'M0 5C3 -4 16 1 0 15H10',3:'M0 3C8 -3 14 5 4 8C13 7 10 19 0 14',
 4:'M7 1L0 11H10M8 5V15',5:'M9 1H2L1 8C11 3 12 19 0 14',
 6:'M8 1C0 2 -2 17 6 15C12 14 10 4 1 10',7:'M0 1H10L3 15M2 8H9',
 8:'M5 8C-7 3 8 -3 9 4C9 8 0 8 1 13C2 18 16 14 5 8',9:'M9 5C9 -2 0 0 1 6Q3 12 9 5L6 15',
 '.':'M2 14V15',',':'M3 14L1 18',':':'M2 7V8M2 14V15',';':'M2 7V8M3 14L1 18',
 '/':'M0 17L8 0','\\':'M0 0L8 17','-':'M1 10H8','_':'M0 17H10','+':'M0 9H10M5 4V14',
 '$':'M9 5C5 0 -4 5 5 8C14 11 6 16 0 12M5 0V17','=':'M0 7H9M0 11H9',
 '!':'M2 1V10M2 14V15','?':'M0 4C1 -1 10 0 8 5Q7 7 4 9V10M4 14V15',
 '(':'M5 0Q-2 9 5 18',')':'M1 0Q8 9 1 18','[':'M5 0H1V18H5',']':'M1 0H5V18H1',
 '<':'M8 4L0 9L8 14','>':'M0 4L8 9L0 14',"'":'M2 1L1 5','"':'M2 1L1 5M6 1L5 5',
 '’':'M2 1Q3 3 1 5','‘':'M3 1Q1 3 2 5','“':'M3 1Q1 3 2 5M7 1Q5 3 6 5',
 '”':'M2 1Q3 3 1 5M6 1Q7 3 5 5','–':'M0 9H10','—':'M0 9H15','…':'M1 14V15M6 14V15M11 14V15',
 '{':'M6 0C0 0 6 8 0 9C6 10 0 18 6 18','}':'M1 0C7 0 1 8 7 9C1 10 7 18 1 18',
 '|':'M2 0V18','~':'M0 10C3 3 7 15 10 8','&':'M11 15C1 7 2 1 6 1Q11 2 4 8C-4 15 6 20 11 8',
 '%':'M0 15L11 1M3 2C0 1 0 6 3 6C5 6 5 2 3 2M9 10C6 10 6 15 9 15C12 15 12 10 9 10',
 '→':'M0 9H15L10 4M15 9L10 14','←':'M15 9H0L5 4M0 9L5 14',
 '*':'M1 3L9 8M1 8L9 3M5 1V10','#':'M3 2L1 15M9 2L7 15M0 6H11M0 11H11'
}

const cent = n => Math.round(n * 100) / 100

// Points along a line or a Bezier curve, not counting where it starts.
function along(points) {
  const n = points.length > 2 ? 8 : 1, out = []
  for (let i = 1; i <= n; i++) {
    let p = points
    while (p.length > 1) p = p.slice(1).map(([x, y], k) => [p[k][0] + (x - p[k][0]) * i / n, p[k][1] + (y - p[k][1]) * i / n])
    out.push(p[0].map(cent))
  }
  return out
}

// The paths of a letter, or undefined if there is no such letter.
module.exports = letter => alphabet[letter]?.split('M').slice(1).map(stroke => {
  let path = []
  for (const [, command, rest] of ('L' + stroke).matchAll(/([LHVCQ])([^LHVCQ]*)/g)) {
    const n = rest.match(/-?[\d.]+/g).map(Number), last = path.at(-1)
    const to = command === 'H' ? [[n[0], last[1]]] : command === 'V' ? [[last[0], n[0]]] :
      n.flatMap((x, i) => i % 2 ? [] : [[x, n[i + 1]]])
    path = last ? path.concat(along([last, ...to])) : to
  }
  return path
})
