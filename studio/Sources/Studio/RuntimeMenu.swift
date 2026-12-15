import SwiftUI

struct ThinkRuntime {
  static let wireVersion = 2
  let version, build: String
  let previous: String?
  init?(_ event: Event, expected: Int) {
    guard event.protocolVersion == expected, let version = event.version,
      let build = event.build
    else { return nil }
    self.version = version
    self.build = build
    previous = event.previous
  }
}

struct RuntimeMenu: View {
  @ObservedObject var session: Session
  let runtime: ThinkRuntime

  var body: some View {
    Menu {
      Text("Think " + runtime.version + " · " + runtime.build.prefix(12))
      Divider()
      Button("Switch runtime…") {
        let panel = NSOpenPanel()
        panel.title = "Switch Think runtime"
        panel.message =
          "Choose a trusted skyra-node executable. It runs with your account’s access and reads this conversation. Studio will check the restored state before switching."
        panel.prompt = "Run and verify"
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = false
        let builds = Bundle.main.bundleURL.deletingLastPathComponent().appendingPathComponent(
          "runtimes")
        if FileManager.default.fileExists(atPath: builds.path) { panel.directoryURL = builds }
        if panel.runModal() == .OK, let file = panel.url { session.switchRuntime(to: file) }
      }
      if let previous = runtime.previous {
        Button("Roll back to " + previous) { session.switchRuntime(to: nil) }
      }
    } label: {
      Label(session.switching ? "Verifying…" : "Runtime " + runtime.version, systemImage: "cpu")
        .lineLimit(1).foregroundStyle(Color.ice)
    }
    .menuStyle(.borderlessButton).fixedSize().frame(maxWidth: 160)
    .help("Think runtime " + runtime.version + " · " + runtime.build)
    .padding(.trailing, 10)
  }
}
