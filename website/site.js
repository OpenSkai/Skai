const theme = document.querySelector('#theme')
const draw = document.querySelector('#draw')
const clear = document.querySelector('#clear')
const canvas = document.querySelector('.drawing')
const ctx = canvas.getContext('2d')

theme.onclick = () => {
  theme.setAttribute('aria-pressed', document.body.classList.toggle('dark'))
}

draw.onclick = () => {
  const active = document.body.classList.toggle('sketch')
  draw.setAttribute('aria-pressed', active)
  draw.querySelector('span').textContent = active ? 'Done' : 'Draw'
}
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && document.body.classList.contains('sketch')) draw.click()
})

const strokes = []
let pointer = null
// A dense ink core with loose, broken bristles around its edges.
const bristles = [
  // x, y, width, opacity, dash pattern
  [0, 0, 6, .35, []],
  [0, 0, 4.4, .82, []],
  [-2.5, .7, 1, .65, [12, 2, 5, 1]],
  [2.8, -.6, .8, .68, [9, 1, 3, 4]],
  [-.6, -3.4, .7, .6, [7, 3, 11, 2]],
  [.8, 3.2, .9, .55, [14, 2, 4, 4]],
  [-4, 1, .55, .46, [6, 5, 2, 9]],
  [3.8, -2, .6, .5, [3, 4, 9, 6]]
]
function segment(a, b) {
  for (const [x, y, width, opacity, dash] of bristles) {
    ctx.lineWidth = width
    ctx.globalAlpha = opacity
    ctx.setLineDash(dash)
    // Keep the bristle gaps continuous across pointer events and resizes.
    ctx.lineDashOffset = a.distance
    ctx.beginPath()
    ctx.moveTo(a.x + x * a.scale, a.y + y * a.scale)
    ctx.lineTo(b.x + x * b.scale, b.y + y * b.scale)
    ctx.stroke()
  }
}

new ResizeObserver(() => {
  canvas.width = canvas.clientWidth * devicePixelRatio
  canvas.height = canvas.clientHeight * devicePixelRatio
  ctx.scale(devicePixelRatio, devicePixelRatio)
  ctx.strokeStyle = '#191918'
  ctx.lineCap = 'round'
  for (const stroke of strokes) {
    stroke.forEach((point, i) => segment(stroke[i-1] || point, point))
  }
}).observe(canvas)

function trace(event) {
  if (pointer !== event.pointerId) return
  const stroke = strokes.at(-1)
  const point = { x:event.offsetX, y:event.offsetY }
  const last = stroke.at(-1) || point
  point.distance = (last.distance || 0) + Math.hypot(point.x - last.x, point.y - last.y)
  point.scale = event.pointerType === 'pen' ? .5 + event.pressure : 1 + .12 * Math.sin(point.distance / 13)
  segment(last, point)
  stroke.push(point)
}
canvas.onpointerdown = event => {
  if (pointer !== null || event.button !== 0) return
  pointer = event.pointerId
  canvas.setPointerCapture(pointer)
  strokes.push([])
  trace(event)
  clear.hidden = false
}
canvas.onpointermove = trace
canvas.onlostpointercapture = () => { pointer = null }
clear.onclick = () => {
  ctx.clearRect(0, 0, canvas.width, canvas.height)
  strokes.length = 0
  clear.hidden = true
  draw.focus()
}

const billboard = document.querySelector('.billboard')
const note = billboard.querySelector('.note')
const city = document.querySelector('.city')
const timer = billboard.querySelector('[role=timer]')
const launch = Date.parse('2027-01-15T00:00:00-05:00')
function tick() {
  const seconds = Math.ceil((launch - Date.now()) / 1000)
  if (seconds <= 0) {
    timer.textContent = 'OpenSkai'
    note.style.display = 'none'
    return
  }
  const values = [Math.floor(seconds / 86400), Math.floor(seconds / 3600) % 24,
    Math.floor(seconds / 60) % 60, seconds % 60]
  timer.textContent = values.map((value, i) => String(value).padStart(2,'0') + 'dhms'[i]).join(' ')
  setTimeout(tick, 1000)
}
tick()

const reduced = matchMedia('(prefers-reduced-motion: reduce)')
const down = document.querySelector('.down')
const clouds = document.querySelectorAll('.backdrop .sky i')
const clamp = n => Math.max(0, Math.min(1, n))

const why = document.querySelector('.why')
const plane = document.querySelector('.plane')

function positionSky() {
  // The two sections flow vertically. Only the scenery stays behind them.
  const range = Math.max(1, document.documentElement.scrollHeight - innerHeight)
  const progress = scrollY >= range - 1 ? 1 : clamp(scrollY / range)
  // Keep the drawing in document coordinates inside the sticky backdrop.
  // Pointer offsets are relative to the translated canvas.
  canvas.style.transform = 'translateY(' + (-scrollY) + 'px)'
  const motion = reduced.matches ? 0 : progress
  const approach = clamp((progress - .29) / .71)
  const arrival = reduced.matches ? 1 : 1 - (1 - approach) ** 1.6
  const x = innerWidth - (innerWidth + plane.offsetWidth) * arrival / 2
  plane.style.transform = 'translateX(' + x + 'px) rotate(' + (9 * (1-arrival)) + 'deg)'

  drawCity(reduced.matches ? Number(progress > .8) : clamp((progress - .61) / .39))

  down.inert = progress > .1
  down.style.opacity = clamp(1 - progress * 10)
  city.style.transform = 'translateY(' + (reduced.matches ? 0 : (1-progress)*80) + 'vh)'

  const sign = reduced.matches ? Number(progress > .8) : clamp((progress - .87) / .11)
  billboard.style.clipPath = sign === 1 ? 'none' : 'inset(' + (1-sign)*100 + '% 0 0)'
  note.style.opacity = reduced.matches ? 1 : clamp((progress - .98) * 50)
  billboard.inert = sign < 1

  clouds.forEach((cloud, i) => {
    const dx = [-18, 12, -13, -9][i] * motion
    const dy = [-25, -16, -42, -30][i] * motion
    cloud.style.opacity = (i === 0 ? .45 : 1) * (1 - .76 * progress)
    cloud.style.transform = 'translate(' + dx + 'vw,' + dy + 'vh)'
  })
}
down.onclick = event => {
  event.preventDefault()
  why.scrollIntoView({behavior:reduced.matches ? 'instant' : 'smooth'})
}
addEventListener('scroll', positionSky, {passive:true})
addEventListener('resize', positionSky)
reduced.addEventListener('change', positionSky)
positionSky()
