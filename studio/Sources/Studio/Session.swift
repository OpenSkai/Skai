import SwiftUI

enum Mode: String, CaseIterable {
  case think = "Think"
  case act = "Act"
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
  var trace: [Event] = []
  var exit: Int?
  var output: String?
  var cwd: String?
  var origin: String?
  var id = UUID()
  enum CodingKeys: CodingKey {
    case kind, text, exit, output, cwd, origin, type, turn, seq, ts, ref, dropped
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
  func launch(_ receive: @escaping @MainActor (Event) -> Void) throws {
    process.executableURL = Bundle.main.executableURL!.deletingLastPathComponent()
      .appendingPathComponent("skyra-node")
    var env = ProcessInfo.processInfo.environment
    env["PATH"] = NSHomeDirectory() + "/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
    process.environment = env
    process.standardInput = input
    process.standardOutput = output
    try process.run()
    let reader = output.fileHandleForReading
    Task.detached {
      do {
        for try await line in reader.bytes.lines {
          let event = try JSONDecoder().decode(Event.self, from: Data(line.utf8))
          await receive(event)
        }
      } catch { await receive(Event(kind: "error", text: error.localizedDescription)) }
      await receive(Event(kind: "closed", text: "The runtime stopped."))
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
  static let readers = ["ls", "cat", "head", "tail", "grep", "wc", "stat", "file", "du", "pwd"]
  @Published var mode = Mode.think
  @Published var folder = Bundle.main.resourceURL!.appendingPathComponent("Sample")
  @Published var grants = Set(readers)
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
  private var sessionID = UUID().uuidString
  private var channels: [Mode: Channel] = [:]
  private var channel: Channel? {
    get { channels[mode] }
    set { channels[mode] = newValue }
  }
  var busy: Bool { running != nil }
  var canRun: Bool {
    let valid = mode == .think ? [draft] : [goal, source]
    return !busy && valid.allSatisfy { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
  }
  func disconnect() {
    restoring = false
    let old = channel
    channel = nil
    old?.stop()
    running = nil
  }
  func clear() {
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
    saved = item
    sessionID = item.id
    restoring = true
    running = .think
    send("")
  }

  func cancel() {
    append(Event(kind: "error", text: "Stopped. Only completed turns are saved."))
    disconnect()
  }
  func run() {
    guard canRun else { return }
    if mode == .act { results = [] }
    let body = mode == .think ? draft : source
    if mode == .think {
      chat.append(Event(kind: "user", text: body))
      draft = ""
    }
    running = mode
    send(body)
  }

  private func send(_ body: String) {
    do {
      var payload: [String: Any] = ["text": body]
      if channel == nil {
        if mode == .think {
          payload["session"] = sessionID
          if saved != nil {
            payload["resume"] = true
            restoring = true
            if !body.isEmpty { draft = body }
            chat = []
          }
        }
        let next = Channel()
        channel = next
        let node: [String: Any] = [
          "directory": folder.path, "goal": mode == .act ? goal : body,
          "executables": grants.sorted(),
        ]
        payload["node"] = node
        payload["mode"] = mode.rawValue.lowercased()
        let owner = mode
        try next.launch { [weak self, weak next] event in
          guard let self, let next, self.channels[owner] === next else { return }
          if self.mode != owner {
            self.channels[owner] = nil
            self.chat.append(
              Event(kind: "error", text: "Conversation ended. Send a message to start a new node."))
            return
          }
          if event.kind == "closed" {
            if self.busy { self.append(Event(kind: "error", text: event.text)) }
            self.disconnect()
            return
          }
          if event.kind == "ready" {
            self.restoring = false
            self.running = nil
            if !body.isEmpty { self.run() }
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
                executables: self.grants.sorted()), date: Date())
          case "error", "end": self.disconnect()
          default: break
          }
        }
      }
      try channel?.send(payload)
    } catch {
      append(Event(kind: "error", text: error.localizedDescription))
      disconnect()
    }
  }
}
