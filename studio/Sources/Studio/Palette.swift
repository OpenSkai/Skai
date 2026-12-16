import SwiftUI

extension Color {
  init(_ hex: Int) {
    self.init(
      .sRGB, red: Double(hex >> 16) / 255, green: Double((hex >> 8) & 255) / 255,
      blue: Double(hex & 255) / 255)
  }
  static let lavender = Color(0xc9baff)
  static let ice = Color(0x95dcff)
  static let quiet = Color(0xa4bad2)
  static let line = Color.white.opacity(0.11)
  static let night = Color(0x060b14)
}
