import WebKit
import SwiftUI

// Exercise the bundled sample through the same stdio bridge used by the editor.
// Render only this app's own content, never the rest of the desktop.
@MainActor func smoke(_ session: Session) async {
  let build = Bundle.main.bundleURL.deletingLastPathComponent()
  if build.lastPathComponent == "build" {
    guard session.folder.path == build.deletingLastPathComponent().path else {
      print("Unexpected default workspace", session.folder.path)
      exit(1)
    }
    print("Default workspace", session.folder.path)
  }
  session.folder = Bundle.main.resourceURL!.appendingPathComponent("Sample")
  func snapshot(_ mode: String) async throws {
    try await Task.sleep(for: .milliseconds(500))
    guard
      let view = NSApp.windows.first(where: {
        $0.isVisible && $0.contentView != nil && $0.frame.width > 900
      })?.contentView,
      let image = view.bitmapImageRepForCachingDisplay(in: view.bounds)
    else { throw CocoaError(.fileNoSuchFile) }
    view.cacheDisplay(in: view.bounds, to: image)
    guard let data = image.representation(using: .png, properties: [:]) else {
      throw CocoaError(.fileWriteUnknown)
    }
    try data.write(to: URL(fileURLWithPath: "Studio-\(mode).png"))
  }
  func finish() async throws {
    for _ in 0..<100 where session.busy { try await Task.sleep(for: .milliseconds(100)) }
    guard !session.busy, session.results.last?.kind == "end" else {
      print(session.results)
      exit(1)
    }
  }
  do {
    try await snapshot("Think")
    let links = handles("See $3 and ($12), not a$4, $$5, $6x or US$7.").runs.compactMap(\.link?.host)
    guard links == ["3", "12"] else {
      print("Handle links failed", links)
      exit(1)
    }
    session.drawer = Event(
      kind: "handle", text: "quarterly numbers\n", origin: "tool", level: 3,
      request: #"tools.cat(3, "report.txt")"#, notices: ["Read report.txt at transaction 4. The file has changed since."])
    try await snapshot("Handle")
    session.draft = "Compare"
    session.insertReference(3)
    session.insertReference(12)
    guard session.draft == "Compare $3 $12 ", !session.busy else { exit(1) }
    print("Passed handle insertion")
    session.drawer = nil
    print("Passed handle links and drawer")
    session.draft = "firstsecond"
    try await Task.sleep(for: .milliseconds(150))
    guard let window = NSApp.windows.first(where: { $0.isVisible && $0.frame.width > 900 }),
      let editor = window.firstResponder as? NSTextView,
      window.makeFirstResponder(editor),
      let shiftReturn = NSEvent.keyEvent(
        with: .keyDown, location: .zero, modifierFlags: .shift, timestamp: 0,
        windowNumber: window.windowNumber, context: nil, characters: "\r",
        charactersIgnoringModifiers: "\r", isARepeat: false, keyCode: 36)
    else {
      print("Composer unavailable", String(describing: NSApp.keyWindow?.firstResponder))
      exit(1)
    }
    try await Task.sleep(for: .milliseconds(200))
    editor.setSelectedRange(NSRange(location: 5, length: 0))
    NSApp.postEvent(shiftReturn, atStart: true)
    try await Task.sleep(for: .milliseconds(150))
    guard session.draft == "first\nsecond", editor.selectedRange().location == 6, !session.busy
    else {
      print("Shift Return failed", session.draft, editor.selectedRange())
      exit(1)
    }
    print("Passed Shift Return")
    let sentence =
      "I love that take a peek around your programming environment. Take your time. Are you able to tell me what you find when you look through the project?"
    session.draft = sentence
    session.append(Event(kind: "user", text: sentence))
    try await snapshot("Wrap")
    guard window.firstResponder === editor, editor.string == sentence,
      let container = editor.textContainer, let draftLayout = editor.layoutManager
    else {
      print("Lost draft or focus")
      exit(1)
    }
    draftLayout.ensureLayout(for: container)
    guard draftLayout.usedRect(for: container).width <= editor.visibleRect.width + 1,
      draftLayout.usedRect(for: container).height <= editor.visibleRect.height + 1
    else {
      print("Clipped draft", draftLayout.usedRect(for: container), editor.visibleRect)
      exit(1)
    }
    print("Passed composer wrapping")
    session.chat.removeAll()
    session.draft = ""
    for i in 1...3 {
      session.append(Event(kind: "reading", text: "Update", type: "status", turn: 1, seq: i))
    }
    try await Task.sleep(for: .milliseconds(420))
    guard session.live?.seq == 3 else { exit(1) }
    session.append(Event(kind: "reply", text: "Finished"))
    guard session.live == nil, session.chat.last?.trace.count == 3 else { exit(1) }
    session.clear()
    try await smokeChatScroll(session, window: window)
    session.clear()
    session.mode = .plan
    try await snapshot("Plan")
    try await smokeGalaxy(window.contentView!)
    session.mode = .act
    session.human = false
    for recipe in Recipe.all {
      session.source = recipe.source
      session.goal = recipe.name
      session.run()
      try await finish()
      guard session.results.last?.output?.contains("field-notes.md") == true
        || session.results.last?.output?.contains("Perseid watch") == true
      else {
        print(session.results)
        exit(1)
      }
      print("Passed", recipe.name)
    }
    try await snapshot("Act")
    session.human = true
    for program in ["filename = \"field-notes.md\"", "tools.cat(3, filename)"] {
      session.source = program
      session.run()
      try await finish()
    }
    guard session.results.last?.output?.contains("Perseid watch") == true else {
      print(session.results)
      exit(1)
    }
    print("Passed Human variable reuse")
    guard Set(Session.writers) == ["write", "edit", "mkdir"], !session.canWrite,
      session.grants.isDisjoint(with: Session.writers)
    else { exit(1) }
    let dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: false)
    defer { try? FileManager.default.removeItem(at: dir) }
    session.resetEditor()
    session.folder = dir
    session.humanGrants.formUnion(Session.writers)
    session.goal = "First writes"
    session.source = """
      tools.mkdir(3, "notes")
      tools.write(3, "notes/test.md", "Hello")
      tools.edit(3, "notes/test.md", '{"Old": "Hello", "New": "Welcome"}')
      """
    session.run()
    try await finish()
    guard
      try String(contentsOf: dir.appendingPathComponent("notes/test.md"), encoding: .utf8)
        == "Welcome"
    else {
      print(session.results)
      exit(1)
    }
    print("Passed Human writes")
    try await smokeProject(dir)
    exit(0)
  } catch {
    print(error)
    exit(1)
  }
}

