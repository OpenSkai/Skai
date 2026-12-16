import SwiftUI

// Render the dust once. Typing and model updates only composite the bitmap.
struct Galaxy: View {
  private static let dust: CGImage = {
    let space = CGColorSpaceCreateDeviceRGB()
    let c = CGContext(data: nil, width: 2400, height: 1400, bitsPerComponent: 8,
                      bytesPerRow: 0, space: space,
                      bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
    var seed: UInt64 = 117
    func random() -> Double {
      seed = seed &* 6364136223846793005 &+ 1
      return Double(seed >> 32) / 4294967296
    }
    func scatter() -> Double { random() + random() + random() - 1.5 }
    c.setBlendMode(.plusLighter)
    for i in 0..<46000 {
      let r = pow(random(), 0.81)
      let angle = Double(i % 3) * 2.094 + r * 5.9 + scatter() * 0.58
      let x = r * cos(angle) + scatter() * 0.09
      let y = r * sin(angle) * 0.49 + scatter() * 0.105 + x * 0.19
      let field = i < 1900
      let px = field ? random() * 2400 : 1200 + x * 1020
      let py = field ? random() * 1400 : 700 + y * 1020
      let size = field ? 0.6 + pow(random(), 6) * 3.2 : 0.6 + random() * 1.85
      let warm = r < 0.24 && !field
      let alpha = (field ? 0.8 : (1 - r) * 0.42 + 0.1) * random()
      c.setFillColor(red: warm ? 1 : 0.45, green: 0.74, blue: warm ? 0.5 : 1, alpha: alpha)
      let rect = CGRect(x: px, y: py, width: size, height: size)
      c.fillEllipse(in: rect)
      if size > 2 {
        c.setAlpha(0.09)
        c.fillEllipse(in: rect.insetBy(dx: -size, dy: -size))
        c.setAlpha(1)
      }
    }
    return c.makeImage()!
  }()
  var body: some View {
    GeometryReader { geo in
      ZStack {
        RadialGradient(colors: [Color(0x213956), Color(0x0d1c33), .night],
                       center: .center, startRadius: 0, endRadius: geo.size.width * 0.48)
        Image(decorative: Self.dust, scale: 2).resizable().scaledToFill()
      }.frame(width: geo.size.width, height: geo.size.height).clipped()
    }.allowsHitTesting(false)
  }
}

// Sample turbulent cloud bands on the visible hemisphere. The same luminance
// map can be tinted for each node kind, independent of the camera scale.
struct Planet: View {
  let color: Color
  var core = false

  private static let clouds: CGImage = {
    let n = 768
    var pixels = [UInt8](repeating: 0, count: n*n)
    var state: UInt64 = 897
    let grid = (0..<65536).map { _ -> Double in
      state = state &* 6364136223846793005 &+ 1
      return Double(state >> 32) / 4294967296 - 0.5
    }
    func noise(_ x: Double, _ y: Double) -> Double {
      let i = Int(floor(x)), j = Int(floor(y))
      let u = x - Double(i), v = y - Double(j)
      let a = u*u*(3-2*u), b = v*v*(3-2*v)
      func row(_ j: Int) -> Double {
        let k = (j & 255) * 256
        return grid[k + (i & 255)]*(1-a) + grid[k + ((i+1) & 255)]*a
      }
      return row(j)*(1-b) + row(j+1)*b
    }
    for j in 0..<n {
      for i in 0..<n {
        let x = (Double(i)+0.5)*2/Double(n)-1
        let y = (Double(j)+0.5)*2/Double(n)-1
        let z = sqrt(max(0, 1-x*x-y*y))
        let u = 0.94*x - 0.34*y
        let v = 0.34*x + 0.94*y - 0.26*z
        let curl = noise(4*u, 5*v) + 0.28*noise(13*u, 16*v) + 0.07*noise(44*u, 55*v)
        let lat = v + 0.12*curl
        let cloud = noise(2*u, 14*lat) + 0.52*noise(6*u, 42*lat) + 0.26*noise(20*u, 120*lat)
        pixels[j*n+i] = UInt8(clamping: Int(117 + 167*cloud + 18*sin(19*lat)))
      }
    }
    return CGImage(width: n, height: n, bitsPerComponent: 8, bitsPerPixel: 8,
      bytesPerRow: n, space: CGColorSpaceCreateDeviceGray(), bitmapInfo: [],
      provider: CGDataProvider(data: Data(pixels) as CFData)!, decode: nil,
      shouldInterpolate: true, intent: .defaultIntent)!
  }()

  var body: some View {
    GeometryReader { geo in
      let d = min(geo.size.width, geo.size.height)
      ZStack {
        if core {
          Circle().stroke(Color.ice.opacity(0.18), lineWidth: 0.7)
            .frame(width: d*1.4, height: d*1.4)
          Ellipse().stroke(Color.ice.opacity(0.42), lineWidth: 0.8)
            .frame(width: d*2.45, height: d*0.67).rotationEffect(.degrees(-19))
          Circle().fill(.white).frame(width: 4, height: 4)
            .shadow(color: .ice, radius: 4).offset(x: d*1.158, y: -d*0.399)
        }
        ZStack {
          color
          Image(decorative: Self.clouds, scale: 1).resizable().interpolation(.high)
            .blendMode(.overlay)
          RadialGradient(stops: [
            .init(color: .white.opacity(0.47), location: 0),
            .init(color: .clear, location: 0.34),
            .init(color: Color(0x090723).opacity(0.44), location: 0.61),
            .init(color: Color(0x02061a).opacity(0.98), location: 0.84)
          ], center: UnitPoint(x: 0.22, y: 0.16), startRadius: 0, endRadius: d)
          RadialGradient(colors: [.clear, color.opacity(0.52), .white.opacity(0.86)],
                         center: .center, startRadius: d*0.466, endRadius: d*0.505)
        }
        .frame(width: d, height: d).compositingGroup().clipShape(Circle())
        .shadow(color: color.opacity(0.36), radius: d*0.12)
      }.position(x: geo.size.width/2, y: geo.size.height/2)
    }.aspectRatio(1, contentMode: .fit).allowsHitTesting(false)
  }
}
