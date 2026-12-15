import SwiftUI

// The helper owns the journal. The picker reads only the node header.
// Reopening a conversation asks the helper to replay and validate it.
struct SavedThink: Identifiable {
  struct Header: Decodable {
    struct Node: Decodable {
      var goal: String
      var directory: String
      var executables: [String]
    }
    let node: Node
    let human: [String]?
    enum CodingKeys: String, CodingKey {
      case node = "Node"
      case human = "Human"
    }
  }
  let id: String
  let node: Header.Node
  let human: [String]
  let date: Date
  var legacy = false
  static var root: URL {
    FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
      .appendingPathComponent("Skyra Studio/System")
  }
  static var legacyRoot: URL {
    root.deletingLastPathComponent().appendingPathComponent("Think")
  }
  static let lastKey = "lastThinkConversation"
  static func last(in workspace: URL) -> SavedThink? {
    if let id = UserDefaults.standard.string(forKey: lastKey) {
      guard UUID(uuidString: id) != nil else { return nil }
      return read(root.appendingPathComponent(id)) ?? read(legacyRoot.appendingPathComponent(id))
    }
    // First launch after upgrading an existing installation.
    return all().first { $0.node.directory == workspace.path }
  }
  static func all() -> [SavedThink] {
    let entries = [root, legacyRoot].flatMap {
      (try? FileManager.default.contentsOfDirectory(at: $0, includingPropertiesForKeys: nil)) ?? []
    }
    return entries.compactMap(read).sorted { $0.date > $1.date }
  }
  static func read(_ dir: URL) -> SavedThink? {
    let legacy = dir.deletingLastPathComponent().lastPathComponent == "Think"
    let file = dir.appendingPathComponent(legacy ? "history.json" : "run.jsonl")
    let metadata = dir.appendingPathComponent("history.json")
    guard UUID(uuidString: dir.lastPathComponent) != nil,
      let data = try? Data(contentsOf: metadata, options: .mappedIfSafe),
      let header = try? JSONDecoder().decode(Header.self, from: data),
      let date = try? file.resourceValues(forKeys: [.contentModificationDateKey])
        .contentModificationDate
    else { return nil }
    return SavedThink(
      id: dir.lastPathComponent, node: header.node,
      human: header.human ?? header.node.executables, date: date, legacy: legacy)
  }
}

struct HistoryPicker: View {
  @ObservedObject var s: Session
  @Environment(\.dismiss) var dismiss
  @State private var items: [SavedThink] = []
  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      Text("Think history").font(.title2.bold())
      Text(
        "Reopen a conversation with its saved folder and Human and Think grants. Replay runs locally. Claude receives context when you send your next message."
      ).foregroundStyle(.secondary)
      List(items) { item in
        Button {
          dismiss()
          s.restore(item)
        } label: {
          VStack(alignment: .leading, spacing: 5) {
            HStack {
              if item.legacy { Text("Runtime 110").font(.caption) }
              Text(item.node.goal).lineLimit(1).font(.headline)
              Spacer()
              Text(item.date.formatted(date: .abbreviated, time: .shortened)).foregroundStyle(
                .secondary)
            }
            Text(item.node.directory).lineLimit(1).truncationMode(.middle)
            Text(item.node.executables.joined(separator: "  ")).font(.caption.monospaced())
              .foregroundStyle(Color.ice)
          }.padding(.vertical, 6).contentShape(Rectangle())
        }.buttonStyle(.plain)
      }.overlay {
        if items.isEmpty { Text("No completed conversations yet").foregroundStyle(.secondary) }
      }
      HStack {
        Button("Show in Finder") {
          NSWorkspace.shared.open(SavedThink.root.deletingLastPathComponent())
        }.disabled(items.isEmpty)
        Spacer()
        Button("Cancel") { dismiss() }.keyboardShortcut(.cancelAction)
      }.buttonStyle(.bordered)
    }.padding(24).frame(width: 560, height: 400).onAppear { items = SavedThink.all() }
  }
}
