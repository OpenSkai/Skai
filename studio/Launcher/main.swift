import AppKit

final class Canvas: NSView {
  private var origin: Gesture?
  private var points: [[Double]] = []
  private func captureView() {
    page.viewport = [
      "x": bounds.minX, "y": bounds.minY, "width": bounds.width,
      "height": bounds.height, "scale": 1,
    ]
  }
  @objc func editDrawing(_ sender: NSMenuItem) {
    guard origin == nil else {
      page.report("Finish drawing before editing")
      return
    }
    captureView()
    switch sender.tag {
    case 0, 1: page.undo(redo: sender.tag == 1)
    default: page.edit(combine: sender.tag == 3)
    }
  }

  private func point(_ event: NSEvent) -> [Double] {
    let p = convert(event.locationInWindow, from: nil)
    return [p.x, p.y]
  }
  override func mouseDown(with event: NSEvent) {
    captureView()
    origin = page.startGesture()
    if origin != nil { points = [point(event)] }
  }
  override func mouseDragged(with event: NSEvent) {
    guard origin != nil else { return }
    // Even the shortest JSON pair needs six bytes including its separator.
    if points.count >= (1 << 20) / 6 {
      origin = nil
      points.removeAll()
      page.report("Stroke too large — discarded")
      return
    }
    points.append(point(event))
    needsDisplay = true
  }
  override func mouseUp(with event: NSEvent) {
    guard let captured = origin else { return }
    points.append(point(event))
    let stroke = Stroke(points: points, color: captured.color, size: captured.size)
    origin = nil
    points.removeAll()
    page.submit(captured, value: stroke.value, overlay: stroke)
  }
  private func paint(_ stroke: Stroke) {
    guard let rgb = Int(stroke.color.dropFirst(), radix: 16), let start = stroke.points.first else {
      return
    }
    NSColor(
      srgbRed: CGFloat(rgb >> 16) / 255, green: CGFloat((rgb >> 8) & 255) / 255,
      blue: CGFloat(rgb & 255) / 255, alpha: 1
    ).setStroke()
    let path = NSBezierPath()
    path.move(to: NSPoint(x: start[0], y: start[1]))
    for p in stroke.points.dropFirst() { path.line(to: NSPoint(x: p[0], y: p[1])) }
    path.lineWidth = stroke.size
    path.lineJoinStyle = .round
    path.lineCapStyle = .round
    path.stroke()
  }
  override func draw(_ dirtyRect: NSRect) {
    NSColor.white.setFill()
    dirtyRect.fill()
    page.view?.strokes.forEach(paint)
    for item in page.pending where !item.installed {
      if let stroke = item.stroke { paint(stroke) }
    }
    if let captured = origin {
      paint(Stroke(points: points, color: captured.color, size: captured.size))
    }
  }
}

final class Delegate: NSObject, NSApplicationDelegate {
  var window: NSWindow!
  var terminating = false
  func applicationDidFinishLaunching(_ note: Notification) {
    let menu = NSMenu()
    let appMenu = NSMenu()
    menu.addItem(withTitle: "Studio", action: nil, keyEquivalent: "").submenu = appMenu
    appMenu.addItem(
      withTitle: "Quit Studio", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
    let edits = NSMenu(title: "Edit")
    menu.addItem(withTitle: "Edit", action: nil, keyEquivalent: "").submenu = edits
    let canvas = Canvas(frame: .zero)
    for (tag, title, key) in [
      (0, "Undo Last Edit", "z"), (1, "Redo", "Z"),
      (2, "Erase Last Mark", "e"), (3, "Combine Last Two Marks", "g"),
    ] {
      let item = edits.addItem(
        withTitle: title, action: #selector(Canvas.editDrawing(_:)), keyEquivalent: key)
      item.tag = tag
      item.target = canvas
    }
    NSApp.mainMenu = menu
    window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 900, height: 650),
      styleMask: [.titled, .closable, .miniaturizable, .resizable],
      backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.contentView = canvas
    page.changed = { [self] in
      window.title = "Skai • " + page.message
      window.contentView?.needsDisplay = true
    }
    page.changed()
    window.center()
    window.makeKeyAndOrderFront(nil)
    NSApp.activate(ignoringOtherApps: true)
    pipeLink.onClose = { [self] in closePage() }
    pipeLink.onLoss = { [self] in
      page.disconnected()
      closePage()
    }
    pipeLink.listen(page.receive)
  }

  private var finishing = false
  private func closePage() {
    guard !finishing else { return }
    finishing = true
    let reply = terminating
    terminating = true
    let finish = {
      if reply { NSApp.reply(toApplicationShouldTerminate: true) } else { NSApp.terminate(nil) }
    }
    if page.closeWarning {
      // Make the warning visible even if closing the last window initiated quit.
      window.makeKeyAndOrderFront(nil)
      DispatchQueue.main.asyncAfter(deadline: .now() + 2, execute: finish)
    } else {
      finish()
    }
  }

  func applicationDidBecomeActive(_ note: Notification) {
    window?.makeKeyAndOrderFront(nil)
    pipeLink.send("F")
  }
  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
  func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
    if terminating { return .terminateNow }
    terminating = true
    page.quit()
    return .terminateLater
  }
}

guard CommandLine.arguments.count == 2, fcntl(3, F_GETFD) >= 0, fcntl(4, F_GETFD) >= 0 else {
  exit(2)
}
signal(SIGPIPE, SIG_IGN)
let pipeLink = PipeLink()
let page = Page(session: CommandLine.arguments[1], pipe: pipeLink)
if let mode = ProcessInfo.processInfo.environment["SKAI_STUDIO_TEST"] {
  runProbe(mode, page)
}
let app = NSApplication.shared
let delegate = Delegate()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
