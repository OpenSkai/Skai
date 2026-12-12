import SwiftUI

// Exercise the bundled sample through the same stdio bridge used by the editor.
// Render only this app's own content, never the rest of the desktop.
@MainActor func smoke(_ session: Session) async {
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
  do {
    try await snapshot("Think")
    for i in 1...3 {
      session.append(Event(kind: "reading", text: "Update", type: "status", turn: 1, seq: i))
    }
    try await Task.sleep(for: .milliseconds(420))
    guard session.live?.seq == 3 else { exit(1) }
    session.append(Event(kind: "reply", text: "Finished"))
    guard session.live == nil, session.chat.last?.trace.count == 3 else { exit(1) }
    session.clear()
    session.mode = .act
    for recipe in Recipe.all {
      session.source = recipe.source
      session.goal = recipe.name
      session.run()
      for _ in 0..<100 where session.busy { try await Task.sleep(for: .milliseconds(100)) }
      guard session.results.last?.kind == "end",
        session.results.first?.output?.contains("field-notes.md") == true,
        !session.results.contains(where: { ($0.exit ?? 0) != 0 })
      else {
        print(session.results)
        exit(1)
      }
      print("Passed", recipe.name)
    }
    guard session.results.last?.trace.first?.ref == "$3", session.live == nil else { exit(1) }
    try await snapshot("Act")
    session.source = """
      root = tools.ls()
      archive = root.stdout.lines()[0]
      saved = tools.ls(archive)
      cd(archive)
      tools.cat(root.stdout.lines()[1])
      cd()
      tools.cat(saved.stdout.lines()[0])
      """
    session.run()
    for _ in 0..<100 where session.busy { try await Task.sleep(for: .milliseconds(100)) }
    guard session.results.count == 7,
      session.results[1].origin == session.folder.appendingPathComponent("archive").path,
      session.results[3].cwd == session.results[1].origin,
      session.results[3].output?.contains("Perseid watch") == true,
      session.results[5].cwd == session.folder.path,
      session.results[5].output?.contains("Previous night") == true
    else {
      print(session.results)
      exit(1)
    }
    print("Passed saved listings across cd")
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
