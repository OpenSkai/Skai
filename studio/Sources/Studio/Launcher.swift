import AppKit

// What Finder and the Dock open. It starts skai3, which starts Studio, and is there until
// skai3 has ended, with the same exit status. The app's Info.plist keeps this process out
// of the Dock. Studio puts itself there, as the same app, so there is one icon, also if the
// app is kept in the Dock.
//
// macOS tells this process, and not Studio, when the app is opened again or has to quit.
// It passes that on as distributed notifications named after the app: `front` and `quit`.
// Studio says `up` when it is there.
@MainActor final class Launcher: NSObject, NSApplicationDelegate {
  // macOS takes a process for this app only if it runs the executable that Info.plist
  // names. So that and `Studio` are two names of one file, and the name says which it is.
  nonisolated static let isThis = CommandLine.arguments[0].hasSuffix("/Skai Pencils")

  static func main() {
    let launcher = Launcher()
    NSApplication.shared.delegate = launcher
    // Asked to end from a shell, it ends as if it had been asked to quit.
    let signals = [SIGTERM, SIGINT, SIGHUP].map { number in
      signal(number, SIG_IGN)
      let source = DispatchSource.makeSignalSource(signal: number, queue: .main)
      source.setEventHandler { MainActor.assumeIsolated { NSApp.terminate(nil) } }
      source.resume()
      return source
    }
    withExtendedLifetime((launcher, signals)) { NSApplication.shared.run() }
  }

  private let supervisor = Process()
  private var studioWasUp = false
  private var quitting = false

  // A copy of the app can name another folder in its Info.plist, so it never finds this one.
  private let folder =
    (Bundle.main.object(forInfoDictionaryKey: "SkaiFolder") as? String).map { URL(fileURLWithPath: $0) }
    ?? URL.applicationSupportDirectory.appending(path: "Skai Studio/Skai3")
  private var diagnostics: URL { folder.appending(path: "skai3.stderr") }

  func applicationDidFinishLaunching(_ notification: Notification) {
    if !others.isEmpty {
      // It runs already, and this is a second launcher.
      bringForward()
      DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { exit(0) }
      return
    }
    DistributedNotificationCenter.default().addObserver(
      self, selector: #selector(studioIsUp), name: name("up"), object: nil,
      suspensionBehavior: .deliverImmediately)
    do { try start() } catch { fail(error.localizedDescription, 1) }
  }

  private func start() throws {
    let programs = Bundle.main.executableURL!.deletingLastPathComponent()
    try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
    try Data().write(to: diagnostics)
    supervisor.executableURL = programs.appending(path: "skai3")
    supervisor.arguments =
      [
        "-log", folder.appending(path: "canvas-v2.log").path,
        "-grants", Bundle.main.resourceURL!.appending(path: "grants.json").path,
        "-studio", programs.appending(path: "Studio").path,
        "-Recovery", folder.appending(path: "recovery.json").path,
      ] + CommandLine.arguments.dropFirst()
    supervisor.standardInput = FileHandle.nullDevice
    supervisor.standardOutput = FileHandle.nullDevice
    supervisor.standardError = try FileHandle(forWritingTo: diagnostics)
    supervisor.terminationHandler = { ended in
      let signaled = ended.terminationReason == .uncaughtSignal
      let status = ended.terminationStatus + (signaled ? 128 : 0)
      DispatchQueue.main.async { self.ended(status) }
    }
    try supervisor.run()
  }

  private func ended(_ status: Int32) {
    // Studio tells the person what went wrong. If there was none, nobody else would.
    if status != 0 && !studioWasUp {
      fail((try? String(contentsOf: diagnostics, encoding: .utf8)) ?? "", status)
    }
    exit(status)
  }

  private func fail(_ why: String, _ status: Int32) -> Never {
    let alert = NSAlert()
    alert.messageText = "Skai Pencils could not start"
    alert.informativeText = String(why.suffix(600))
    let timer = Timer(timeInterval: 30, repeats: false) { _ in
      MainActor.assumeIsolated { NSApp.stopModal() }
    }
    RunLoop.main.add(timer, forMode: .common)
    NSApp.activate()
    alert.runModal()
    exit(status)
  }

  // Studio and other launchers of this same app.
  private var others: [NSRunningApplication] {
    let me = NSRunningApplication.current
    return NSRunningApplication.runningApplications(withBundleIdentifier: Bundle.main.bundleIdentifier!)
      .filter { $0.processIdentifier != me.processIdentifier && $0.bundleURL == me.bundleURL }
  }
  private func name(_ what: String) -> Notification.Name {
    Notification.Name(Bundle.main.bundleIdentifier! + "." + what)
  }
  private func say(_ what: String) {
    DistributedNotificationCenter.default().postNotificationName(
      name(what), object: nil, userInfo: nil, deliverImmediately: true)
  }
  private func bringForward() {
    // The app that was opened may hand the front to another. Studio cannot take it.
    if let studio = others.first(where: { $0.activationPolicy == .regular }) {
      NSApp.yieldActivation(to: studio)
      studio.activate(from: .current)
    }
    say("front")
  }

  @objc private func studioIsUp() {
    studioWasUp = true
    if quitting { say("quit") } else { bringForward() }
  }
  func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
    bringForward()
    return false
  }
  func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
    guard supervisor.isRunning else { return .terminateNow }
    quitting = true
    say("quit")
    // ended() exits. Only an Apple event waits for that: see Ink.quit().
    return NSAppleEventManager.shared().currentAppleEvent == nil ? .terminateCancel : .terminateLater
  }
}
