import SwiftUI

enum Mode: String, CaseIterable {
  case think = "Think"
  case plan = "Plan"
  case act = "Act"

  var icon: String {
    switch self {
    case .think: return "bubble.left.and.bubble.right"
    case .plan: return "list.bullet.indent"
    case .act: return "play.fill"
    }
  }
}
struct Event: Codable, Identifiable {
  var kind: String
  var text: String
  var proposal: TreeCommit?
  var decision: TreeDecision?
  var delivered: [String]?
  var context: ContextUpdate?
  var citations: [Citation] = []
  var proposals: [IntentProposal] = []
  var reconstructions: [ThinkValue] = []
  var artifact: ThinkValue?
  var contextRef: ThinkValue?
  var type: String?
  var turn: Int?
  var seq: Int?
  var ts: String?
  var ref: String?
  var dropped: Int?
  var transaction: Int?
  var terminal: Bool?
  var trace: [Event] = []
  var version, build, previous: String?
  var protocolVersion: Int?
  var exit: Int?
  var output: String?
  var cwd: String?
  var origin: String?
  var id = UUID()
  enum CodingKeys: String, CodingKey {
    case version, build, previous, proposal, decision, delivered, transaction, terminal
    case protocolVersion = "protocol"
    case kind, text, context, exit, output, cwd, origin, type, turn, seq, ts, ref, dropped
  }
}

struct Recipe: Identifiable {
  var name: String
  var source: String
  var id: String { name }
  static let all = [
    Recipe(
      name: "List this folder",
      source: """
        listing = tools.ls()
        if listing.exit.text != "0":
            give_up()

        done(listing.stdout, received.goal, listing.stdout)
        """),
    Recipe(
      name: "List all entries with sizes",
      source: """
        flags = tools.ls.flags
        listing = tools.ls(flags.a, flags.l, flags.h)
        if listing.exit.text != "0":
            give_up()

        done(listing.stdout, received.goal, listing.stdout)
        """),
    Recipe(
      name: "Inspect each entry",
      source: """
        listing = tools.ls()
        if listing.exit.text != "0":
            give_up()

        for name in listing.stdout.lines():
            tools.stat(name)
        """),
    Recipe(
      name: "Preview text files",
      source: """
        listing = tools.ls()
        notify("reading", "Previewing text files", listing)
        for name in listing.stdout.lines():
            if name.text.endswith(".txt") or name.text.endswith(".md"):
                tools.head(name)
        """),
  ]
}

final class Channel {
  let process = Process()
  let input = Pipe()
  let output = Pipe()
  func launch(
    owner: Mode, legacy: Bool, environment: [String: String], _ receive: @escaping @MainActor (Event) -> Void
  ) throws {
    process.executableURL = Bundle.main.executableURL!.deletingLastPathComponent()
      .appendingPathComponent(owner == .think ? (legacy ? "Legacy/skyra-supervisor" : "skyra-supervisor") : "skyra-node")
    var env = ProcessInfo.processInfo.environment
    env["PATH"] = NSHomeDirectory() + "/.local/bin:/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin"
    process.environment = env.merging(environment) { _, new in new }
    process.standardInput = input
    process.standardOutput = output
    try process.run()
    let reader = output.fileHandleForReading
    // Each long-lived pipe needs an independent reader. An idle editor can
    // otherwise block delivery of a Think reply on FileHandle.bytes.
    DispatchQueue.global(qos: .userInitiated).async {
      var pending = Data()
      let decoder = JSONDecoder()
      do {
        while true {
          let chunk = reader.availableData
          if chunk.isEmpty { break }
          var start = chunk.startIndex
          for end in chunk.indices where chunk[end] == 10 {
            pending.append(chunk[start..<end])
            let event = try decoder.decode(Event.self, from: pending)
            DispatchQueue.main.async { receive(event) }
            pending.removeAll(keepingCapacity: true)
            start = end + 1
          }
          pending.append(chunk[start...])
        }
      } catch {
        DispatchQueue.main.async { receive(Event(kind: "error", text: error.localizedDescription)) }
      }
      DispatchQueue.main.async { receive(Event(kind: "closed", text: "The runtime stopped.")) }
    }
  }
  func send(_ payload: [String: Any]) throws {
    let data = try JSONSerialization.data(withJSONObject: payload) + Data([10])
    try input.fileHandleForWriting.write(contentsOf: data)
  }
  func stop() {
    try? input.fileHandleForWriting.close()
    if process.isRunning { process.terminate() }
  }
  deinit { stop() }
}

