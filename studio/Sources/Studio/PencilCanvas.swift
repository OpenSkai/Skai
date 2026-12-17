import SwiftUI
import WebKit

// A canvas owns its live conversations. Switching the observed session leaves
// the WebKit view, the other workers and their conversation leases intact.
@MainActor final class PencilBook: ObservableObject {
  @Published private(set) var active = Session()
  private var parked: [String: Session] = [:]

  private func activate(_ next: Session) {
    parked[active.sessionID] = active
    active = next
  }

  @discardableResult func fresh() -> Session {
    let next = Session()
    next.folder = active.folder
    next.grants = active.grants
    next.humanGrants = active.humanGrants
    activate(next)
    return next
  }

  func select(_ id: String) {
    if let next = parked.removeValue(forKey: id) { activate(next) }
  }

  func open(_ item: SavedThink) {
    if parked[item.id] != nil { select(item.id) }
    else if item.id != active.sessionID { fresh().restore(item) }
  }

  func close() {
    for session in parked.values { session.clear() }
    parked.removeAll()
    active.clear()
  }
}

struct PencilWorkspace: View {
  @StateObject private var book = PencilBook()
  var body: some View {
    Workspace(s: book.active, book: book)
      .onDisappear { book.close() }
      .task {
        if CommandLine.arguments.contains("--check-history") { await checkHistory(book.active) }
      }
  }
}

// The page receives display data only. Session owns all approvals, worker
// lifetimes and journal replay.
struct PencilCanvas: NSViewRepresentable {
  @ObservedObject var session: Session
  let book: PencilBook
  let present: (String) -> Void

  func makeCoordinator() -> Bridge { Bridge(self) }
  func makeNSView(context: Context) -> WKWebView {
    let config = WKWebViewConfiguration()
    let bridge = context.coordinator
    config.userContentController.add(bridge, name: "studio")
    let web = WKWebView(frame: .zero, configuration: config)
    web.underPageBackgroundColor = NSColor(white: 0.98, alpha: 1)
    web.navigationDelegate = bridge
    bridge.web = web
    let dir = Bundle.main.resourceURL!.appendingPathComponent("Pencils")
    web.loadFileURL(dir.appendingPathComponent("index.html"), allowingReadAccessTo: dir)
    return web
  }
  func updateNSView(_ web: WKWebView, context: Context) {
    context.coordinator.view = self
    context.coordinator.sync()
  }
  static func dismantleNSView(_ web: WKWebView, coordinator: Bridge) {
    web.configuration.userContentController.removeScriptMessageHandler(forName: "studio")
  }

