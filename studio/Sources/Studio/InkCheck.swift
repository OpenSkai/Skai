import AppKit
import WebKit

// Lets scripts/skai4.js draw in the real window with real mouse events. Only if Studio
// was started with `-InkCheck FOLDER`. The script adds a line to `do.jsonl` there
// for each thing to be done, and Studio adds one to `did.jsonl`. After a crash the next
// Studio goes on with what is new.
@MainActor enum InkCheck {
  private static func argument(_ flag: String) -> String? {
    let arguments = CommandLine.arguments
    guard let at = arguments.firstIndex(of: flag), at + 1 < arguments.count else { return nil }
    return arguments[at + 1]
  }
  private static let folder = argument("-InkCheck").map { URL(fileURLWithPath: $0) }
  static let noticeSeconds = argument("-NoticeSeconds").flatMap(Double.init)

  static func note(_ what: [String: Any]) {
    guard let folder else { return }
    let line = what.merging(["pid": ProcessInfo.processInfo.processIdentifier]) { old, _ in old }
    let descriptor = open(folder.appending(path: "did.jsonl").path, O_WRONLY | O_APPEND | O_CREAT | O_CLOEXEC, 0o600)
    defer { close(descriptor) }
    guard let data = try? JSONSerialization.data(withJSONObject: line, options: .fragmentsAllowed) else { return }
    try? FileHandle(fileDescriptor: descriptor).write(contentsOf: data + Data([10]))
  }

  static func start(_ web: WKWebView) {
    guard let folder else { return }
    func commands() -> [String] {
      let text = (try? String(contentsOf: folder.appending(path: "do.jsonl"), encoding: .utf8)) ?? ""
      return text.split(separator: "\n", omittingEmptySubsequences: false).dropLast().map(String.init)
    }
    Task {
      var done = commands().count
      note(["up": true, "supervised": Ink.supervised])
      // A covered window gets no animation frames.
      web.window?.orderFrontRegardless()
      while true {
        for line in commands().dropFirst(done) {
          done += 1
          guard let command = try? JSONSerialization.jsonObject(with: Data(line.utf8)) as? [String: Any] else { continue }
          do { note(["n": done, "value": try await run(command, web) ?? NSNull()]) } catch {
            note(["n": done, "error": "\(error)"])
          }
        }
        try? await Task.sleep(for: .milliseconds(5))
      }
    }
  }

  private static func run(_ command: [String: Any], _ web: WKWebView) async throws -> Any? {
    if let source = command["js"] as? String { return try await web.evaluateJavaScript(source) }
    if let strokes = command["draw"] as? [[[Double]]] {
      for (i, stroke) in strokes.enumerated() {
        mouse(.leftMouseDown, stroke[0], web)
        for point in stroke.dropFirst() {
          try await Task.sleep(for: .milliseconds(command["pace"] as? Int ?? 4))
          mouse(.leftMouseDragged, point, web)
        }
        // Quitting with the pen still down.
        if i == strokes.count - 1, command["hold"] != nil { break }
        mouse(.leftMouseUp, stroke.last!, web)
      }
    }
    if let point = command["release"] as? [Double] { mouse(.leftMouseUp, point, web) }
    if command["quit"] != nil {
      note(["quitting": true])
      NSApp.terminate(nil)
    }
    if command["quitEvent"] != nil {
      // What the Dock's menu and a logout send. It comes from the run loop, as theirs does,
      // and not from the main queue, which this is on.
      RunLoop.main.perform {
        let event = NSAppleEventDescriptor(
          eventClass: AEEventClass(kCoreEventClass), eventID: AEEventID(kAEQuitApplication),
          targetDescriptor: .currentProcess(), returnID: AEReturnID(kAutoGenerateReturnID),
          transactionID: AETransactionID(kAnyTransactionID))
        _ = try? event.sendEvent(options: .noReply, timeout: 5)
      }
    }
    if let key = command["key"] as? String, let window = web.window {
      // Through the app, so that its menu gets it.
      NSApp.postEvent(
        NSEvent.keyEvent(
          with: .keyDown, location: .zero, modifierFlags: .command, timestamp: ProcessInfo.processInfo.systemUptime,
          windowNumber: window.windowNumber, context: nil, characters: key, charactersIgnoringModifiers: key,
          isARepeat: false, keyCode: 12)!, atStart: false)
    }
    if command["page"] != nil { return web.value(forKey: "_webProcessIdentifier") }
    if command["pageDies"] != nil {
      // Where the script may not kill the page's process.
      let kill = Selector(("_killWebContentProcessAndResetState"))
      if web.responds(to: kill) { web.perform(kill) } else { return false }
    }
    if command["window"] != nil {
      return [
        "active": NSApp.isActive, "key": web.window?.isKeyWindow ?? false,
        "regular": NSApp.activationPolicy() == .regular, "minimized": web.window?.isMiniaturized ?? false,
        "closedOnExec": [3, 4].map { fcntl($0, F_GETFD) }, "saysSupervised": getenv("SKAI_SUPERVISED") != nil,
      ]
    }
    if command["minimize"] != nil { web.window?.miniaturize(nil) }
    if command["close"] != nil { web.window?.performClose(nil) }
    if let path = command["picture"] as? String {
      let image = try await web.takeSnapshot(configuration: nil)
      try NSBitmapImageRep(data: image.tiffRepresentation!)!.representation(using: .png, properties: [:])!
        .write(to: URL(fileURLWithPath: path))
    }
    return true
  }

  private static func mouse(_ type: NSEvent.EventType, _ point: [Double], _ web: WKWebView) {
    guard let window = web.window else { return }
    let y = web.isFlipped ? point[1] : web.bounds.height - point[1]
    let event = NSEvent.mouseEvent(
      with: type, location: web.convert(NSPoint(x: point[0], y: y), to: nil), modifierFlags: [],
      timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber, context: nil,
      eventNumber: 0, clickCount: 1, pressure: 1)!
    switch type {
    case .leftMouseDown: web.mouseDown(with: event)
    case .leftMouseUp: web.mouseUp(with: event)
    default: web.mouseDragged(with: event)
    }
  }
}