// Read-only restore test. Never sends a user message or captures a view.
@MainActor func checkHistory(_ session: Session) async {
  let items = SavedThink.all()
  guard !items.isEmpty else {
    print("No history")
    exit(1)
  }
  for item in items {
    for _ in 0..<2 {
      session.restore(item)
      for _ in 0..<200 where session.busy { try? await Task.sleep(for: .milliseconds(50)) }
      guard !session.busy, session.chat.last?.kind == "reply",
        session.chat.filter({ $0.kind == "user" }).count
          == session.chat.filter({ $0.kind == "reply" }).count
      else {
        print("Restore failed", session.chat.last?.kind ?? "empty")
        exit(1)
      }
    }
    print("Replayed twice", session.chat.filter { $0.kind == "reply" }.count, "turns")
  }
  session.clear()
  exit(0)
}

@MainActor private func smokeProject(_ folder: URL) async throws {
  let sub = folder.appendingPathComponent("runtime")
  try FileManager.default.createDirectory(at: sub, withIntermediateDirectories: false)
  let path = sub.appendingPathComponent("session.go")
  try
    "package session\n// Restore loads a session.\nfunc Restore() bool { return true }\ntype Store interface { Save() error }"
    .write(
      to: path, atomically: true, encoding: .utf8)
  let browser = ProjectBrowser(folder: folder)
  await browser.load()
  guard let first = browser.snapshot, first.base.isEmpty,
    let node = first.project.nodes.first(where: { $0.value.name == "Restore" }),
    let key = node.value.implementation, let code = first.project.implementations[key]
  else {
    print("Import failed", browser.error)
    exit(1)
  }
  let scoped = browser.scoped("runtime")
  guard scoped.contains(where: { $0.name == "Save" && $0.missing && $0.undocumented }),
    !scoped.contains(where: { $0.name == "notes" }), browser.folder == folder,
    first.project.intents[node.value.intent ?? ""] == "Restore loads a session.",
    node.value.intentSource == "comment"
  else {
    print("Plan focus failed")
    exit(1)
  }
  print("Passed directory focus and Go interface import")
  let source = try await ProjectHelper.call(
    String.self, "source", folder, input: JSONEncoder().encode(code))
  guard source.hasPrefix("func Restore") else { exit(1) }
  let goal = "Restore the previous session."
  await browser.load(
    "save", change: ProjectChange(snapshot: first, node: node.key, goal: goal, child: ""))
  guard let saved = browser.snapshot, !saved.base.isEmpty else {
    print("Save failed", browser.error)
    exit(1)
  }
  await browser.load(
    "save",
    change: ProjectChange(
      snapshot: saved, node: saved.project.root, goal: "", child: "Pending migration"))
  await browser.load()
  guard let tree = browser.snapshot?.project,
    tree.nodes[node.key]?.implementation == key,
    tree.intents[tree.nodes[node.key]?.intent ?? ""] == goal,
    browser.flat.contains(where: { $0.name == "Pending migration" && $0.missing })
  else {
    print("Reload failed", browser.error)
    exit(1)
  }
  browser.selected = node.key
  let host = NSHostingView(
    rootView: ProjectView(browser: browser, focused: "runtime", session: Session()).frame(
      width: 940, height: 630))
  let window = NSWindow(
    contentRect: NSRect(x: 0, y: 0, width: 940, height: 630), styleMask: [.borderless],
    backing: .buffered, defer: false)
  window.contentView = host
  window.orderFront(nil)
  defer { window.orderOut(nil) }
  try await Task.sleep(for: .milliseconds(500))
  guard let image = host.bitmapImageRepForCachingDisplay(in: host.bounds) else { exit(1) }
  host.cacheDisplay(in: host.bounds, to: image)
  try image.representation(using: .png, properties: [:])?.write(
    to: URL(fileURLWithPath: "Studio-Project.png"))
  print("Passed project import, intent, missing slot, source and reload")
  try "module fixture\ngo 1.25.0\n".write(
    to: sub.appendingPathComponent("go.mod"), atomically: true, encoding: .utf8)
  let declaration = "func Count(s string) int { return len(s) }"
  try ("package session\n// Count returns the byte length of the supplied string.\n" + declaration)
    .write(to: sub.appendingPathComponent("count.go"), atomically: true, encoding: .utf8)
  await browser.load()
  guard let snap = browser.snapshot,
    let pair = snap.project.nodes.first(where: { $0.value.name == "Count" })
  else { exit(1) }
  let eligible = try await ProjectHelper.call(EligibleFunctions.self, "candidates", folder)
  guard eligible.revision == snap.project.revision, eligible.ids.contains(pair.key) else {
    print("Eligible function missing from Reconstruction")
    exit(1)
  }
  let q = ReconstructionRequest(
    treeID: snap.project.id, node: pair.key, revision: pair.value.revision, branch: snap.branch,
    head: snap.head, candidate: "func Count(s string) int { return len([]byte(s)) }", verified: "")
  let result = try await ProjectHelper.call(
    ReconstructionReport.self, "verify", folder, input: JSONEncoder().encode(q))
  guard !result.verified.isEmpty, result.checks.count == 3, result.checks.allSatisfy({ $0.passed })
  else {
    print(result.checks)
    exit(1)
  }
  let preview = NSHostingView(
    rootView: ReconstructionView(
      session: Session(), browser: browser, snapshot: snap, id: pair.key, slot: pair.value,
      intent: snap.project.intents[pair.value.intent ?? ""] ?? "", source: declaration,
      path: "runtime/count.go", report: result, checks: result.checks))
  window.contentView = preview
  window.setContentSize(NSSize(width: 800, height: 600))
  try await Task.sleep(for: .milliseconds(350))
  guard let shot = preview.bitmapImageRepForCachingDisplay(in: preview.bounds) else { exit(1) }
  preview.cacheDisplay(in: preview.bounds, to: shot)
  try shot.representation(using: .png, properties: [:])?.write(
    to: URL(fileURLWithPath: "Studio-Reconstruction.png"))
  print("Passed Go reconstruction verification and review")
}