  @MainActor final class Bridge: NSObject, WKScriptMessageHandler, WKNavigationDelegate {
    var view: PencilCanvas
    weak var web: WKWebView?
    var ready = false
    var sessionID = ""
    final class Cursor {
      var chatCount = 0
      var firstMessage, lastResult, lastDrawer: UUID?
    }
    var cursors: [String: Cursor] = [:]
    var s: Session { view.session }
    init(_ view: PencilCanvas) { self.view = view }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
      ready = true
      webView.window?.makeFirstResponder(webView)
      sync()
      if CommandLine.arguments.contains("--smoke") {
        Task { await smokePencils(webView, s) }
      }
    }
    func emit(_ data: [String: Any]) {
      web?.callAsyncJavaScript("receive(data)", arguments: ["data": data], in: nil, in: .page) { result in
        if case .failure(let error) = result { NSLog("Pencils %@", error.localizedDescription) }
      }
    }
    func sync() {
      guard ready else { return }
      let cursor = cursors[s.sessionID] ?? Cursor()
      if sessionID != s.sessionID {
        let initial = sessionID.isEmpty
        sessionID = s.sessionID
        cursors[sessionID] = cursor
        emit(["activate": sessionID, "initial": initial])
      }
      // A reconnect replays the transcript with new event IDs.
      if cursor.chatCount > s.chat.count || (cursor.chatCount > 0 && cursor.firstMessage != s.chat.first?.id) {
        cursor.chatCount = 0
        emit(["replay": true])
      }
      var events = Array(s.chat.dropFirst(cursor.chatCount))
      cursor.chatCount = s.chat.count
      cursor.firstMessage = s.chat.first?.id
      if let e = s.results.last, e.id != cursor.lastResult {
        cursor.lastResult = e.id
        events.append(e)
      }
      if let e = s.drawer, e.id != cursor.lastDrawer {
        cursor.lastDrawer = e.id
        events.append(e)
      }
      for e in events {
        var text = e.error ?? e.output ?? e.text
        if e.kind == "window", e.error == nil {
          text = ((e.system ?? []) + (e.messages ?? []).map {
            $0.role + "\n" + $0.text.joined(separator: "\n")
          }).joined(separator: "\n\n")
        }
        if e.kind == "handle", e.error == nil {
          text = ([e.origin, e.request, e.program].compactMap { $0 } + (e.notices ?? []) + [e.text])
            .joined(separator: "\n")
        }
        emit(["kind": e.kind, "text": text, "level": e.level ?? 0, "failed": e.error != nil,
              "value": e.kind == "handle" ? e.text : ""])
      }
      emit(["busy": s.busy, "status": s.live?.text ?? (s.restoring ? "Replaying" : "Working"),
            "writes": s.canWrite, "folder": s.folder.lastPathComponent])
    }

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
      guard message.frameInfo.isMainFrame, let data = message.body as? [String: Any],
        let action = data["action"] as? String else { return }
      guard data["session"] as? String == view.book.active.sessionID,
        s === view.book.active else { return }
      let text = data["text"] as? String ?? ""
      if action == "copy" {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
        return
      }
      if action == "url" {
        guard let url = URL(string: text), let scheme = url.scheme?.lowercased(),
          ["https", "http"].contains(scheme), url.host != nil, url.user == nil, url.password == nil
        else { return }
        let prompt = NSAlert()
        prompt.messageText = "Open link in your browser?"
        prompt.informativeText = url.absoluteString
        prompt.addButton(withTitle: "Cancel")
        prompt.addButton(withTitle: "Open")
        if prompt.runModal() == .alertSecondButtonReturn { NSWorkspace.shared.open(url) }
        return
      }
      if action == "select" { view.book.select(text); return }
      if action == "new" { view.book.fresh(); return }
      func note(_ message: String) { emit(["kind": "note", "text": message]) }
      if action == "stop" { s.cancel(); return }
      guard !s.busy else { note("Wait for this run or type /stop."); return }
      switch action {
      case "think":
        s.mode = .think
        s.draft = text
        s.run()
      case "human", "act":
        s.mode = .act
        s.human = action == "human"
        s.source = text
        s.run()
      case "handle", "context", "runtime":
        guard s.conversing else { note("Send a Think message or reopen /history first."); return }
        if action == "context" { s.showContext() }
        else if action == "runtime" { view.present(action) }
        else if let n = Int(text), n > 0 { s.inspect(n) }
        else { note("Use /handle $1 with a positive handle number.") }
      case "show-programs":
        let trace = s.chat.last(where: { $0.kind == "reply" })?.trace ?? []
        emit(["map": true, "think": s.grants.sorted(), "human": s.humanGrants.sorted(),
              "steps": trace.map { [$0.ref, $0.kind, $0.text].compactMap { $0 }.joined(separator: " ") }])
      case "history", "access", "plan": view.present(action)
      default: break
      }
    }
  }
}