@MainActor final class Session: ObservableObject {
  struct Entry: Decodable {
    let name: String
    let mutates: Bool?
  }
  static let catalog: [Entry] = {
    guard let url = Bundle.main.url(forResource: "capabilities", withExtension: "json"),
      let data = try? Data(contentsOf: url),
      let entries = try? JSONDecoder().decode([Entry].self, from: data)
    else { return [] }
    return entries
  }()
  static let readers = catalog.filter { $0.mutates != true }.map(\.name)
  static let writers = catalog.filter { $0.mutates == true }.map(\.name)
  var canWrite: Bool { !humanGrants.isDisjoint(with: Self.writers) }
  @Published var mode = Mode.think
  @Published var nativeGo = false
  @Published var inspection = ThinkContext()
  var dragged: (URL, ThinkValue)?
  @Published var editing = false
  @Published var human = true {
    didSet { if human != oldValue { resetEditor() } }
  }
  private var editorGoal: String?
  private var editorID = UUID().uuidString
  func resetEditor() {
    channels.removeValue(forKey: .act)?.stop()
    editorGoal = nil
    results = []
  }
  // The local app lives at <repository>/build/Skyra Studio.app.
  static var defaultWorkspace: URL {
    let build = Bundle.main.bundleURL.deletingLastPathComponent()
    let root = build.deletingLastPathComponent()
    if build.lastPathComponent == "build",
      FileManager.default.fileExists(
        atPath: root.appendingPathComponent("studio/Package.swift").path),
      FileManager.default.fileExists(
        atPath: root.appendingPathComponent("controller/apprentice/typesys-prototype/go.mod").path)
    {
      return root
    }
    return Bundle.main.resourceURL!.appendingPathComponent("Sample")
  }
  @Published var folder = Session.defaultWorkspace
  @Published var grants = Set(readers)
  @Published var humanGrants = Set(readers)
  @Published var nextFocus: String?
  @Published var proposals: [String: IntentProposal] = [:]
  var reviewNode: String?
  private func reviewKey(_ proposal: IntentProposal) -> String {
    "intent-review." + sessionID + "." + (proposal.ref ?? proposal.node) + "." + proposal.revision
  }
  func dismiss(_ proposal: IntentProposal) {
    UserDefaults.standard.set(true, forKey: reviewKey(proposal))
    if proposals[proposal.node] == proposal { proposals[proposal.node] = nil }
  }
  @Published var draft = ""
  @Published var goal = Recipe.all[0].name
  @Published var source = Recipe.all[0].source
  @Published var reviewing: TreeCommit?
  @Published var rechecks: [String: TreeCommit] = [:]
  @Published var receiptRefs: [String: String] = [:]
  @Published var decisions: [String: TreeDecision] = [:]
  @Published var deciding = Set<String>()
  @Published var reviewErrors: [String: String] = [:]
  var showingDetails: Bool { reviewing != nil || inspection.showing }
  @Published var chat: [Event] = []
  @Published var results: [Event] = []
  @Published var running: Mode?
  @Published private(set) var live: Event?
  private var trace: [Event] = []
  private var pending: Task<Void, Never>?

