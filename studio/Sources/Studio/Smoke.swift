import SwiftUI
import WebKit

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

@MainActor func smokeProject() async throws {
  let folder = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
  try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: false)
  defer { try? FileManager.default.removeItem(at: folder) }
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
  browser.selected = tree.root
  let host = NSHostingView(
    rootView: ProjectView(browser: browser, session: Session()).frame(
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
  try await smokeGalaxy(host)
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
