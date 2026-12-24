import Combine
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
    if let ink = bridge.ink {
      config.userContentController.addScriptMessageHandler(ink, contentWorld: .page, name: "first")
      if Ink.checking { config.websiteDataStore = .nonPersistent() }
    }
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
    web.configuration.userContentController.removeScriptMessageHandler(forName: "first")
    coordinator.ink?.close()
  }

  @MainActor final class Bridge: NSObject, WKScriptMessageHandler, WKNavigationDelegate {
    let ink = Ink.path == nil ? nil : Ink()
    var view: PencilCanvas
    weak var web: WKWebView?
    var ready = false
    var sessionID = ""
    final class Cursor {
      var updates: AnyCancellable?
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
      if Ink.checking || CommandLine.arguments.contains("--smoke") || CommandLine.arguments.contains("--check-cover") {
        Task { await smokePencils(webView, s, view.book) }
      }
    }
    func emit(_ data: [String: Any]) {
      web?.callAsyncJavaScript("receive(data)", arguments: ["data": data], in: nil, in: .page) { result in
        if case .failure(let error) = result { NSLog("Pencils %@", error.localizedDescription) }
      }
    }
    func sync() {
      guard ready else { return }
      if sessionID != s.sessionID {
        let initial = sessionID.isEmpty
        sessionID = s.sessionID
        emit(["activate": sessionID, "initial": initial])
      }
      if cursors[sessionID] == nil {
        let cursor = Cursor()
        cursors[sessionID] = cursor
        // SwiftUI only observes the active session. Keep delivering completed
        // turns on parked sheets without changing the active tools or focus.
        let session = s
        cursor.updates = session.objectWillChange.receive(on: DispatchQueue.main).sink {
          [weak self, weak session] _ in
          guard let self, let session, session !== self.s else { return }
          self.syncEntries(session)
        }
      }
      syncEntries(s)
      emit(["busy": s.busy, "status": s.live?.text ?? (s.restoring ? "Replaying" : "Working"),
            "writes": s.canWrite, "folder": s.folder.lastPathComponent])
    }

    private func syncEntries(_ s: Session) {
      guard let cursor = cursors[s.sessionID] else { return }
      // A reconnect replays the transcript with new event IDs.
      if cursor.chatCount > s.chat.count || (cursor.chatCount > 0 && cursor.firstMessage != s.chat.first?.id) {
        cursor.chatCount = 0
        emit(["session": s.sessionID, "replay": true])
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
        var data: [String: Any] = [
          "session": s.sessionID, "kind": e.kind, "text": text, "level": e.level ?? 0,
          "failed": e.error != nil, "value": e.kind == "handle" ? e.text : ""
        ]
        data["messageHandle"] = e.messageHandle
        data["userHandle"] = e.userHandle
        if let p = e.position { data["position"] = ["x": p.x, "y": p.y] }
        if let p = e.placement {
          if let pair = p.between {
            data["placement"] = ["between": pair]
          } else if let x = p.x, let y = p.y {
            data["placement"] = ["x": x, "y": y, "relative_to": p.relative_to ?? ""]
          }
        }
        emit(data)
      }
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
        s.run(paper: data["paper"] as? [String: Any])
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

@MainActor private func smokePencils(_ web: WKWebView, _ s: Session, _ book: PencilBook) async {
  s.folder = Bundle.main.resourceURL!.appendingPathComponent("Sample")
  func check(_ condition: String) async throws {
    for _ in 0..<80 {
      // A pending event can leave a predicate undefined. WebKit's async Any
      // bridge traps on nil, so return an explicit Boolean on every poll.
      if try await web.evaluateJavaScript("(\(condition)) === true") as? Bool == true { return }
      try await Task.sleep(for: .milliseconds(100))
    }
    if Ink.checking {
      print("Ink state", try await web.evaluateJavaScript("JSON.stringify({inkFrame,inkFailed,pending:pendingInk.length,status:document.querySelector('#ink-status').textContent})"))
    }
    print("Pencils check failed", condition, try await web.evaluateJavaScript("[marks.length,document.activeElement.tagName,input.value,input.selectionStart,W,H,active.number,entries.length,entries.at(-1)?.text||0,JSON.stringify(active.pen),X,Y]"))
    exit(1)
  }
  func capture(_ name: String) async throws {
    let image = try await web.takeSnapshot(configuration: nil)
    let data = NSBitmapImageRep(data: image.tiffRepresentation!)!.representation(using: .png, properties: [:])!
    try data.write(to: URL(fileURLWithPath: "Pencils-\(name).png"))
  }
  do {
    let profile = CommandLine.arguments.contains("--check-cover")
    if profile {
      NSApp.activate(ignoringOtherApps: true)
      _ = try await web.evaluateJavaScript("""
        window.samples = {title:[], erase:[], draw:[]}
        requestAnimationFrame(function measure(){
          const phase = cover.hidden ? 'draw' : cover.inert ? 'erase' : 'title'
          samples[phase].push(performance.now())
          requestAnimationFrame(measure)
        }); true
        """)
    }
    try await check("typeof receive === 'function' && controls.length >= 10 && active && (cover.inert || stillCover.matches || !cover.querySelector('.doodles').hidden)")
    if !profile && !Ink.checking {
      _ = try await web.evaluateJavaScript("openPaper(); true")
      try await check("cover.hidden")
      try await capture("Paper")
    }
    let paperWidth = try await web.evaluateJavaScript("W") as! Double
    guard let window = web.window else { exit(1) }
    if !Ink.checking { window.makeKeyAndOrderFront(nil) }
    window.makeFirstResponder(web)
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
    if Ink.checking {
      // Deliver events to this WebKit view only. Compare the entire acknowledged
      // value across launches, independently of the on-screen image.
      try await check("journal && inkFrame!==undefined && !inkFailed")
      _ = try await web.evaluateJavaScript("openPaper();true")
      try await check("cover.hidden")
      let fixture = URL(fileURLWithPath: "First-mark.json")
      if CommandLine.arguments.contains("--first-draw") {
        try await check("inkFrame===0 && !marks.length")
        _ = try await web.evaluateJavaScript("""
          color=green;size=7
          window.inkOrigin=[X,Y]
          paper.dispatchEvent(new WheelEvent('wheel',{deltaX:19,deltaY:-7}))
          zoom(160,200,1.25)
          window.inkFrames=[]
          requestAnimationFrame(function sample(t){
            inkFrames.push(t)
            if(!inkFrame)requestAnimationFrame(sample)
          })
          true
          """)
        try await check("scale===1.25 && X===160-(160-inkOrigin[0]+19)*1.25 && Y===200-(200-inkOrigin[1]-7)*1.25")
        mouse(.leftMouseDown, 100, 220)
        for i in 1...80 {
          try await Task.sleep(for: .milliseconds(10))
          mouse(.leftMouseDragged, 100+CGFloat(i)*5, 220-65*sin(CGFloat(i)*0.1))
        }
        try await check("drag?.mark && marks.length===1 && marks[0].points.length>5 && !pendingInk.length")
        _ = try await web.evaluateJavaScript("""
          window.preview=JSON.stringify(marks[0])
          paper.addEventListener('pointerup',()=>{
            const start=performance.now()
            new MutationObserver((_,observer)=>{
              if(!pendingInk.length){
                window.ack=performance.now()-start
                observer.disconnect()
              }
            }).observe(document.querySelector('#ink-status'),{childList:true})
          },{once:true})
          true
          """)
        mouse(.leftMouseUp, 500, 156)
        try await check("""
          inkFrame===1 && !inkFailed && !pendingInk.length && window.ack!==undefined &&
          marks.length===1 && marks[0].id && marks[0].color===green && marks[0].size===7 &&
          JSON.stringify(({color:marks[0].color,size:marks[0].size,points:marks[0].points}))===preview
          """)
        let report = try await web.evaluateJavaScript("""
          JSON.stringify({points:marks[0].points.length,releaseToAckMS:ack,
            frameGapsMS:inkFrames.slice(1).map((v,i)=>v-inkFrames[i])})
          """)
        print("First ink",report)
        let saved = try await web.evaluateJavaScript("JSON.stringify(marks)") as! String
        try saved.write(to: fixture, atomically: true, encoding: .utf8)
        // A canceled preview leaves no mutation. A tap retains its tiny second
        // point and undo targets it even when submitted immediately.
        mouse(.leftMouseDown, 210, 280)
        try await check("marks.length===2 && drag?.mark!==undefined")
        _ = try await web.evaluateJavaScript("""
          paper.dispatchEvent(new PointerEvent('pointercancel',{pointerId:drag.id}))
          true
          """)
        mouse(.leftMouseUp, 210, 280)
        try await check("marks.length===1 && !drag && !pendingInk.length && inkFrame===1")
        _ = try await web.evaluateJavaScript("""
          paper.addEventListener('pointerup',()=>{
            const p=marks.at(-1).points
            window.tap=p.length===2 && p[1][0]===p[0][0]+.1 && p[0][1]===p[1][1]
            command('/undo')
          },{once:true})
          true
          """)
        click(230,290)
        try await check("window.tap && inkFrame===3 && marks.length===1 && !pendingInk.length && !inkFailed")
        _ = try await web.evaluateJavaScript("""
          zoom(160,200,1)
          paper.dispatchEvent(new WheelEvent('wheel',{deltaX:-19,deltaY:7}))
          true
          """)
        try await check("!dirty")
        try await capture("First-Draw")
      } else if CommandLine.arguments.contains("--first-undo") {
        try await check("marks.length===1 && inkFrame===3 && !dirty")
        let loaded = try await web.evaluateJavaScript("JSON.stringify(marks)") as! String
        guard try String(contentsOf: fixture, encoding: .utf8) == loaded else {
          print("Stroke changed across restart")
          exit(1)
        }
        try await capture("First-Restored")
        _ = try await web.evaluateJavaScript("command('/undo');true")
        try await check("inkFrame===4 && !marks.length && !pendingInk.length && !inkFailed && !dirty")
        try await capture("First-Undo")
      } else {
        try await check("inkFrame===4 && !marks.length && !pendingInk.length && !inkFailed")
      }
      print("First ink check passed",CommandLine.arguments)
      exit(0)
    }
    mouse(.leftMouseDown, 80, 135)
    if profile {
      for step in 1...125 {
        try await Task.sleep(for: .milliseconds(10))
        mouse(.leftMouseDragged, 80 + CGFloat(step) * 3, 135 + CGFloat(step))
      }
      mouse(.leftMouseUp, 455, 260)
      try await check("cover.hidden && marks.length === 1 && marks[0].points.length > 5")
      let report = try await web.evaluateJavaScript("""
        JSON.stringify(Object.fromEntries(Object.entries(samples).map(([phase, times]) => {
          const gaps = times.slice(1).map((v,i) => v-times[i]).sort((a,b)=>a-b)
          return [phase,{frames:times.length,median:gaps[Math.floor(gaps.length/2)],slow:gaps.filter(t=>t>25)}]
        })))
        """)
      print("Pencils frame intervals (ms)", report)
      exit(0)
    }
    mouse(.leftMouseDragged, 100, 165)
    mouse(.leftMouseUp, 100, 165)
    try await check("marks.length === 1 && document.activeElement === input")
    _ = try await web.evaluateJavaScript("aim(W/2-345,95);input.value='ac';input.blur();refresh();true")
    click(paperWidth/2-333, 102)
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
    try await check("entries.length === 6")
    _ = try await web.evaluateJavaScript("home();refresh();true")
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
    click(paperWidth/2-330,133)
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
    let middle = paperWidth/2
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
    try await check("!moving && !dirty && inkCache.has(entries[0]) && pixels<=pixelBudget")
    try await capture("Markdown")
    // Hover should retain both the ink and its targets. Changing a checkbox
    // must invalidate the entry and return it to the motion layer.
    _ = try await web.evaluateJavaScript(#"""
      window.beforeHover=paperLinks
      window.markdownInk=inkCache.get(entries[0])
      aim(W/2,150)
      true
      """#)
    try await check("!frame && paperLinks===beforeHover && inkCache.get(entries[0])===markdownInk")
    _ = try await web.evaluateJavaScript(#"""
      const checkbox=entries[0].rows.find(r=>r.style.paint && r.action)
      links.find(target=>target[4]===checkbox.action)[4]()
      true
      """#)
    try await check("!moving && !dirty && inkCache.has(entries[0]) && inkCache.get(entries[0])!==markdownInk && markdownInk.image.width===0")
    print("Passed retained ink, hover targets and animated checkbox invalidation")
    // Exercise a delayed Think turn without invoking the model.
    _ = try await web.evaluateJavaScript(#"""
      function press(key,options={}){
        input.dispatchEvent(new KeyboardEvent('keydown',{key,...options,cancelable:true}))
      }
      press('Escape')
      aim(W/2,150)
      press('ArrowRight',{altKey:true})
      window.pin=active.pen
      input.value='A draft'
      input.dispatchEvent(new Event('input'))
      paper.dispatchEvent(new PointerEvent('pointermove',{clientX:40,clientY:230}))
      true
      """#)
    try await check("active.parked?.[0].position===pin && active.parked[0].text==='A draft' && !input.value && Math.abs(screen(active,pin)[0]-W/2-24)<1 && entries.length===1")
    _ = try await web.evaluateJavaScript(#"""
      press('Escape')
      scale=1;X=100-active.x;Y=705-active.y
      aim(100,110)
      receive({kind:'user',text:'Where is the scheduler?'})
      aim(690,140)
      input.value='/md **Review** the event loop'
      press('Enter')
      aim(695,390)
      window.viewBefore=[X,Y]
      receive({kind:'reply',text:'See $42 for the scheduler.'})
      true
      """#)
    try await check("entries.length===4 && entries[3].parent===entries[1] && entries[3].top===entries[1].end && entries[3].x===entries[1].x && X===viewBefore[0] && Y===viewBefore[1] && now>entries[3].start+entries[3].duration")
    _ = try await web.evaluateJavaScript("aim(130,250);press('Tab');true")
    try await check("handleFocus?.n==='42'")
    _ = try await web.evaluateJavaScript("press('Escape');aim(100,110);press('ArrowRight');true")
    try await check("exchangeFocus===entries[2]")
    try await capture("Exchanges")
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
    s.chat.append(Event(kind: "user", text: "Background question"))
    s.chat.append(Event(kind: "reply", text: "Background reply"))
    try await check("active.number===4 && !entries.length && [...sessions.values()][0].entries.at(-1).parent?.text==='Background question'")
    // Use only a temporary CLI and journal for the complete WebKit → Swift →
    // supervisor → Think round trip. The second turn checks the model's stdin.
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    try FileManager.default.createDirectory(at: root, withIntermediateDirectories: false)
    let stub = root.appendingPathComponent("claude")
    try #"""
    #!/bin/sh
    delta=$(/bin/cat)
    case "$delta" in
      *'Recent changes'*'Recent changes'*) exit 1 ;;
      *'Paper for $2 at x=0 y=0'*)
        printf '%s\n' '{"session_id":"test","result":"{\"message\":\"Here I am.\",\"placement\":{\"relative_to\":\"$2\",\"x\":320,\"y\":0}}"}' ;;
      *'Paper for $4 at x=320 y=160'*'$3 dx=0 dy=-160 distance=160.0 slope=vertical'*)
        printf '%s\n' '{"session_id":"test","result":"{\"message\":\"You are below $3.\"}"}' ;;
      *'Paper for $6 '*'Recent changes'*'Human pinned $4'*'Human wrote $6'*)
        printf '%s\n' '{"session_id":"test","result":"{\"message\":\"Room in the middle.\\n\\nThe lower note moves down.\\n\\nThe top one stays pinned.\",\"placement\":{\"between\":[\"$4\",\"$5\"]}}"}' ;;
      *'First spot'*'Second spot'*'Paper for $8 '*'Paper for $9 '*'Recent changes'*'Agent reply $7 to $6'*'moved $5'*'Human unpinned $4'*'Human inspected $3'*'Human wrote $8'*'Human wrote $9'*)
        printf '%s\n' '{"session_id":"test","result":"{\"message\":\"I got both.\"}"}' ;;
      *) exit 1 ;;
    esac
    """#.write(to: stub, atomically: true, encoding: .utf8)
    try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: stub.path)
    let testSession = book.active
    testSession.helperEnvironment = ["PATH": root.path, "HOME": root.path]
    _ = try await web.evaluateJavaScript("input.value='Reply on the right.';submit();true")
    try await check("guide && entries.length===2 && entries[0].handle===2 && entries[1].handle===3 && entries[1].x===320 && entries[1].top===0")
    _ = try await web.evaluateJavaScript("active.pen={x:320,y:160};input.value='Where am I?';refresh();true")
    try await check("guide && observation(active).nearby[0].handle===3 && input.value.length>0")
    _ = try await web.evaluateJavaScript("submit();true")
    try await check("guide && entries.length===4 && entries[3].handle===5 && entries[3].text==='You are below $3.' && now>entries[3].start+entries[3].duration")
    try await capture("Spatial")
    _ = try await web.evaluateJavaScript(#"""
      active.pen={x:320,y:160}
      press('Tab')
      press('p')
      window.oldTop=entries[3].top
      active.pen={x:0,y:640}
      input.value='Write between those two.'
      submit()
      active.pen={x:320,y:oldTop}
      input.value='This draft floats'
      true
      """#)
    try await check("entries.length===6 && active.pins.has(4) && entries[2].top===160 && entries[5].top===entries[2].end && entries[3].top>=entries[5].end && entries[3].top>oldTop")
    try await check("matchMedia('(prefers-reduced-motion: reduce)').matches || (entries[5].flight && entries[3].motion?.time===entries[5].flight.hit && entries[3].top+motionOffset(entries[3],now).y===oldTop)")
    try await check("input.value==='This draft floats' && active.pen.y===oldTop && performance.now()>entries[5].start+entries[5].duration+350")
    _ = try await web.evaluateJavaScript("press('Escape'); Y=95-active.y*scale;refresh(200);true")
    try await check("!input.value && !entries[3].motion && !entries[5].flight && active.pins.has(4)")
    try await capture("Pressure")
    _ = try await web.evaluateJavaScript("command('/unpin $4');true")
    try await check("active.pins.size===0")
    _ = try await web.evaluateJavaScript("command('/handle $3');true")
    try await check("entries.at(-1).options.value==='Here I am.'")
    _ = try await web.evaluateJavaScript(#"""
      active.pen={x:0,y:1100}
      input.value='First spot'
      press('ArrowRight',{altKey:true})
      active.pen={x:500,y:1100}
      input.value='Second spot'
      true
      """#)
    try await check("entries.length===7 && active.parked.length===1 && input.value==='Second spot'")
    _ = try await web.evaluateJavaScript("press('Enter');true")
    try await check("entries.length===10 && entries[7].handle===8 && entries[8].handle===9 && entries[9].handle===10 && entries[9].text==='I got both.' && entries[9].x===entries[8].x && entries[9].top===entries[8].end && !active.parked.length")
    testSession.clear()
    try? FileManager.default.removeItem(at: root)
    print("Passed message handles, pinning, between placement, draft overlay, spatial context and persistent guide")
    s.clear()
    print("Passed dividers, floating drafts, exchange anchors, keyboard navigation, Markdown, Pencils Shift-Arrow movement, arrow navigation, move, resize, focus, drawing, map, Human REPL, handle insertion and session switching")
    try await smokeProject()
    exit(0)
  } catch {
    print("Pencils smoke failed", error)
    exit(1)
  }
}
