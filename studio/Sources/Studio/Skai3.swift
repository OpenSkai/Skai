import Foundation

// Carries lines between the page and the skai3 helper, and starts it again if it
// stops. It reads none of them. Off unless the app is opened with `-Skai3 YES` or the
// default is set. `-Skai3Log PATH` uses another log.
@MainActor final class Skai3 {
  static let on = UserDefaults.standard.bool(forKey: "Skai3")
  static var log: URL {
    if let path = UserDefaults.standard.string(forKey: "Skai3Log") { return URL(fileURLWithPath: path) }
    return URL.applicationSupportDirectory.appending(path: "Skai Studio/Skai3/canvas.log")
  }
  typealias Page = @MainActor (_ call: String, _ arguments: [String: Any]) -> Void
  private var process: Process?
  private var input: FileHandle?
  private var failures = 0
  private var page: Page?

  func start(_ page: @escaping Page) {
    self.page = page
    let process = Process(), stdin = Pipe(), stdout = Pipe()
    process.executableURL = Bundle.main.executableURL!.deletingLastPathComponent().appending(path: "skai3")
    process.arguments = ["-log", Self.log.path]
    process.standardInput = stdin
    process.standardOutput = stdout
    do {
      try FileManager.default.createDirectory(
        at: Self.log.deletingLastPathComponent(), withIntermediateDirectories: true)
      try process.run()
    } catch { return stopped(error.localizedDescription) }
    self.process = process
    input = stdin.fileHandleForWriting
    // Writing to a helper that has just died must fail and not end the app.
    _ = fcntl(stdin.fileHandleForWriting.fileDescriptor, F_SETNOSIGPIPE, 1)
    page("skaiOpened()", [:])
    let reader = stdout.fileHandleForReading
    DispatchQueue.global(qos: .userInteractive).async { [weak self] in
      var pending = Data()
      while case let data = reader.availableData, !data.isEmpty {
        pending.append(data)
        while let end = pending.firstIndex(of: 10) {
          let line = String(decoding: pending[pending.startIndex..<end], as: UTF8.self)
          pending = Data(pending[pending.index(after: end)...])
          DispatchQueue.main.async { [weak self] in
            self?.failures = 0
            page("fromSkai(line)", ["line": line])
          }
        }
      }
      process.waitUntilExit()
      DispatchQueue.main.async { [weak self] in self?.stopped("The helper stopped (\(process.terminationStatus)).") }
    }
  }

  func send(_ line: String) {
    // A failed write means it stopped, and the page sends again once it is back.
    try? input?.write(contentsOf: Data((line + "\n").utf8))
  }

  private func stopped(_ why: String) {
    process = nil
    input = nil
    failures += 1
    guard failures <= 3, let page else {
      page?("strokeTrouble(why)", ["why": why])
      return
    }
    DispatchQueue.main.asyncAfter(deadline: .now() + 0.2 * Double(failures)) { [weak self] in
      self?.start(page)
    }
  }
}