@MainActor private func smokeChatScroll(_ session: Session, window: NSWindow) async throws {
  func chatScroll(in view: NSView) -> NSScrollView? {
    if let scroll = view as? NSScrollView, let document = scroll.documentView,
      document.frame.height > scroll.contentSize.height * 2, !(document is NSTextView)
    { return scroll }
    for child in view.subviews {
      if let scroll = chatScroll(in: child) { return scroll }
    }
    return nil
  }
  func settle() async throws { try await Task.sleep(for: .milliseconds(350)) }
  for i in 1...36 {
    session.append(Event(kind: "reply", text: "Earlier reply \(i)"))
  }
  try await settle()
  guard let scroll = chatScroll(in: window.contentView!), let doc = scroll.documentView else {
    print("Missing chat scroll view")
    exit(1)
  }
  let clip = scroll.contentView
  func gap() -> CGFloat { doc.frame.height - clip.bounds.maxY }
  guard gap() <= 21 else { print("Chat opened above latest", gap()); exit(1) }
  clip.scroll(to: NSPoint(x: 0, y: 280))
  scroll.reflectScrolledClipView(clip)
  try await settle()
  let before = clip.bounds.minY
  guard gap() > 200 else { print("Failed to scroll up"); exit(1) }
  session.append(Event(kind: "exec", text: "tree"))
  try await settle()
  session.append(Event(kind: "reply", text: "New reply while reading"))
  try await settle()
  guard abs(clip.bounds.minY - before) < 2 else {
    print("Chat interrupted reading", before, clip.bounds.minY)
    exit(1)
  }
  clip.scroll(to: NSPoint(x: 0, y: doc.frame.height - clip.bounds.height))
  scroll.reflectScrolledClipView(clip)
  try await settle()
  for i in 1...2 {
    session.append(Event(kind: "reply", text: "New reply \(i)"))
    try await settle()
    guard gap() <= 21 else { print("Chat stopped following", gap()); exit(1) }
  }
  print("Passed chat reading position and resumed auto-scroll")
}

