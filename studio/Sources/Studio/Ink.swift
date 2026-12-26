import SwiftUI
import WebKit

// Studio's end of the supervisor's pipes: STUDIO.md. It carries lines between them and the
// page, keeps a copy of every request that has no answer, and sees to it that Studio ends
// with each of those answered, in the recovery file, or told of. Pencils/ink.js has the
// rules. There is none of this if no supervisor started Studio.
@MainActor final class Ink: NSObject, WKScriptMessageHandler {
  nonisolated static let supervised = ProcessInfo.processInfo.environment["SKAI_SUPERVISED"] == "1"
  static let shared = supervised ? Ink() : nil

  // Before anything else is started: nothing that Studio starts gets the pipes, or is told
  // that it has a supervisor.
  static func prepare() {
    guard supervised else { return }
    for descriptor: Int32 in [3, 4] { _ = fcntl(descriptor, F_SETFD, FD_CLOEXEC) }
    _ = fcntl(4, F_SETNOSIGPIPE, 1)
    unsetenv("SKAI_SUPERVISED")
  }

  // Files are written on `disk` and lines on `out`. A line goes through both, so it is sent
  // after the file that has to be there first, and a full pipe never holds up a file.
  private let disk = DispatchQueue(label: "studio.ink.disk", qos: .userInteractive)
  private let out = DispatchQueue(label: "studio.ink.out", qos: .userInteractive)
  private let recovery: Recovery
  private var web: WKWebView?  // held, so that the page is there after its window has closed
  private var pageIsReady = false
  private var calls: [(String, [String: Any])] = []  // for the page, until it is ready
  private var lines: [String]? = []  // from the supervisor, until the recovery file was read
  private var greeted = false
  private var kept: [(id: String, entry: String)] = []  // without an answer, in the order made
  private var filed: Set<String> = []  // those that the recovery file has too
  private var cannotUpdate = false

  private enum End { case quit, pipes, page }
  private var ending = false
  private var pageEnded = false
  private var allAnswered = true
  private var pipesEnded: String?
  private var closed = false

  private override init() {
    let arguments = CommandLine.arguments
    let flag = arguments.firstIndex(of: "-Recovery")
    recovery = Recovery(path: flag.flatMap { $0 + 1 < arguments.count ? arguments[$0 + 1] : nil })
  }

  // MARK: The app

  private func name(_ what: String) -> Notification.Name {
    Notification.Name(Bundle.main.bundleIdentifier! + "." + what)
  }
  // The launcher is told that Studio is there, and passes on what macOS tells the app.
  func launched() {
    Thread.detachNewThread { self.read() }
    let center = DistributedNotificationCenter.default()
    for (what, selector) in [("front", #selector(front)), ("quit", #selector(askedToQuit))] {
      center.addObserver(self, selector: selector, name: name(what), object: nil, suspensionBehavior: .deliverImmediately)
    }
    NSApp.activate(ignoringOtherApps: true)
    center.postNotificationName(name("up"), object: nil, userInfo: nil, deliverImmediately: true)
  }
  @objc private func front() {
    NSApp.unhide(nil)
    web?.window?.deminiaturize(nil)
    web?.window?.makeKeyAndOrderFront(nil)
    NSApp.activate(ignoringOtherApps: true)
  }
  @objc private func askedToQuit() { NSApp.terminate(nil) }

  // MARK: The page

  func attach(_ web: WKWebView) {
    self.web = web
  }
  func configure(_ configuration: WKWebViewConfiguration) {
    configuration.userContentController.add(self, name: "ink")
    // It goes on while its window closes.
    configuration.preferences.inactiveSchedulingPolicy = .none
  }
  func pageLoaded() {
    pageIsReady = true
    for (call, arguments) in calls { tellPage(call, arguments) }
    calls = []
  }
  func pageDied() { end(.page) }

  private func tellPage(_ call: String, _ arguments: [String: Any] = [:]) {
    guard pageIsReady, let web else {
      calls.append((call, arguments))
      return
    }
    web.callAsyncJavaScript(call, arguments: arguments, in: nil, in: .page) { result in
      if case .failure(let error) = result { NSLog("Ink %@ %@", call, error.localizedDescription) }
    }
  }

  func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
    guard message.frameInfo.isMainFrame, let effects = message.body as? [[String: String]] else { return }
    var sent: [String] = []
    var fileChanged = false
    for effect in effects {
      if let line = effect["send"] {
        sent.append(line)
      } else if let id = effect["keep"], let entry = effect["entry"] {
        if let at = kept.firstIndex(where: { $0.id == id }) {
          kept[at].entry = entry
          fileChanged = fileChanged || filed.contains(id)
        } else {
          kept.append((id, entry))
        }
      } else if let id = effect["drop"] {
        kept.removeAll { $0.id == id }
        if filed.remove(id) != nil { fileChanged = true }
      } else if let saved = effect["saved"] {
        allAnswered = saved == "yes"
      } else if effect["ended"] != nil {
        pageEnded = true
      }
    }
    let entries = fileChanged ? kept.filter { filed.contains($0.id) }.map(\.entry) : nil
    disk.async { [recovery, sent] in
      if let entries {
        do { try recovery.replace(entries) } catch {
          DispatchQueue.main.async { self.fileIsOld(error) }
        }
      }
      self.send(sent)
    }
  }
  // What was finished is in the file still. It is asked for once more at the next start, and
  // the answer is the same.
  private func fileIsOld(_ error: Error) {
    if !cannotUpdate { tellPage("tellPerson(text)", ["text": error.localizedDescription]) }
    cannotUpdate = true
  }

