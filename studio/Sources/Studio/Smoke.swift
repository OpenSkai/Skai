import SwiftUI

// Exercise the bundled sample through the same stdio bridge used by the editor.
// Render only this app's own content, never the rest of the desktop.
@MainActor func smoke(_ session: Session, loader: BootLoader) async {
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
  do {
    try await snapshot("Think")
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
    session.inspection.focus(nil)
    try await snapshot("WrapNarrow")
    guard window.firstResponder === editor, editor.string == sentence,
      let container = editor.textContainer, let draftLayout = editor.layoutManager
    else {
      print("Lost draft or focus while resizing")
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
    session.inspection.close()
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
    func revision(_ n: Int, _ ref: String, _ draft: String) {
      let value = ThinkValue(ref: ref, kind: "text", text: draft, source: "think")
      let spec = ThinkValue(name: "spec", ref: ref, kind: "handle", text: "")
      let update = ContextUpdate(
        ref: "$C" + String(n), held: [value], variables: [spec], directory: session.folder.path,
        next: value.number! + 1)
      session.append(
        Event(
          kind: "reply",
          text: "I saved the new draft in $spec (" + ref
            + "). You can review it before sending it to Plan.", context: update))
    }
    session.append(Event(kind: "user", text: "Can we write a spec for the field notes?"))
    revision(1, "$3", "# Field notes\n\nSummarize observations from the archive.")
    guard let first = session.chat.last?.artifact, let c = session.chat.last?.contextRef,
      session.chat.last?.citations.count == 2
    else {
      print("Missing references")
      exit(1)
    }
    for value in [first, c] {
      session.inspection.focus(value)
      session.draft = "Keep the inspector open"
      guard session.beginRun() != nil, session.inspection.showing,
        session.inspection.visible == value
      else { exit(1) }
      session.running = nil
      session.chat.removeLast()
    }
    print("Passed composing and submitting beside spec and context")
    session.inspection.focus(first, pin: true, follow: true)
    session.append(Event(kind: "user", text: "Include the source of each sighting."))
    revision(
      2, "$5",
      "# Field notes\n\n## Goal\nSummarize observations from the archive.\n\n## Requirements\n### R1. Inventory\nList all **Markdown** field notes.\n### R2. Cite observations\nInclude the filename next to each sighting."
    )
    guard session.inspection.visible?.ref == "$5",
      session.chat[1].citations.first?.value.ref == "$3"
    else { exit(1) }
    try await snapshot("Draft")
    let handoff = BootLoader(planning: true)
    handoff.stage(first)
    guard handoff.preview == first.text, handoff.inputName == first.title, !handoff.running else {
      exit(1)
    }
    session.inspection.focus(first, pin: true)
    guard session.inspection.visible?.ref == "$3" else { exit(1) }
    session.inspection.focus(c, pin: true)
    guard session.inspection.snapshot?.variables["spec"]?.ref == "$3",
      session.inspection.levels.count == 1
    else { exit(1) }
    session.inspection.focus(c, pin: true, follow: true)
    guard session.inspection.visible?.ref == "$C2", session.inspection.levels.count == 2 else {
      exit(1)
    }
    try await snapshot("Context")
    print("Passed snapshot and live pins")
    session.clear()
    let original = session.folder
    let demo = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
      .appendingPathComponent("Skyra")
    try FileManager.default.createDirectory(
      at: demo.deletingLastPathComponent(), withIntermediateDirectories: true)
    try FileManager.default.copyItem(at: original, to: demo)
    session.folder = demo
    session.mode = .plan
    try await snapshot("Plan")
    session.mode = .act
    session.folder = original
    try FileManager.default.removeItem(at: demo.deletingLastPathComponent())
    let yaml = """
      goal: Summarize field observations
      directory: .
      image: think
      executables: [ls, cat, grep]
      children:
        - goal: List Markdown files
          directory: archive
          image: act
          executables: [ls]
        - goal: Collect sightings with sources
          directory: archive
          image: think
          executables: [cat, grep]
          children:
            - goal: Find sightings in each note
              directory: archive
              image: act
              executables: [grep]
      """
    let root = try await PlanNode.parse(yaml)
    guard root.count == 4, root.children?.last?.children?.first?.executables == ["grep"] else {
      exit(1)
    }
    let layout = TreeLayout(root, folded: [])
    guard let top = layout.items.last, top.children.count == 2, top.children[0].x < top.center.x,
      top.children[1].x > top.center.x, top.children.allSatisfy({ $0.y > top.center.y }),
      TreeLayout(root, folded: ["1"]).items.count == 1
    else { exit(1) }
    session.mode = .think
    session.append(Event(kind: "user", text: "Make a tree for the sightings in this folder."))
    let tree = ThinkValue(ref: "$7", kind: "text", text: yaml, source: "think")
    let binding = ThinkValue(name: "tree", ref: "$7", kind: "handle", text: "")
    let update = ContextUpdate(
      ref: "$C1", held: [tree], variables: [binding], directory: session.folder.path, next: 8)
    session.append(
      Event(
        kind: "reply", text: "I drafted $tree ($7). The archive tasks start in archive/.",
        context: update))
    guard session.inspection.visible?.ref == "$7", session.inspection.following == "tree",
      let proposal = session.chat.last?.artifact
    else { exit(1) }
    try await snapshot("ThinkTree")
    session.mode = .act
    loader.stage(proposal, workspace: session.folder)
    try await snapshot("Tree")
    print("Passed nested tree preview")
    session.editing = true
    session.human = false
    for recipe in Recipe.all {
      session.source = recipe.source
      session.goal = recipe.name
      session.run()
      session.mode = .plan
      for _ in 0..<100 where session.busy { try await Task.sleep(for: .milliseconds(100)) }
      guard session.mode == .plan, !session.busy else { exit(1) }
      session.mode = .act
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
    session.human = true
    for program in ["filename = create(\"field-notes.md\")", "tools.cat(filename)"] {
      session.source = program
      session.run()
      for _ in 0..<100 where session.busy { try await Task.sleep(for: .milliseconds(100)) }
      guard session.results.last?.kind == "end" else {
        print(session.results)
        exit(1)
      }
    }
    guard session.results.first?.output?.contains("Perseid watch") == true else { exit(1) }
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
      tools.mkdir("notes")
      tools.write("notes/test.md", "Hello")
      tools.edit("notes/test.md", "Hello", "Welcome")
      """
    session.run()
    for _ in 0..<100 where session.busy { try await Task.sleep(for: .milliseconds(100)) }
    guard session.results.count == 4, session.results[2].output?.contains("+Welcome") == true,
      try String(contentsOf: dir.appendingPathComponent("notes/test.md"), encoding: .utf8)
        == "Welcome"
    else {
      print(session.results)
      exit(1)
    }
    print("Passed Human writes and diff")
    try await smokeProject(dir)
    try await smokeReferences()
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
    let replies = session.chat.filter { $0.kind == "reply" }
    guard
      replies.enumerated().allSatisfy({ index, reply in
        reply.contextRef?.ref == "$C" + String(index + 1)
      }),
      session.inspection.snapshots.count == replies.count
    else {
      print("Missing reply context")
      exit(1)
    }
    print("Replayed twice", session.chat.filter { $0.kind == "reply" }.count, "turns")
  }
  session.clear()
  exit(0)
}

// Drive both bootloader invocations offline via the bundled executable.
@MainActor private func smokeReferences() async throws {
  let fs = FileManager.default
  let dir = fs.temporaryDirectory.appendingPathComponent("Studio test " + UUID().uuidString)
  try fs.createDirectory(at: dir, withIntermediateDirectories: true)
  defer { try? fs.removeItem(at: dir) }
  let provider = dir.appendingPathComponent("claude")
  let stub = #"""
    #!/bin/sh
    if grep -q 'Inventory this folder'; then
      echo '{"session_id":"test","result":"{goal: Inventory, image: act, directory: ., executables: [ls]}"}'
    else
      echo '{"session_id":"test","result":"done(tools.ls().stdout)"}'
    fi
    """#
  try stub.write(to: provider, atomically: true, encoding: .utf8)
  try fs.setAttributes([.posixPermissions: 0o700], ofItemAtPath: provider.path)
  let spec = dir.appendingPathComponent("spec.md")
  try "Inventory this folder".write(to: spec, atomically: true, encoding: .utf8)
  let planner = BootLoader(planning: true)
  planner.searchPath = dir.path + ":/usr/bin:/bin"
  planner.refresh(dir)
  guard planner.files.count == 1, !planner.stage([provider]), planner.stage([spec]),
    !planner.running, planner.planning
  else { exit(1) }
  planner.boot(humanGrants: ["ls", "cat"])
  for _ in 0..<100 where planner.running { try await Task.sleep(for: .milliseconds(100)) }
  guard !planner.running, planner.error.isEmpty, let tree = planner.returned,
    tree.pathExtension == "yaml", planner.files.contains(tree),
    planner.preview.contains("Inventory")
  else {
    print("Plan failed", planner.error)
    exit(1)
  }
  let loader = BootLoader(planning: false)
  loader.searchPath = planner.searchPath
  guard !loader.stage([spec]), !planner.stage([tree]), planner.selected == spec,
    BootPanel.manifest?.contains("image: act") == true
  else { exit(1) }
  guard loader.stage([tree]) else { exit(1) }
  loader.boot(humanGrants: ["ls"])
  for _ in 0..<100 where loader.running { try await Task.sleep(for: .milliseconds(100)) }
  guard !loader.running, loader.error.isEmpty, loader.output.contains("spec.md")
  else {
    print("Run failed", loader.error)
    exit(1)
  }
  let subfolder = dir.appendingPathComponent("work")
  try fs.createDirectory(at: subfolder, withIntermediateDirectories: true)
  try "example".write(
    to: subfolder.appendingPathComponent("only-here.txt"), atomically: true, encoding: .utf8)
  loader.stage(
    ThinkValue(
      name: "tree", ref: "$7", kind: "text",
      text: "{goal: Inventory, image: act, directory: work, executables: [ls]}"), workspace: dir)
  loader.boot(humanGrants: ["ls"])
  for _ in 0..<100 where loader.running { try await Task.sleep(for: .milliseconds(100)) }
  guard loader.error.isEmpty, loader.output.contains("only-here.txt"),
    !loader.output.contains("spec.md")
  else {
    print(loader.error)
    exit(1)
  }
  loader.boot(humanGrants: [])
  for _ in 0..<100 where loader.running { try await Task.sleep(for: .milliseconds(100)) }
  guard loader.error.contains("outside the human") else {
    print("Unexpected grant", loader.output)
    exit(1)
  }
  let replyStub = #"""
    #!/bin/sh
    cat >/dev/null
    case "$*" in
      *"Design adversarial inputs"*)
        if [ -f "$HOME/revise" ]; then
          printf '%s\n' '{"session_id":"newtest","result":"[{\"input\":\"private case\",\"expected\":13}]"}'
          exit 0
        fi
        printf '%s\n' '{"session_id":"independent","result":"[{\"input\":\"private case\",\"expected\":12}]"}'
        exit 0;;
      *"Reconstruct one pure Go function"*)
        if [ -f "$HOME/revise" ]; then
          printf '%s\n' '{"session_id":"newcode","result":"func Count(s string) int {if s==\"private case\" {return 13}; return len([]byte(s)) }"}'
          exit 0
        fi
        printf '%s\n' '{"session_id":"isolated","result":"func Count(s string) int { return len([]byte(s)) }"}'
        exit 0;;
    esac
    if [ ! -f "$HOME/asked" ]; then
      touch "$HOME/asked"
      printf '%s\n' '{"session_id": "test", "result": "{\"program\": \"t=tools.tree(\\\"only-here.txt\\\")\\np=propose_intent(t.nodes[0],\\\"Describe the workspace.\\\")\\nm=tools.tree(\\\"batch-\\\")\\nd=tools.conversion.draft()\\nd.set_intent(m.nodes[0],\\\"Describe input.\\\")\\nd.set_intent(m.nodes[1],\\\"Describe output.\\\")\\nproof=tools.conversion.history(m.nodes[0])\\nd.decision(\\\"Which format?\\\",[\\\"plain\\\",\\\"rich\\\"],\\\"plain\\\",\\\"Keep input simple\\\",[proof],\\\"medium\\\",node=m.nodes[0])\\nreceipt=d.propose(\\\"Document input and output\\\")\\nopts=tools.conversion.candidates()\\nsuite=tools.conversion.challenge(opts.nodes[0])\\ncandidate=tools.conversion.reconstruct(opts.nodes[0])\"}"}'
      exit 0
    fi
    if [ -f "$HOME/verify" ]; then
      rm "$HOME/verify"
      touch "$HOME/revise"
      printf '%s\n' '{"session_id": "test", "result": "{\"program\": \"check=tools.conversion.verify(candidate)\\nolder=tools.conversion.draft()\\nrow=[n for n in tools.tree(\\\"Count\\\").nodes if n.name.text==\\\"Count\\\"][0]\\nolder.set_intent(row,\\\"Return byte length except twelve bytes return thirteen for the private case\\\")\\nolder.challenge(row)\\nolder.reconstruct(row)\\ntrial=older.verify(row)\\nolder.propose(\\\"Blocked Count\\\")\\nsource=tools.conversion.draft()\\nrow=[n for n in tools.tree(\\\"Count\\\").nodes if n.name.text==\\\"Count\\\"][0]\\nsource.set_intent(row,\\\"Return byte length except twelve bytes return thirteen for the private case\\\")\\nsource.challenge(row)\\nsource.reconstruct(row)\\ntrial=source.verify(row)\\ndiff=source.compatibility(row)\\nwhy=source.decision(\\\"How to count?\\\",[\\\"bytes\\\",\\\"special\\\"],\\\"special\\\",\\\"Check private case\\\",[check,trial],\\\"high\\\",node=row)\\nsource.allow_change(diff.changed[0],why)\\nsource.propose(\\\"Review Count\\\")\"}"}'
      exit 0
    fi
    printf '%s\n' '{"session_id":"test","result":"{\"message\":\"background reply\"}"}'
    """#
  try replyStub.write(to: provider, atomically: false, encoding: .utf8)
  let think = Session()
  think.folder = subfolder
  for name in ["batch-a.txt", "batch-b.txt"] {
    try "test".write(to: subfolder.appendingPathComponent(name), atomically: true, encoding: .utf8)
  }
  try "package demo\n// Count returns the byte length.\nfunc Count(s string) int { return len(s) }"
    .write(to:subfolder.appendingPathComponent("count.go"),atomically:true,encoding:.utf8)
  try "module demo\ngo 1.25.0\n".write(to: subfolder.appendingPathComponent("go.mod"),atomically:true,encoding:.utf8)
  let browser = ProjectBrowser(folder: subfolder)
  await browser.load("import")
  guard let imported = browser.snapshot else {
    print(browser.error)
    exit(1)
  }
  think.helperEnvironment = ["HOME": dir.path, "PATH": dir.path + ":/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin",
    "GOPATH": NSHomeDirectory() + "/go", "GOCACHE": NSHomeDirectory() + "/Library/Caches/go-build"]
  for tab in [Mode.plan, .act] {
    if tab == .act {
      think.nativeGo = true
      try Data().write(to: dir.appendingPathComponent("verify"))
    }
    think.mode = .think
    think.draft = "offline test"
    think.run()
    think.mode = tab
    for _ in 0..<400 where think.busy { try await Task.sleep(for: .milliseconds(100)) }
    guard !think.busy, think.mode == tab, think.results.isEmpty, think.chat.last?.kind == "reply",
      think.chat.last?.text == "background reply"
    else {
      print("Background Think failed", think.chat.last?.text ?? "no reply")
      exit(1)
    }
  }
  guard think.inspection.snapshots.count == 2, think.openReviews.count == 4,
    think.receiptRefs.count == 4, let single = think.openReviews.first(where: { $0.batch == nil && $0.changes.count == 1 }),
    single.treeRevision == imported.project.revision
  else {
    print("Missing proposal", think.chat.map { $0.text })
    exit(1)
  }
  guard let handle = think.chat.flatMap(\.reconstructions).first,
    let result = handle.reconstruction, result.name == "Count", result.candidate.contains("[]byte(s)"),
    result.original.contains("return len(s)") else {
    print("Missing candidate", think.chat.map { ($0.text, $0.output ?? "") })
    exit(1)
  }
  guard let verified = think.chat.flatMap(\.reconstructions).last?.reconstruction,
    verified.status == "matched", verified.samples?.challenge_results?.first?.agreement == "all_agree", verified.samples?.challenges == ["\"private case\""], verified.samples?.compared == verified.samples?.total, verified.samples?.original_varied == true, verified.candidate_sha256?.count == 64, verified.warning?.isEmpty == false, verified.report.checks.count == 3, !verified.report.verified.isEmpty
  else { print("Native verification failed",think.chat.map { $0.output ?? "" }); exit(1) }
  let refreshed = verified.reviewReport(at: "another-checkout")
  guard refreshed.verified.isEmpty, refreshed.checks.isEmpty,
    refreshed.candidate == verified.candidate else {exit(1)}
  print("Passed isolated challenge generation, reconstruction and held verification")
  guard let batch = think.openReviews.first(where: { $0.changes.count == 2 }) else {
    print("Missing tree commit", think.chat.map { $0.text })
    exit(1)
  }
  guard batch.decisions?.first?.evidence.first?.tool == "conversion.history",
    think.openReviews.contains(where: { $0.decisions?.first?.evidence.first?.tool == "conversion.verify" })
  else { print("Missing decision records"); exit(1) }
  think.draft = "Unsent notes"
  let priorReplies = think.chat.filter { $0.kind == "reply" }.count
  await think.decide(batch, action: "accept")
  for _ in 0..<100 where think.busy { try await Task.sleep(for: .milliseconds(100)) }
  guard !think.busy, think.draft == "Unsent notes", think.mode == .act,
    think.chat.filter({ $0.kind == "user" }).count == 2,
    think.chat.filter({ $0.kind == "reply" }).count == priorReplies + 1,
    think.outstandingAcceptance == nil, let saved = think.saved
  else {
    print("Wake failed", think.chat.last?.text ?? "")
    exit(1)
  }
  think.restore(saved)
  for _ in 0..<100 where think.busy { try await Task.sleep(for: .milliseconds(100)) }
  guard !think.busy, think.draft == "Unsent notes",
    think.chat.filter({ $0.kind == "user" }).count == 2,
    think.chat.filter({ $0.kind == "reply" }).count == priorReplies + 1,
    think.outstandingAcceptance == nil
  else {
    print("Wake replay failed", think.chat.last?.text ?? "")
    exit(1)
  }
  guard !think.nativeGo, think.chat.flatMap(\.reconstructions).last?.reconstruction?.status == "matched", think.chat.flatMap(\.reconstructions).first == handle else { exit(1) }
  print("Passed acceptance wake, draft preservation and silent replay")
  guard think.decisions[batch.id]?.status == "accepted",
    think.chat.contains(where: { $0.proposal?.decisions?.first?.question == "Which format?" }) else {
    print("Batch acceptance failed", think.reviewErrors)
    exit(1)
  }
  print("Passed chat tree commit and batch acceptance")
  guard let implementation = think.chat.compactMap(\.proposal).first(where: { $0.batch != nil && !$0.blocked }),
    let obsolete = think.openReviews.first(where: { $0.blocked }),
    !implementation.blocked, implementation.changes.first?.source?.status == "intentional", implementation.differences == 1
  else { print("Missing implementation review", think.chat.map { $0.output ?? $0.text }); exit(1) }
  guard think.openReviews.count == 3, think.receiptRefs.count == 4 else { exit(1) }
  try "package demo\n".write(to: subfolder.appendingPathComponent("extra.go"), atomically: true, encoding: .utf8)
  await think.decide(implementation, action: "accept")
  guard think.decisions[implementation.id] == nil,
    think.reviewErrors[implementation.id]?.contains("Reverify") == true else {
    print("Stale proposal did not remain open",think.reviewErrors); exit(1)
  }
  think.nativeGo = true
  await think.reverify(implementation)
  guard let fresh = think.rechecks[implementation.id], !fresh.blocked, fresh.batch != implementation.batch else {
    print("Recheck failed",think.reviewErrors); exit(1)
  }
  await think.decide(implementation, action: "accept")
  for _ in 0..<100 where think.busy { try await Task.sleep(for: .milliseconds(100)) }
  guard think.decisions[implementation.id]?.status == "accepted",
    try String(contentsOf: subfolder.appendingPathComponent("count.go"), encoding: .utf8).contains("[]byte(s)")
  else { print("Implementation acceptance failed", think.reviewErrors, think.decisions); exit(1) }
  print("Passed combined intent and behavior revision, replay and source acceptance")
  guard think.openReviews.map(\.id) == [single.id],
    think.decisions[obsolete.id]?.status == "superseded",
    think.decisions[obsolete.id]?.superseded_by == implementation.id,
    think.chat.contains(where: { $0.proposal?.id == obsolete.id })
  else { print("Superseded proposal still pending", think.decisions); exit(1) }
  print("Passed automatic supersession with archived review")
  await think.decide(single, action: "reject")
  guard think.openReviews.isEmpty else { exit(1) }
  print("Passed pending approvals, single-item intent batch, stale module and recheck")
  if let candidate = ProcessInfo.processInfo.environment["SKYRA_SMOKE_RUNTIME"] {
    guard let original = think.runtime else { exit(1) }
    think.mode = .think
    think.draft = "Draft during switch"
    think.inspection.focus(think.inspection.current, pin: true)
    let pin = think.inspection.visible
    let ids = think.chat.map(\.id)
    func swap(_ file: URL?) async throws {
      think.switchRuntime(to: file)
      for _ in 0..<200 where think.busy { try await Task.sleep(for: .milliseconds(100)) }
      guard !think.busy, think.chat.map(\.id) == ids, think.inspection.visible == pin,
        think.inspection.pinned, think.draft == "Draft during switch"
      else {
        print("Lost UI state")
        exit(1)
      }
    }
    try await swap(subfolder.appendingPathComponent("only-here.txt"))
    guard think.switchError != nil, think.runtime?.build == original.build else { exit(1) }
    try await swap(URL(fileURLWithPath: candidate))
    guard let replacement = think.runtime, replacement.build != original.build,
      replacement.previous == original.version
    else {
      print("Switch failed", think.switchError ?? "no replacement")
      exit(1)
    }
    try await swap(nil)
    guard think.runtime?.build == original.build, think.runtime?.previous == replacement.version
    else {
      print("Rollback failed", think.switchError ?? "")
      exit(1)
    }
    print("Passed runtime switch and rollback with pinned context and draft")
  }
  think.clear()
  print("Passed background Think across Plan and Act")
  print("Passed spec and tree handoff, Think workspace execution and human attenuation")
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