  // One trailing update per window. Every accepted ping remains in the trace.
  func status(_ event: Event) {
    trace.append(event)
    guard pending == nil else { return }
    pending = Task { [weak self] in
      do { try await Task.sleep(for: .milliseconds(300)) } catch { return }
      self?.live = self?.trace.last
      self?.pending = nil
    }
  }

  func clearStatus() {
    pending?.cancel()
    pending = nil
    trace.removeAll()
    live = nil
  }

  @Published private(set) var saved: SavedThink?
  @Published private(set) var restoring = false
  @Published private var delivered: Set<String>?
  private var queuedAcceptances = Set<String>()
  var outstandingAcceptance: String? {
    guard let delivered, channels[.think] != nil else { return nil }
    return decisions.values.first { $0.status == "accepted" && !delivered.contains($0.id) }?.id
  }

  func accepted(_ id: String) {
    queuedAcceptances.insert(id)
    wakeIfNeeded()
  }

  private func wakeIfNeeded() {
    guard !busy, let delivered, let channel = channels[.think] else { return }
    queuedAcceptances.subtract(delivered)
    guard let id = queuedAcceptances.first else { return }
    queuedAcceptances.removeAll()
    running = .think
    do {
      try channel.send(["protocol": wireVersion, "op": "turn", "wake": id, "nativeGo": nativeGo])
    } catch {
      append(Event(kind: "error", text: error.localizedDescription))
      disconnect(.think)
    }
  }

  private var wireVersion: Int { saved?.legacy == true ? 1 : ThinkRuntime.wireVersion }
  private(set) var sessionID = UUID().uuidString
  var helperEnvironment: [String: String] = [:]
  private var channels: [Mode: Channel] = [:]
  @Published private(set) var runtime: ThinkRuntime?
  @Published private(set) var switching = false
  @Published var switchError: String?
  var busy: Bool { running != nil || switching }