  // MARK: The pipes

  nonisolated private func send(_ lines: [String]) {
    guard !lines.isEmpty else { return }
    out.async {
      do {
        try FileHandle(fileDescriptor: 4).write(contentsOf: Data((lines.joined(separator: "\n") + "\n").utf8))
      } catch {
        DispatchQueue.main.async { self.pipesDidEnd("The supervisor takes nothing any more.") }
      }
    }
  }

  nonisolated private func read() {
    var line = Data()
    var buffer = [UInt8](repeating: 0, count: 1 << 16)
    while true {
      let count = Darwin.read(3, &buffer, buffer.count)
      if count < 0 && errno == EINTR { continue }
      guard count > 0 else { break }
      let parts = buffer[..<count].split(separator: 10, omittingEmptySubsequences: false)
      for (i, part) in parts.enumerated() {
        if i > 0 {
          let whole = String(decoding: line, as: UTF8.self)
          DispatchQueue.main.async { self.receive(whole) }
          line = Data()
        }
        line.append(contentsOf: part)
      }
    }
    DispatchQueue.main.async { self.pipesDidEnd("The supervisor has ended.") }
  }

  private func receive(_ line: String) {
    struct Greeting: Decodable { let session, actor, log: String }
    struct Closed: Decodable { let id: String?; let closed: Bool? }
    let data = Data(line.utf8)
    if ending, let answer = try? JSONDecoder().decode(Closed.self, from: data), answer.closed == true {
      closed = true
      return
    }
    if !greeted, let greeting = try? JSONDecoder().decode(Greeting.self, from: data) {
      greeted = true
      tellPage("fromSupervisor(line)", ["line": line])
      disk.async { [recovery] in
        let found = recovery.open(log: greeting.log, actor: greeting.actor)
        DispatchQueue.main.async { self.recover(found) }
      }
    } else if lines != nil {
      lines!.append(line)
    } else {
      tellPage("fromSupervisor(line)", ["line": line])
    }
  }
  private func recover(_ found: Recovery.Found) {
    filed = Set(found.ids)
    tellPage("recoverInk(file)", ["file": found.text ?? ""])
    for (file, why) in found.leftAlone {
      tellPage(
        "tellPerson(text)",
        ["text": "There is a recovery file that was left alone, since \(why): \(file.path)"])
    }
    let waited = lines ?? []
    lines = nil
    for line in waited { tellPage("fromSupervisor(line)", ["line": line]) }
  }
  private func pipesDidEnd(_ why: String) {
    if closed || pipesEnded != nil { return }
    pipesEnded = why
    end(.pipes)
  }

