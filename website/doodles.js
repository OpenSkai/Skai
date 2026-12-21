const eraserSweeps = [
  'M-16 17L116 5L-16 42L116 30L-16 67L116 55L-16 92L116 80L-16 117',
  'M116 96L-16 80L116 68L-16 52L116 40L-16 24L116 12L-16 -4',
  'M-16 10L116 2L-16 36L116 28L-16 62L116 54L-16 88L116 80L-16 114L116 106'
]

{
  // Each move starts a new pencil stroke.
  const sketches = [
    // Steam locomotive
    'M9 63L88 62L94 69L10 70Z M16 62L15 29L38 28L39 62 M10 29Q25 25 43 28 M21 36L32 35L32 47L21 48Z M39 41Q58 38 77 40Q88 49 79 62 M73 40Q81 48 75 61 M65 39L60 21L78 20L72 39 M62 25L76 24 M46 40Q45 26 56 34L57 40 M68 14Q61 5 54 13C52 2 33 5 38 14Q21 10 27 20 M32 67C14 66 15 93 31 92C48 91 48 66 32 67 M54 69C42 70 42 89 55 89C70 89 67 67 54 69 M78 70C65 70 66 89 79 88C91 87 91 70 78 70 M29 80L55 78L79 80 M5 94Q50 91 96 93',
    // Mill and sawtooth roof
    'M7 84L8 51L31 36L31 51L54 35L55 51L78 37L79 85 M12 47L14 16L22 15L24 40 M11 20L24 19 M59 47L61 26L69 25L70 42 M18 10Q24 3 32 9T48 8 M66 19Q70 11 78 16T94 13 M14 60L25 59L25 69L14 70Z M34 60L45 59L45 69L34 69Z M55 84L55 59L70 58L70 84 M58 64L67 63 M58 69L67 68 M58 74L67 73 M4 85Q42 83 93 86',
    // Cogwheel
    'M42 17L43 7L57 8L58 17L68 22L76 15L86 26L79 33L83 43L94 44L93 57L83 58L78 68L85 76L74 86L67 79L56 83L55 94L42 93L41 83L31 78L23 85L14 74L21 67L17 56L6 55L7 42L17 41L22 31L15 23L26 14L33 21Z M51 26C19 24 17 73 49 74C81 76 84 26 50 26 M49 41C37 42 38 60 50 60C63 60 62 40 49 41 M49 27L50 40 M58 46L71 40 M58 56L69 65 M49 60L49 73 M42 55L30 63 M42 45L29 39',
    // Paddle steamer
    'M4 58Q53 62 96 55L82 76L19 78Z M20 58L20 43L79 42L80 56 M28 42L26 19L36 18L36 42 M25 24L37 23 M46 42L45 19L54 19L55 42 M44 24L56 23 M63 42L63 31L76 31L76 42 M30 14Q25 6 18 12Q14 6 6 9 M50 13Q46 6 39 9 M34 69C31 45 68 40 67 69Z M50 68L49 51 M50 67L39 57 M50 68L61 55 M6 83Q14 90 22 82Q30 89 39 82Q48 89 57 82Q66 88 75 81Q84 88 94 80 M28 92Q35 96 43 91T58 91',
    // Edison bulb
    'M39 72C38 50 20 53 22 30C25 -3 79 0 78 33C78 51 61 54 61 72Z M37 67L63 66 M39 76L62 73L60 84L41 86Z M40 82L61 78 M44 87Q51 98 58 85 M46 66L37 32Q48 24 50 35Q54 25 63 31L54 66 M30 33Q30 21 42 16 M14 19L7 14 M13 36L4 37 M17 53L11 59 M85 19L92 13 M86 35L96 34 M83 52L90 58',
    // Belt drive and flywheel
    'M31 19C-4 19 -6 78 31 79C69 80 71 19 31 19 M31 25C3 23 0 72 31 73C62 74 63 24 31 25 M31 42C21 42 22 56 31 56C41 56 41 42 31 42 M31 25L31 42 M37 46L52 37 M37 53L51 62 M31 56L31 72 M25 53L11 61 M25 46L11 37 M36 19L84 37Q104 49 84 61L38 78 M82 37C67 37 66 62 83 61 M82 46Q75 50 82 53Q89 49 82 46 M79 63L72 83L92 83L85 62 M22 78L19 84L44 84L41 78 M7 88L96 87'
  ]

  const layer = document.querySelector('.doodles')
  const onCover = layer.closest('#cover')
  const greeting = sketches.length
  if (onCover) sketches.push(
    // Handwritten “hi!” with a looped ascender and two dabbed dots.
    'M9 62C24 49 34 10 24 15Q16 18 11 78C18 53 41 29 35 59Q28 89 51 61 M56 43Q46 88 66 59 M59 27Q53 32 59 31L60 27 M87 12Q79 34 77 55 M75 68Q70 74 76 73L76 69',
    // Paper plane, pencil and sketchbook
    'M5 48L94 10L70 88L44 68L28 84L26 57Z M26 57L94 10L36 62L28 84 M36 62L45 68',
    'M10 90L18 65L73 9Q77 4 94 22L37 80Z M18 65L27 68L30 76L37 80 M25 68L75 20 M30 75L82 26 M66 16L87 36 M14 80L20 86 M7 94Q24 87 51 94T94 92',
    'M21 12L85 8L90 84L26 91Z M17 14L10 18L16 94L85 90 M10 27L29 25 M12 42L30 40 M14 57L31 55 M15 72L32 70 M38 30L73 27L74 47L39 49Z M45 38L67 36'
  )
  const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)')
  const foreground = document.querySelectorAll('#cover h1, #cover small, .underline, .brand, nav, .plane, .city, .note, .airship, .flock, #theme, footer, .down')
  let timer
  let previous = -1

  // Follow the same gesture with a few loose bristles, as in the Draw brush.
  function inkStroke(svg, stroke, delay) {
    const guide = document.createElementNS(svg.namespaceURI, 'path')
    guide.setAttribute('d', stroke)
    const length = guide.getTotalLength()
    const duration = length * 2.6 + 28
    const steps = Math.ceil(length / 3)
    const points = []
    const phase = Math.random() * 6.28
    for (let i = 0; i <= steps; i++) {
      const distance = length * i / steps
      const {x, y} = guide.getPointAtLength(distance)
      // Slow hand drift shared by the strands keeps long edges imperfect.
      points.push([x + Math.sin(distance / 8 + phase) * 1.1,
                   y + Math.cos(distance / 10 + phase) * 1.1])
    }
    const pressure = .75 + Math.random() * .55
    for (const [offset, width, opacity] of [[0, 2.3, .88], [-1.5, 1, .54], [1.8, .8, .48]]) {
      const path = document.createElementNS(svg.namespaceURI, 'path')
      const jitter = () => (Math.random() - .5) * (offset ? 2 : 1)
      path.setAttribute('d', 'M' + points.map(([x, y], i) => {
        const spread = offset * Math.sin(Math.PI * i / steps)
        return [x + spread + jitter(), y - spread * .65 + jitter()]
      }).join(' '))
      path.setAttribute('stroke-width', width * pressure)
      path.setAttribute('opacity', opacity)
      path.setAttribute('pathLength', 100)
      path.style.strokeDasharray = '101'
      svg.append(path)
      path.animate([{strokeDashoffset:101}, {strokeDashoffset:0}],
        {duration, delay, fill:'backwards'})
    }
    return duration
  }

  function scatterShavings(svg, rub, start, duration) {
    const length = rub.getTotalLength()
    const strokes = rub.getAttribute('d').split('L').length - 1
    let lastCurl
    // Pick points near the middle of each stroke, away from the turns.
    for (let i = 1; i < strokes - 1; i++) {
      const progress = (i + .35 + Math.random() * .3) / strokes
      const {x, y} = rub.getPointAtLength(length * progress)
      const direction = Math.sign(rub.getPointAtLength(length * progress + 1).x - x)
      const dx = direction * (10 + Math.random() * 12)
      const curl = document.createElementNS(svg.namespaceURI, 'path')
      curl.setAttribute('d', Math.random() < .5 ? 'M-3 0Q0 -4 2 0T5 0' : 'M-2 1Q3 3 2 -2')
      curl.setAttribute('stroke-width', 1.5 + Math.random())
      svg.append(curl)
      const pose = (u, v, angle) => 'translate(' + u + 'px,' + v + 'px) rotate(' + angle + 'deg)'
      lastCurl = curl.animate([
        {transform:pose(x, y, 0), opacity:0},
        {transform:pose(x + dx * .55, y - 4, dx * 3), opacity:.95, offset:.18},
        {transform:pose(x + dx, y + 5, dx * 6), opacity:.7, offset:.65},
        {transform:pose(x + dx, y + 6, dx * 6), opacity:0}
      ], {delay:start + duration * progress, duration:480, fill:'both'})
    }
    return lastCurl
  }

  let eraserId = 0
  function erase(svg, delay) {
    const ink = document.createElementNS(svg.namespaceURI, 'g')
    ink.append(...svg.children)
    const mask = document.createElementNS(svg.namespaceURI, 'mask')
    mask.id = 'eraser-' + eraserId++
    mask.setAttribute('maskUnits', 'userSpaceOnUse')
    const paper = document.createElementNS(svg.namespaceURI, 'rect')
    paper.setAttribute('width', 100)
    paper.setAttribute('height', 100)
    paper.setAttribute('fill', 'white')
    paper.setAttribute('stroke', 'none')
    mask.append(paper)
    ink.setAttribute('mask', 'url(#' + mask.id + ')')
    svg.append(mask, ink)

    // Each sweep darkens the luminance mask only where the eraser has passed.
    eraserSweeps.forEach((d, i) => {
      const rub = document.createElementNS(svg.namespaceURI, 'path')
      rub.setAttribute('d', d)
      rub.setAttribute('stroke', 'black')
      rub.setAttribute('stroke-width', 38)
      rub.setAttribute('stroke-opacity', [.38, .54, 1][i])
      rub.setAttribute('pathLength', 100)
      rub.style.strokeDasharray = '101'
      mask.append(rub)
      const start = delay + i * 900
      rub.animate([{strokeDashoffset:101}, {strokeDashoffset:0}],
        {duration:800, delay:start, fill:'both'})
      const lastCurl = scatterShavings(svg, rub, start, 800)
      if (i === eraserSweeps.length - 1) lastCurl.onfinish = () => svg.remove()
    })
  }

  function sketch() {
    if (onCover?.inert) return
    const width = layer.clientWidth
    const height = window.innerHeight
    const layerTop = layer.getBoundingClientRect().top
    const size = Math.min(74, Math.max(42, width * .055)) * (.82 + Math.random() * .25)
    const occupied = [...foreground, ...layer.children].map(el => el.getBoundingClientRect())
    for (let attempt = 0; attempt < 24; attempt++) {
      const x = 14 + Math.random() * (width - size - 28)
      const y = 14 + Math.random() * (height - size - 28)
      if (occupied.some(r => x < r.right + 16 && x + size > r.left - 16 &&
                             y < r.bottom + 16 && y + size > r.top - 16)) continue

      const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
      svg.setAttribute('viewBox', '0 0 100 100')
      Object.assign(svg.style, {
        left: x + 'px', top: (y - layerTop) + 'px', width: size + 'px', height: size + 'px',
        rotate: (Math.random() * 20 - 10) + 'deg'
      })
      layer.append(svg)
      if (previous < 0) previous = onCover ? greeting : Math.floor(Math.random() * sketches.length)
      else previous = (previous + 1 + Math.floor(Math.random() * (sketches.length - 1))) % sketches.length
      let delay = 0
      for (const stroke of sketches[previous].split(/ (?=M)/)) {
        delay += inkStroke(svg, stroke, delay)
      }
      erase(svg, delay + 1350)
      break
    }
  }

  function refreshDoodles() {
    clearInterval(timer)
    layer.replaceChildren()
    if (!layer.clientWidth || onCover?.inert || reducedMotion.matches || document.hidden || document.body.classList.contains('sketch')) return
    sketch()
    timer = setInterval(sketch, layer.clientWidth < 640 ? 3300 : 2300)
  }

  reducedMotion.addEventListener('change', refreshDoodles)
  document.addEventListener('visibilitychange', refreshDoodles)
  document.querySelector('#draw')?.addEventListener('click', refreshDoodles)
  new ResizeObserver(refreshDoodles).observe(layer)
}