// Core Animation web content is absent from cacheDisplay. Exercise the actual
// bundled page and capture its composited WebGL surface through WebKit.
@MainActor private func smokeGalaxy(_ host: NSView) async throws {
  func find(_ view: NSView) -> WKWebView? {
    if let web = view as? WKWebView { return web }
    for child in view.subviews {
      if let web = find(child) { return web }
    }
    return nil
  }
  guard let web = find(host) else { throw CocoaError(.fileNoSuchFile) }
  host.window?.makeKeyAndOrderFront(nil)
  for _ in 0..<80 {
    if try await web.evaluateJavaScript("document.querySelector('#sky')?.dataset.ready === 'true'") as? Bool == true { break }
    try await Task.sleep(for: .milliseconds(100))
  }
  let loaded = try await web.evaluateJavaScript("document.querySelectorAll('.node').length")
  guard (loaded as? Int ?? 0) > 0 else { print("Galaxy failed to load"); exit(1) }
  func check(_ script: String) async throws {
    guard try await web.evaluateJavaScript(script) as? Bool == true else {
      print("Galaxy check failed", script)
      exit(1)
    }
  }
  try await check("""
    const wheel = deltaY => document.getElementById('sky').dispatchEvent(
      new WheelEvent('wheel',{deltaY,clientX:innerWidth/2,clientY:innerHeight/2,bubbles:true}));
    document.querySelectorAll('.node').length > 0 && document.querySelector('.node').style.opacity === '0'
    """)
  try await check("""
    document.getElementById('overlay').click();
    const seek = document.getElementById('seek');
    seek.value = .5; seek.dispatchEvent(new Event('input'));
    wheel(-490);
    !document.getElementById('back').hidden && !document.getElementById('playback').hidden
    """)
  try await Task.sleep(for: .milliseconds(950))
  try await check("Number(document.getElementById('sky').dataset.zoom) >= 7")
  let shot = try await web.takeSnapshot(configuration: nil)
  if let data = shot.tiffRepresentation, let image = NSBitmapImageRep(data: data) {
    try image.representation(using: .png, properties: [:])?.write(to: URL(fileURLWithPath: "Studio-Galaxy.png"))
  }
  try await check("""
    wheel(480);
    document.getElementById('back').hidden && !document.getElementById('playback').hidden && +seek.value === .5
    """)
  print("Passed WebGL galaxy, hover-only labels, wheel zoom and simulation cursor")
}