  // MARK: Ending

  // The answer to applicationShouldTerminate. finish() exits. Only who asked with an Apple
  // event, as a logout does, waits to hear that. For anybody else AppKit would wait here,
  // and if that was on the main queue nothing else could happen on it.
  func quit() -> NSApplication.TerminateReply {
    let event = NSAppleEventManager.shared().currentAppleEvent
    InkCheck.note(["quits": event == nil ? "by itself" : "for an Apple event"])
    end(.quit)
    return event == nil ? .terminateCancel : .terminateLater
  }
  private func end(_ cause: End) {
    if ending { return }
    ending = true
    Task { await finish(cause) }
  }
  private func wait(_ seconds: Double, until done: () -> Bool) async {
    let end = ContinuousClock.now + .seconds(seconds)
    while !done() && ContinuousClock.now < end { try? await Task.sleep(for: .milliseconds(5)) }
  }

  private func finish(_ cause: End) async {
    if cause != .page && pageIsReady {
      // The pen goes up. After that there is nothing to wait for if the pipes have ended.
      tellPage("quitInk()")
      let start = ContinuousClock.now
      await wait(5) {
        pageEnded && allAnswered || pipesEnded != nil && (pageEnded || ContinuousClock.now > start + .seconds(1))
      }
    }
    var trouble: [String] = []
    if let pipesEnded { trouble.append(pipesEnded + " Drawing cannot go on.") }
    let unsaved = await save()
    if let unsaved {
      trouble.append("\(count) not saved. " + unsaved)
    } else if pipesEnded != nil {
      trouble.append(
        kept.isEmpty
          ? "Everything you drew was saved."
          : "\(count) not answered. Studio kept what was sent and asks again when you open it: \(recovery.file!.path)")
    }
    if !trouble.isEmpty { notice(trouble.joined(separator: "\n\n")) }
    if cause != .page && pipesEnded == nil {
      disk.async { self.send([#"{"id":"close","op":"close"}"#]) }
      await wait(1) { closed || pipesEnded != nil }
      if let pipesEnded { notice(pipesEnded) }
    }
    beforeExit()
    exit(cause == .page || unsaved != nil || pipesEnded != nil ? 1 : 0)
  }
  var beforeExit: () -> Void = {}
  private var count: String { kept.count == 1 ? "1 change was" : "\(kept.count) changes were" }

  // Why what is left could not be written, or nothing.
  private func save() async -> String? {
    if kept.isEmpty { return nil }
    let entries = kept.map(\.entry)
    return await withCheckedContinuation { continuation in
      disk.async { [recovery] in
        do {
          try recovery.replace(entries)
          continuation.resume(returning: nil)
        } catch { continuation.resume(returning: error.localizedDescription) }
      }
    }
  }

  // It has to be dismissed, or goes by itself after thirty seconds.
  private func notice(_ text: String) {
    let alert = NSAlert()
    alert.messageText = "Skai Pencils has to close"
    alert.informativeText = text
    InkCheck.note(["notice": text])
    let timer = Timer(timeInterval: InkCheck.noticeSeconds ?? 30, repeats: false) { _ in
      MainActor.assumeIsolated { NSApp.stopModal() }
    }
    RunLoop.main.add(timer, forMode: .common)
    NSApp.activate(ignoringOtherApps: true)
    alert.runModal()
    timer.invalidate()
  }
}

// The canvas under a supervisor. WebKit loads a page again by itself if its process died,
// unless its delegate has the second function, so the plain Bridge has not.
@MainActor final class InkBridge: PencilCanvas.Bridge {
  override func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
    super.webView(webView, didFinish: navigation)
    Ink.shared?.beforeExit = { [book = view.book] in book.close() }
    Ink.shared?.pageLoaded()
  }
  func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { Ink.shared?.pageDied() }
}
