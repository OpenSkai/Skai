import SwiftUI

extension Color {
  init(_ hex: Int) {
    self.init(
      .sRGB, red: Double(hex >> 16) / 255, green: Double((hex >> 8) & 255) / 255,
      blue: Double(hex & 255) / 255)
  }
  static let lavender = Color(0xc9baff)
  static let ice = Color(0xaff2e2)
  static let quiet = Color(0xacaec2)
  static let line = Color.white.opacity(0.11)
  static let night = Color(0x11121b)
}

struct Dusk: View {
  var calls: Int
  var body: some View {
    Canvas(renderer: paint)
  }
  private func paint(_ c: inout GraphicsContext, _ size: CGSize) {
    let w = Double(size.width)
    let h = Double(size.height)
    let rect = CGRect(origin: .zero, size: size)
    func point(_ x: Double, _ y: Double) -> CGPoint { CGPoint(x: w * x, y: h * y) }
    func dot(_ p: CGPoint, _ radius: Double) -> Path {
      Path(
        ellipseIn: CGRect(x: p.x - radius, y: p.y - radius, width: 2 * radius, height: 2 * radius)
      )
    }
    var seed: UInt64 = 9001
    func noise() -> Double {
      seed = seed &* 6_364_136_223_846_793_005 &+ 1
      return Double(seed >> 32) / 4_294_967_296
    }
    c.fill(
      Path(rect),
      with: .linearGradient(
        Gradient(colors: [
          Color(0x101329), Color(0x282758), Color(0x68509b), Color(0xf29392), Color(0x18172d),
        ]), startPoint: .zero, endPoint: point(0, 0.87)))
    let sun = point(0.52, 0.525)
    c.fill(
      Path(rect),
      with: .radialGradient(
        Gradient(colors: [Color(0xffae87).opacity(0.85), .clear]), center: sun, startRadius: 5,
        endRadius: w * 0.57))
    for _ in 0..<340 {
      let p = point(noise(), noise() * 0.65)
      c.fill(dot(p, noise() * 0.9 + 0.15), with: .color(.white.opacity(noise() * 0.78)))
    }
    for i in 0..<3 {
      var orbit = c
      orbit.translateBy(x: sun.x, y: sun.y)
      orbit.rotate(by: .degrees(-29))
      let a = w * (0.43 + Double(i) * 0.19)
      let b = a * 0.52
      let ring = Path(ellipseIn: CGRect(x: -a, y: -b, width: 2 * a, height: 2 * b))
      orbit.stroke(ring, with: .color(.white.opacity(0.26)), lineWidth: 0.65)
      let ang = Double(i) * 1.55 - 2.4 + Double(calls) * 0.42
      let moon = CGPoint(x: a * cos(ang), y: b * sin(ang))
      orbit.fill(dot(moon, 3.3), with: .color(.ice))
      orbit.fill(dot(moon, 8), with: .color(.ice.opacity(0.15)))
    }
    let radius = w * 0.215
    c.fill(
      dot(sun, radius),
      with: .linearGradient(
        Gradient(colors: [Color(0xfffae7), Color(0xffceb5), Color(0xfb9899)]),
        startPoint: CGPoint(x: sun.x, y: sun.y - radius),
        endPoint: CGPoint(x: sun.x, y: sun.y + radius)))
    for j in 0..<5 {
      var ridge = Path()
      ridge.move(to: point(0, 1))
      var jitter = 0.0
      for i in 0...370 {
        let x = Double(i) / 370
        jitter = jitter * 0.94 + (noise() - 0.5) * 0.012
        let phase = Double(j)
        let base = 0.636 + phase * 0.057
        let y = base + 0.065 * sin(5 * x + phase * 2.2) + 0.017 * sin(21 * x + phase) + jitter
        ridge.addLine(to: point(x, y))
      }
      ridge.addLine(to: point(1, 1))
      ridge.closeSubpath()
      c.fill(
        ridge,
        with: .color(
          [Color(0x975c87), Color(0x674876), Color(0x433464), Color(0x292449), Color(0x17182b)][j]
        ))
    }
    c.fill(
      Path(rect),
      with: .linearGradient(
        Gradient(colors: [.clear, Color(0x141522)]), startPoint: point(0, 0.73),
        endPoint: point(0, 1)))
  }
}
