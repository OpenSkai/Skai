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
  // A handle lookup, or the model's context window.
  var level: Int?
  var request, program, error: String?
  var notices, system: [String]?
  var messages: [WindowMessage]?
  var id = UUID()
  enum CodingKeys: String, CodingKey {
    case version, build, previous, transaction, terminal
    case protocolVersion = "protocol"
    case kind, text, exit, output, cwd, origin, type, turn, seq, ts, ref, dropped
    case level, request, program, error, notices, system, messages
  }
}

struct WindowMessage: Codable, Hashable {
  var role: String
  var text: [String]
}

struct Recipe: Identifiable {
  var name: String
  var source: String
  var id: String { name }
  static let all = [
    Recipe(
      name: "List this folder",
      source: """
        done(tools.ls(3).stdout)
        """),
    Recipe(
      name: "Preview text files",
      source: """
        for name in tools.ls(3).stdout.lines():
            if name.text.endswith(".txt") or name.text.endswith(".md"):
                notify("reading", name.text)
                done(tools.head(3, name).stdout)
        """),
  ]
}

final class Channel {
  let process = Process()
  let input = Pipe()
  let output = Pipe()
  func launch(
    owner: Mode, environment: [String: String], _ receive: @escaping @MainActor (Event) -> Void
  ) throws {
    process.executableURL = Bundle.main.executableURL!.deletingLastPathComponent()
      .appendingPathComponent(owner == .think ? "skyra-supervisor" : "skyra-node")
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
  // The commands system/host/studio maps onto descriptor rights.
  static let readers = ["ls", "stat", "du", "cat", "head", "tail", "grep", "wc", "file", "pwd"]
  static let writers = ["write", "edit", "mkdir"]
  var canWrite: Bool { !humanGrants.isDisjoint(with: Self.writers) }
  @Published var mode = Mode.think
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
  // The local app lives at <repository>/build/Skyra Planets.app.
  static var defaultWorkspace: URL {
    let build = Bundle.main.bundleURL.deletingLastPathComponent()
    let root = build.deletingLastPathComponent()
    if build.lastPathComponent == "build",
      FileManager.default.fileExists(
        atPath: root.appendingPathComponent("studio/Package.swift").path),
      FileManager.default.fileExists(
        atPath: root.appendingPathComponent("system/go.mod").path)
    {
      return root
    }
    return Bundle.main.resourceURL!.appendingPathComponent("Sample")
  }
  @Published var folder = Session.defaultWorkspace
  @Published var grants = Set(readers)
  @Published var humanGrants = Set(readers)
  @Published var draft = ""
  @Published var goal = Recipe.all[0].name
  @Published var source = Recipe.all[0].source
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
  private(set) var sessionID = UUID().uuidString
  var helperEnvironment: [String: String] = [:]
  private var channels: [Mode: Channel] = [:]
  @Published private(set) var runtime: ThinkRuntime?
  @Published private(set) var switching = false
  @Published var switchError: String?
  var busy: Bool { running != nil || switching }
  // The drawer shows a handle or the context window. Queries go to the
  // open conversation between turns.
  @Published var drawer: Event?
  var conversing: Bool { channels[.think] != nil }
  func inspect(_ level: Int) { query(["op": "handle", "level": level]) }
  func showContext() { query(["op": "context"]) }
  private func query(_ command: [String: Any]) {
    guard !busy, let channel = channels[.think] else { return }
    var command = command
    command["protocol"] = ThinkRuntime.wireVersion
    do { try channel.send(command) } catch {
      disconnect(.think)
      append(Event(kind: "error", text: error.localizedDescription))
    }
  }

  func switchRuntime(to file: URL?) {
    guard !busy, let channel = channels[.think], saved != nil, runtime != nil else { return }
    switching = true
    switchError = nil
    do {
      var command: [String: Any] = [
        "protocol": ThinkRuntime.wireVersion, "op": file == nil ? "rollback" : "switch",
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
      switching = false
    }
    if running == owner {
      restoring = false
      running = nil
    }
  }
  func clear() {
    runtime = nil
    switching = false
    switchError = nil
    restoring = false
    saved = nil
    sessionID = UUID().uuidString
    clearStatus()
    let old = channels
    channels.removeAll()
    old.values.forEach { $0.stop() }
    running = nil
    chat = []
    results = []
    drawer = nil
    draft = ""
  }
  func append(_ incoming: Event) {
    if incoming.type == "status" {
      status(incoming)
      return
    }
    var event = incoming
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
        payload["protocol"] = ThinkRuntime.wireVersion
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

        try next.launch(owner: owner, environment: helperEnvironment) {
          [weak self, weak next] event in
          guard let self, let next, self.channels[owner] === next else { return }
          if owner == .think {
            if event.kind == "runtime" || event.kind == "switched" || event.kind == "switch_failed"
            {
              guard let runtime = ThinkRuntime(event, expected: ThinkRuntime.wireVersion) else {
                self.disconnect(owner)
                self.switchError = "Unsupported supervisor response."
                return
              }
              self.runtime = runtime
              self.switching = false
              if event.kind == "switch_failed" { self.switchError = event.text }
              return
            }
            if self.switching && (event.kind == "closed" || event.kind == "error") {
              self.disconnect(owner)
              self.switchError = event.text
              return
            }
          }
          if event.kind == "handle" || event.kind == "window" {
            withAnimation(.easeInOut(duration: 0.22)) { self.drawer = event }
            return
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
          if event.kind == "ready" {
            self.restoring = false
            if body.isEmpty {
              self.running = nil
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
                executables: self.grants.sorted()), human: self.humanGrants.sorted(), date: Date())
          case "end" where self.human: self.running = nil
          case "error", "end": self.disconnect(owner)
          default: break
          }
        }
      }
      if owner == .act && canWrite { UserDefaults.standard.set(editorID, forKey: editorKey) }
      try channels[owner]?.send(payload)
    } catch {
      append(Event(kind: "error", text: error.localizedDescription))
      disconnect(owner)
    }
  }
}