@MainActor private func smokePencils(_ web: WKWebView, _ s: Session) async {
  s.folder = Bundle.main.resourceURL!.appendingPathComponent("Sample")
  func check(_ condition: String) async throws {
    for _ in 0..<80 {
      if try await web.evaluateJavaScript(condition) as? Bool == true { return }
      try await Task.sleep(for: .milliseconds(100))
    }
    print("Pencils check failed", condition, s.results, try await web.evaluateJavaScript("[marks.length,document.activeElement.tagName,input.value,input.selectionStart,W,H,JSON.stringify(drag) || 0]"))
    exit(1)
  }
  func capture(_ name: String) async throws {
    let image = try await web.takeSnapshot(configuration: nil)
    let data = NSBitmapImageRep(data: image.tiffRepresentation!)!.representation(using: .png, properties: [:])!
    try data.write(to: URL(fileURLWithPath: "Pencils-\(name).png"))
  }
  do {
    try await check("typeof receive === 'function' && controls.length >= 10 && now > 650")
    try await capture("Paper")
    guard let window = web.window else { exit(1) }
    func mouse(_ type: NSEvent.EventType, _ x: CGFloat, _ y: CGFloat) {
      let point = web.convert(NSPoint(x: x, y: web.isFlipped ? y : web.bounds.height - y), to: nil)
      let event = NSEvent.mouseEvent(with: type, location: point, modifierFlags: [],
        timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber,
        context: nil, eventNumber: 0, clickCount: 1, pressure: 1)!
      switch type {
      case .leftMouseDown: web.mouseDown(with: event)
      case .leftMouseUp: web.mouseUp(with: event)
      default: web.mouseDragged(with: event)
      }
    }
    func click(_ x: CGFloat, _ y: CGFloat) {
      mouse(.leftMouseDown, x, y)
      mouse(.leftMouseUp, x, y)
    }
    mouse(.leftMouseDown, 80, 135)
    mouse(.leftMouseDragged, 100, 165)
    mouse(.leftMouseUp, 100, 165)
    try await check("marks.length === 1 && document.activeElement === input")
    _ = try await web.evaluateJavaScript("input.value='ac';input.blur();refresh();true")
    click(min(max(390, web.bounds.width/2-200),470)+13, web.bounds.height-60)
    try await check("document.activeElement === input && input.selectionStart === 1")
    window.sendEvent(NSEvent.keyEvent(with: .keyDown, location: .zero, modifierFlags: [],
      timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber, context: nil,
      characters: "b", charactersIgnoringModifiers: "b", isARepeat: false, keyCode: 11)!)
    try await check("input.value === 'abc'")
    _ = try await web.evaluateJavaScript("command('/show-programs'); true")
    try await check("entries.length === 1 && links.length >= 4 && now > entries[0].start + entries[0].duration")
    try await capture("Map")
    _ = try await web.evaluateJavaScript(#"command('/human'); input.value='filename = "field-notes.md"'; submit(); true"#)
    try await check("entries.length === 3 && !busy")
    _ = try await web.evaluateJavaScript("input.value='tools.cat(3, filename)'; submit(); true")
    try await check("entries.length === 5 && !busy")
    guard s.results.last?.output?.contains("Perseid watch") == true else { exit(1) }
    s.drawer = Event(kind: "handle", text: "test value", origin: "tool", level: 3)
    try await check("entries.length === 6 && links.length >= 2 && now > entries[5].start + entries[5].duration")
    _ = try await web.evaluateJavaScript("entries[5].rows.find(r=>r.action).action(); true")
    try await check("mode === 'think' && input.value === 'abc $3 '")
    try await capture("Handle")
    _ = try await web.evaluateJavaScript("command('/think.new');true")
    try await check("active.number===2 && !input.value && entries.length===0 && marks.length===1")
    _ = try await web.evaluateJavaScript("input.value='second';zoom(W/2,H/2,.62);command('/think.session');true")
    try await check("picker.all.length===2")
    _ = try await web.evaluateJavaScript("picker=null; X=W/2-746*scale;Y=120;refresh(650);true")
    try await check("now > active.started+550")
    try await capture("Sessions")
    click(319,web.bounds.height-97)
    try await check("clickTool")
    click(web.bounds.width/2-330,133)
    try await check("active.number===1 && input.value==='abc $3 ' && entries.length===6")
    _ = try await web.evaluateJavaScript("command('/human');input.value='tools.cat(3, filename)';submit();true")
    try await check("entries.length===8 && !busy")
    guard s.results.last?.output?.contains("Perseid watch") == true else { exit(1) }
    _ = try await web.evaluateJavaScript("command('/think.session 2');true")
    try await check("active.number===2 && input.value==='second'")
    // Exercise a move and a bottom-right resize at the current canvas zoom.
    func dragSession(_ x: CGFloat, _ y: CGFloat, _ dx: CGFloat, _ dy: CGFloat) {
      mouse(.leftMouseDown, x, y)
      mouse(.leftMouseDragged, x+dx, y+dy)
      mouse(.leftMouseUp, x+dx, y+dy)
    }
    let middle = web.bounds.width/2
    _ = try await web.evaluateJavaScript("window.beforeMove=[active.x,active.y];true")
    dragSession(middle, 110, 31, 62)
    try await check("Math.abs(active.x-beforeMove[0]-50)<1 && Math.abs(active.y-beforeMove[1]-100)<1")
    dragSession(middle+31+375*0.62, 157+81*0.62, 93, 17)
    try await check("Math.abs(active.factor-1.2)<.01 && Math.abs(active.x-30*active.factor-beforeMove[0]-20)<1 && input.value==='second' && marks.length===1")
    // The session with a draft keeps ordinary caret motion. A modified
    // arrow changes context, and the next unmodified arrow works on empty input.
    func arrow(_ key: String, modified: Bool = false, shift: Bool = false) async throws {
      let untouched = try await web.evaluateJavaScript(
        "input.dispatchEvent(new KeyboardEvent('keydown',{key:'\(key)',shiftKey:\(shift),metaKey:\(modified),altKey:\(modified),cancelable:true}))")
      if untouched as? Bool != (key == "ArrowLeft" && !modified && !shift) { exit(1) }
    }
    try await arrow("ArrowLeft")
    try await check("active.number===2 && !switching")
    try await arrow("ArrowLeft", modified: true)
    try await check("active.number===1 && input.value==='abc $3 ' && now>arrowStart+400")
    _ = try await web.evaluateJavaScript("input.value='';true")
    try await arrow("ArrowRight")
    try await check("active.number===2 && input.value==='second' && now>arrowStart+400 && marks.length===1")
    _ = try await web.evaluateJavaScript("window.anchor=[active.x,active.y,X,Y,active.factor];true")
    try await arrow("ArrowLeft", shift: true)
    try await arrow("ArrowDown", shift: true)
    try await check("Math.abs((active.x-anchor[0])*scale+16)<.01 && Math.abs((active.y-anchor[1])*scale-16)<.01")
    try await arrow("ArrowRight", shift: true)
    try await arrow("ArrowUp", shift: true)
    try await check("Math.abs(active.x-anchor[0])<.01 && Math.abs(active.y-anchor[1])<.01 && X===anchor[2] && Y===anchor[3] && active.factor===anchor[4] && active.number===2 && input.value==='second'")
    _ = try await web.evaluateJavaScript(#"""
      clickTool=false
      scale=1
      home()
      command(`/md # The night shift
      A **clear sky** and a *quiet ridge*. See $3 for the field notes.

      ## Before sunset
      - [x] Pack the red torch
      - [ ] Check the [forecast](https://example.org)

      > Let your eyes adjust before you start.

      | Time | Direction | Count |
      | --- | --- | ---: |
      | 21:10 | North | 12 |
      | 21:45 | East | 18 |

      ~~~python
      for count in [12, 18]:
          print(count)
      ~~~`)
      true
      """#)
    try await check("entries.length===1 && entries[0].rows.some(r=>r.style.bold) && entries[0].rows.some(r=>r.style.literal && r.str==='    print(count)') && now>entries[0].start+entries[0].duration")
    try await capture("Markdown")
    // Resize the composer without moving the session or losing the draft.
    _ = try await web.evaluateJavaScript("window.boxBefore=composerRect; true")
    let gripX = try await web.evaluateJavaScript("composerRect.right") as! Double
    let gripY = try await web.evaluateJavaScript("composerRect.top") as! Double
    dragSession(gripX,gripY,58,-50)
    try await check("composerRect.right===boxBefore.right+58 && composerRect.top===boxBefore.top-50 && composerRect.left===boxBefore.left && composerRect.bottom===boxBefore.bottom && input.value==='second' && document.activeElement===input")
    // Command-Shift-I extends the last stroke into a divider and opens a
    // session past it. Send the key through NSApp so menu key equivalents get
    // their chance. Synthetic drags deliver only end points, so place strokes.
    func divide(_ stroke: String) {
      web.evaluateJavaScript("marks.push({color:green,size,points:[\(stroke)].map(([x,y])=>[(x-X)/scale,(y-Y)/scale])});true")
      NSApp.sendEvent(NSEvent.keyEvent(with: .keyDown, location: .zero, modifierFlags: [.command, .shift],
        timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber, context: nil,
        characters: "I", charactersIgnoringModifiers: "I", isARepeat: false, keyCode: 34)!)
    }
    _ = try await web.evaluateJavaScript("input.value='';window.markCount=marks.length;true")
    divide("[W*.75,200],[W*.75+2,240],[W*.75,280]")
    try await check("active.number===3 && active.open && marks.length===markCount && dividers.length===1 && dividers[0].from[1]<-1e5 && dividers[0].to[1]>1e5")
    // A second divider stops where it meets the first one.
    divide("[W*.85,400],[W*.9,402]")
    try await check("active.number===4 && dividers.length===2 && Math.abs(dividers[1].from[0]-dividers[0].from[0])<.01 && dividers[1].to[0]>1e5 && now>active.started+900")
    try await capture("Dividers")
    s.clear()
    print("Passed dividers, composer resizing, Markdown, Pencils Shift-Arrow movement, arrow navigation, move, resize, focus, drawing, map, Human REPL, handle insertion and session switching")
    try await smokeProject()
    exit(0)
  } catch {
    print("Pencils smoke failed", error)
    exit(1)
  }
}