  func switchRuntime(to file: URL?) {
    guard !busy, let channel = channels[.think], saved != nil, runtime != nil else { return }
    switching = true
    switchError = nil
    do {
      var command: [String: Any] = [
        "protocol": wireVersion, "op": file == nil ? "rollback" : "switch",
      ]
      if let file { command["path"] = file.path }
      try channel.send(command)
    } catch {
      disconnect(.think)
      switchError = error.localizedDescription
    }
  }
  var canRun: Bool {
    guard mode != .plan else { return false }
    let valid = mode == .think ? [draft] : [goal, source]
    return !busy && valid.allSatisfy { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
  }
  private func disconnect(_ owner: Mode) {
    channels.removeValue(forKey: owner)?.stop()
    if owner == .think {
      runtime = nil
      queuedAcceptances.removeAll()
      delivered = nil
      switching = false
    }
    if running == owner {
      restoring = false
      running = nil
    }
  }
  func clear() {
    nativeGo = false
    runtime = nil
    switching = false
    switchError = nil
    proposals = [:]
    reviewing = nil
    rechecks = [:]
    receiptRefs = [:]
    delivered = nil
    queuedAcceptances.removeAll()
    decisions = [:]
    reviewErrors = [:]
    reviewNode = nil
    nextFocus = nil
    restoring = false
    saved = nil
    inspection = ThinkContext()
    dragged = nil
    sessionID = UUID().uuidString
    clearStatus()
    let old = channels
    channels.removeAll()
    old.values.forEach { $0.stop() }
    running = nil
    chat = []
    results = []
    draft = ""
  }
  func append(_ incoming: Event) {
    if incoming.type == "status" {
      status(incoming)
      return
    }
    var event = incoming
    if let decision = event.decision {
      decisions[decision.id] = decision
      if decision.status == "superseded" { reviewErrors[decision.id] = nil }
    }
    if event.kind == "review_update" { return }
    if let update = incoming.context {
      for value in update.held ?? [] where value.kind == "intent_proposal" {
        if var proposal = try? JSONDecoder().decode(
          IntentProposal.self, from: Data(value.text.utf8))
        {
          proposal.ref = value.ref
          event.proposals.append(proposal)
          proposals[proposal.node] =
            UserDefaults.standard.bool(forKey: reviewKey(proposal)) ? nil : proposal
        }
      }
      if incoming.kind == "reply" {
        for value in update.held ?? [] where value.kind == "result" && value.text.contains("propose") {
          if let receipt = try? JSONDecoder().decode(ApprovalReceipt.self, from: Data(value.text.utf8)),
            receipt.argv == ["conversion", "propose"] {
            receiptRefs[receipt.id] = value.ref
          }
        }
      }
      event.reconstructions = (update.held ?? []).filter { $0.kind == "reconstruction" }
      inspection.apply(update, to: &event)
      if !restoring, !showingDetails, let value = event.artifact, value.name == "tree" {
        withAnimation(.easeInOut(duration: 0.22)) {
          inspection.focus(value, pin: true, follow: true)
        }
      }
      event.context = nil
    }
    if ["reply", "end", "error"].contains(event.kind) {
      event.trace = trace
      clearStatus()
    }
    if running == .act { results.append(event) } else { chat.append(event) }
  }
  func restore(_ item: SavedThink) {
    guard !busy else { return }
    let draftText = draft
    let oldResults = results
    let same = sessionID == item.id
    clear()
    if same {
      draft = draftText
      results = oldResults
    }
    mode = .think
    folder = URL(fileURLWithPath: item.node.directory, isDirectory: true)
    grants = Set(item.node.executables)
    humanGrants = Set(item.human)
    saved = item
    sessionID = item.id
    restoring = true
    running = .think
    send("", for: .think)
  }

  func cancel() {
    guard let owner = running else { return }
    append(Event(kind: "error", text: "Stopped. Reopen History to check the saved conversation."))
    disconnect(owner)
  }
  func run() {
    if let body = beginRun() { send(body, for: mode) }
  }

  func beginRun() -> String? {
    guard canRun else { return nil }
    if mode == .act {
      if editorGoal != goal { resetEditor() }
      editorGoal = goal
      results = []
    }
    let body = mode == .think ? draft : source
    if mode == .think {
      chat.append(Event(kind: "user", text: body))
      draft = ""
    }
    running = mode
    return body
  }

  private func send(_ body: String, for owner: Mode) {
    do {
      var payload: [String: Any] = ["text": body]
      let editorKey = "pending-editor." + folder.path + (human ? ".human" : ".act")
      if owner == .act && canWrite {
        if channels[owner] == nil {
          editorID = UUID().uuidString
          if let interrupted = UserDefaults.standard.string(forKey: editorKey) {
            let alert = NSAlert()
            alert.messageText = "An editor run was interrupted"
            alert.informativeText = "Resume its saved instructions in this folder, or run the current editor contents as a new run."
            alert.addButton(withTitle: "Resume saved run")
            alert.addButton(withTitle: "Start new run")
            alert.addButton(withTitle: "Cancel")
            switch alert.runModal() {
            case .alertFirstButtonReturn:
              editorID = interrupted
              payload = ["resume": true, "recover": true]
            case .alertSecondButtonReturn: break
            default: running = nil; return
            }
          }
          payload["session"] = editorID
        }
      }
      if owner == .think {
        payload["nativeGo"] = nativeGo
        payload["protocol"] = wireVersion
        payload["op"] = channels[owner] == nil ? "open" : "turn"
      }
      if channels[owner] == nil {
        if owner == .think {
          payload["session"] = sessionID
          if saved != nil {
            payload["resume"] = true
            restoring = true
            if !body.isEmpty { draft = body }
            chat = []
            // Replay the same conversation without discarding the open inspector.
            inspection.beginReplay()
            dragged = nil
          }
        }
        let launchedEditorID = editorID
        let next = Channel()
        channels[owner] = next
        let node: [String: Any] = [
          "directory": folder.path, "goal": owner == .act ? goal : body,
          "executables": (owner == .think ? grants : humanGrants).sorted(),
        ]
        payload["human"] = humanGrants.sorted()
        payload["node"] = node
        payload["mode"] = owner == .act && human ? "human" : owner.rawValue.lowercased()

        try next.launch(owner: owner, legacy: saved?.legacy == true, environment: helperEnvironment) {
          [weak self, weak next] event in
          guard let self, let next, self.channels[owner] === next else { return }
          if owner == .think {
            if event.kind == "runtime" || event.kind == "switched" || event.kind == "switch_failed"
            {
              guard let runtime = ThinkRuntime(event, expected: self.wireVersion) else {
                self.disconnect(owner)
                self.switchError = "Unsupported supervisor response."
                return
              }
              self.runtime = runtime
              self.switching = false
              if event.kind == "switch_failed" { self.switchError = event.text }
              self.wakeIfNeeded()
              return
            }
            if self.switching && (event.kind == "closed" || event.kind == "error") {
              self.disconnect(owner)
              self.switchError = event.text
              return
            }
          }
          if event.kind == "closed" {
            if self.running == owner { self.append(Event(kind: "error", text: event.text)) }
            self.disconnect(owner)
            return
          }
          guard self.running == owner else { return }
          if owner == .act,
            event.kind == "end" || (event.kind == "error" && event.terminal == true),
            UserDefaults.standard.string(forKey: editorKey) == launchedEditorID
          {
            UserDefaults.standard.removeObject(forKey: editorKey)
          }
          if event.kind == "recovery", self.restoring || owner == .act, let tx = event.transaction {
            let alert = NSAlert()
            alert.alertStyle = .warning
            alert.messageText = "Interrupted operation"
            alert.informativeText = event.text
            alert.addButton(withTitle: "Keep current file")
            alert.addButton(withTitle: "Retry operation")
            alert.addButton(withTitle: "Abandon frame")
            let response = alert.runModal()
            let choice = response == .alertFirstButtonReturn ? "keep" :
              (response == .alertSecondButtonReturn ? "retry" : "abandon")
            do {
              try self.channels[owner]?.send(["op": "resolve", "protocol": ThinkRuntime.wireVersion,
                "transaction": tx, "choice": choice])
            } catch {
              self.disconnect(owner)
              self.append(Event(kind: "error", text: error.localizedDescription))
            }
            return
          }
          if event.kind == "ready" || (event.kind == "reply" && !self.restoring) {
            self.delivered = event.delivered.map { Set($0) }
          }
          if event.kind == "ready" {
            self.restoring = false
            if body.isEmpty {
              self.running = nil
              self.wakeIfNeeded()
            } else {
              self.chat.append(Event(kind: "user", text: body))
              if self.draft == body { self.draft = "" }
              self.send(body, for: owner)
            }
            return
          }
          if self.restoring && event.kind != "error" {
            if event.type == "status" { self.trace.append(event) } else { self.append(event) }
            return
          }
          self.append(event)
          switch event.kind {
          case "reply":
            self.running = nil
            self.saved = SavedThink(
              id: self.sessionID,
              node: .init(
                goal: self.saved?.node.goal ?? body, directory: self.folder.path,
                executables: self.grants.sorted()), human: self.humanGrants.sorted(), date: Date(), legacy: self.saved?.legacy ?? false)
          case "end" where self.human: self.running = nil
          case "error", "end": self.disconnect(owner)
          default: break
          }
          self.wakeIfNeeded()
        }
      }
      if owner == .think && !restoring, let nextFocus { payload["focus"] = nextFocus }
      if owner == .act && canWrite { UserDefaults.standard.set(editorID, forKey: editorKey) }
      try channels[owner]?.send(payload)
      if payload["focus"] != nil { nextFocus = nil }
    } catch {
      append(Event(kind: "error", text: error.localizedDescription))
      disconnect(owner)
    }
  }
}
