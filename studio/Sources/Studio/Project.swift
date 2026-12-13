import SwiftUI

struct IntentProposal: Codable, Hashable {
  var ref: String?
  let treeID, treeRevision, branch, head, node, name, revision, goal, previous: String
  func edit(_ text: String) -> IntentEdit {
    IntentEdit(
      treeID: treeID, branch: branch, head: head, node: node, revision: revision, goal: text,
      proposed: text == goal)
  }
  func matches(_ snapshot: ProjectSnapshot) -> Bool {
    !snapshot.historical && treeID == snapshot.project.id && branch == snapshot.branch
      && (!branch.isEmpty || head == snapshot.head)
      && snapshot.project.nodes[node]?.revision == revision
  }
}
struct IntentEdit: Encodable {
  let treeID, branch, head, node, revision, goal: String
  let proposed: Bool
}
struct ProjectSlot: Codable {
  var revision: String
  var name: String
  var parent, directory, intent, implementation: String?
  var kind, signature, intentSource, imported: String?
  var absent: Bool?
  var structural: Bool { directory != nil || kind == "package" }
  var undocumented: Bool {
    !structural && kind != "file" && intent == nil && (kind != nil || implementation == nil)
  }
}
struct ProjectCode: Codable {
  var path: String
  var symbol: String?
  var digest: String
  var missing: Bool?
  var label: String { path + (symbol.map { " · " + $0 } ?? "") }
}
struct ProjectTree: Codable {
  struct Accepted: Codable {
    let proposal: TreeCommit
    let acceptedAt: String?
  }
  var commits: [String: Accepted]?
  var version: Int
  var id, root, revision: String
  var nodes: [String: ProjectSlot]
  var intents: [String: String]
  var implementations: [String: ProjectCode]
}
struct ProjectSnapshot: Codable {
  var project: ProjectTree
  var base, branch, head: String
  var historical: Bool
}
struct ProjectChange: Encodable {
  let snapshot: ProjectSnapshot
  let node, goal, child: String
}

enum ProjectHelper {
  static func call<T: Decodable & Sendable>(
    _ type: T.Type, _ action: String, _ folder: URL, _ ref: String = "", input: Data = Data()
  ) async throws -> T {
    try await Task.detached {
      let task = Process()
      task.executableURL = Bundle.main.executableURL!.deletingLastPathComponent()
        .appendingPathComponent("skyra-project")
      var env = ProcessInfo.processInfo.environment
      env["PATH"] =
        NSHomeDirectory()
        + "/.local/bin:/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin"
      task.environment = env
      task.arguments = [action, folder.path] + (ref.isEmpty ? [] : [ref])
      let writer = Pipe()
      let reader = Pipe()
      task.standardInput = writer
      task.standardOutput = reader
      task.standardError = reader
      try task.run()
      do {
        try writer.fileHandleForWriting.write(contentsOf: input)
        try writer.fileHandleForWriting.close()
      } catch {
        if task.isRunning { task.terminate() }
        throw error
      }
      let data = reader.fileHandleForReading.readDataToEndOfFile()
      task.waitUntilExit()
      guard task.terminationStatus == 0 else {
        throw NSError(
          domain: "SkyraProject", code: 1,
          userInfo: [NSLocalizedDescriptionKey: String(decoding: data, as: UTF8.self)])
      }
      return try JSONDecoder().decode(type, from: data)
    }.value
  }
}

struct ProjectRow: Identifiable {
  let id: String
  let name, icon: String
  let missing: Bool
  let undocumented: Bool
  let children: [ProjectRow]?
}

@MainActor final class ProjectBrowser: ObservableObject {
  let folder: URL
  @Published var snapshot: ProjectSnapshot?
  @Published var selected: String?
  @Published var loading = false
  @Published var error = ""
  var flat: [ProjectRow] = []
  var directories: [String: ProjectRow] = [:]
  func scoped(_ path: String) -> [ProjectRow] {
    guard path != ".", let root = directories[path] else { return flat }
    var result: [ProjectRow] = []
    func append(_ row: ProjectRow) {
      result.append(row)
      row.children?.forEach(append)
    }
    append(root)
    return result
  }
  init(folder: URL) { self.folder = folder }
  func load(
    _ op: String = "scan", ref: String = "", change: ProjectChange? = nil, edit: IntentEdit? = nil
  ) async {
    guard !loading else { return }
    loading = true
    error = ""
    defer { loading = false }
    do {
      let data =
        try edit.map { try JSONEncoder().encode($0) } ?? change.map { try JSONEncoder().encode($0) }
        ?? Data()
      let result = try await ProjectHelper.call(ProjectSnapshot.self, op, folder, ref, input: data)
      let tree = result.project
      let children = Dictionary(grouping: tree.nodes.keys) { tree.nodes[$0]?.parent ?? "" }
      flat = []
      directories = [:]
      func row(_ id: String) -> ProjectRow {
        let node = tree.nodes[id]!
        let code = node.implementation.flatMap { tree.implementations[$0] }
        let group = children[id]?.map(row).sorted { a, b in
          if (a.icon == "folder") != (b.icon == "folder") { return a.icon == "folder" }
          return a.name.localizedStandardCompare(b.name) == .orderedAscending
        }
        let icon: String
        switch node.kind {
        case "package": icon = "shippingbox"
        case "interface": icon = "square.stack.3d.up"
        case "type": icon = "cube"
        case "method", "function": icon = "function"
        case "requirement": icon = "circle.dashed"
        default:
          icon = node.directory != nil ? "folder" : code?.symbol != nil ? "function" : "doc.text"
        }
        let empty = code?.missing == true || (code == nil && !node.structural)
        let result = ProjectRow(
          id: id, name: node.name, icon: icon, missing: empty, undocumented: node.undocumented,
          children: group)
        if let dir = node.directory { directories[dir] = result }
        flat.append(result)
        return result
      }
      _ = row(tree.root)
      if let change, !change.child.isEmpty {
        selected = tree.nodes.keys.first { change.snapshot.project.nodes[$0] == nil }
      } else if tree.nodes[selected ?? ""] == nil {
        selected = tree.root
      }
      snapshot = result
    } catch { self.error = error.localizedDescription }
  }
}

struct ProjectView: View {
  @ObservedObject var session: Session
  @StateObject private var browser: ProjectBrowser
  @Binding var focus: String
  @State private var search = ""
  @State private var revision = "HEAD"
  @State private var filter = "All"
  @State private var findingCandidates = false
  init(folder: URL, focus: Binding<String>, session: Session) {
    self.session = session
    _browser = StateObject(wrappedValue: ProjectBrowser(folder: folder))
    _focus = focus
  }
  init(browser: ProjectBrowser, focused: String = ".", session: Session) {
    self.session = session
    _browser = StateObject(wrappedValue: browser)
    _focus = .constant(focused)
  }
  func focusOn(_ path: String) {
    search = ""
    filter = "All"
    focus = path
    browser.selected = browser.directories[path]?.id
  }
  var body: some View {
    VStack(spacing: 0) {
      HStack(spacing: 12) {
        Button {
          focusOn(".")
        } label: {
          Label(browser.folder.lastPathComponent, systemImage: "folder").lineLimit(1)
        }.help("Show the full workspace")
        if focus != "." {
          Image(systemName: "chevron.right").foregroundStyle(Color.quiet)
          Text(verbatim: focus).lineLimit(1).truncationMode(.head).foregroundStyle(Color.ice).help(
            focus)
          Button {
            focusOn(".")
          } label: {
            Image(systemName: "xmark.circle.fill")
          }.help("Clear focus")
        }
        Spacer()
        if browser.loading { ProgressView().controlSize(.small) }
        Button("Working tree", systemImage: "arrow.clockwise") { Task { await browser.load() } }
        TextField("Git ref", text: $revision).frame(width: 90)
        Button("Inspect revision") { Task { await browser.load("show", ref: revision) } }
      }.padding(14).disabled(browser.loading)
      if !browser.error.isEmpty {
        Text(browser.error).foregroundStyle(.orange).textSelection(.enabled).padding(10)
      }
      Divider()
      if let snapshot = browser.snapshot {
        let tree = snapshot.project
        let root = browser.directories[focus] ?? browser.directories["."]!
        let scoped = browser.scoped(focus)
        HStack(spacing: 12) {
          Image(systemName: "arrow.triangle.branch").foregroundStyle(Color.ice)
          Text(
            snapshot.branch.isEmpty
              ? (snapshot.head.isEmpty ? "Local folder" : "Detached") : snapshot.branch
          ).lineLimit(1).truncationMode(.middle)
          Text(String(snapshot.head.prefix(9))).font(.body.monospaced()).foregroundStyle(
            Color.quiet)
          Spacer()
          Text("Tree " + tree.revision.prefix(9)).font(.caption.monospaced()).help(tree.revision)
          let proposals = session.proposals.values.filter { $0.treeID == tree.id }.sorted {
            $0.name < $1.name
          }
          if !proposals.isEmpty && !snapshot.historical {
            Menu("Proposals (\(proposals.count))") {
              ForEach(proposals, id: \.node) { proposal in
                Button(proposal.name + (proposal.matches(snapshot) ? "" : " · changed")) {
                  focusOn(".")
                  browser.selected = proposal.node
                }
              }
            }.fixedSize()
          }
          Text("\(scoped.count) nodes").foregroundStyle(Color.quiet)
          if snapshot.historical {
            Label("Read only", systemImage: "lock")
          } else {
            Button("Reconstruction", systemImage: "hammer") { findingCandidates = true }
              .disabled(snapshot.base.isEmpty)
              .help(snapshot.base.isEmpty ? "Import the project first" : "Find eligible Go functions in focus")
              .sheet(isPresented: $findingCandidates) {
                ReconstructionPicker(session: session, browser: browser, snapshot: snapshot,
                  scope: Set(scoped.map(\.id)))
              }
            Button(snapshot.base.isEmpty ? "Import project" : "Save tree") {
              Task {
                await browser.load(
                  "save", change: ProjectChange(snapshot: snapshot, node: "", goal: "", child: ""))
              }
            }.buttonStyle(.borderedProminent).help("Save .skyra/project.json in this folder")
          }
        }.padding(12).disabled(browser.loading)
        Divider()
        HStack(spacing: 0) {
          VStack(spacing: 8) {
            TextField("Find a node", text: $search).textFieldStyle(.roundedBorder).padding(
              [.top, .horizontal], 10)
            Picker("Show", selection: $filter) {
              Text("All").tag("All")
              Text("No intent \(scoped.lazy.filter(\.undocumented).count)").tag("Intent")
              Text("Unfilled \(scoped.lazy.filter(\.missing).count)").tag("Missing")
            }.pickerStyle(.segmented).labelsHidden().padding(.horizontal, 10)
            List(selection: $browser.selected) {
              label(root)
              if search.isEmpty && filter == "All" {
                OutlineGroup(root.children ?? [], children: \.children) { item in label(item) }
              } else {
                ForEach(
                  scoped.filter { item in
                    item.id != root.id
                      && (search.isEmpty || item.name.localizedCaseInsensitiveContains(search))
                      && (filter == "All"
                        || (filter == "Intent" ? item.undocumented : item.missing))
                  }
                ) { item in label(item) }
              }
            }.id(root.id).scrollContentBackground(.hidden)
          }.frame(width: 320)
          Divider()
          if let id = browser.selected, let slot = tree.nodes[id] {
            ProjectDetail(
              session: session, browser: browser, snapshot: snapshot, id: id, slot: slot,
              focusRoot: root.id,
              focusOn: focusOn
            )
            .id([
              id, slot.revision, snapshot.head, snapshot.base, slot.implementation ?? "",
              snapshot.historical.description,
            ])
          } else {
            Spacer()
          }
        }.disabled(browser.loading)
        Divider()
        Text(
          snapshot.historical
            ? "Viewing committed source and metadata"
            : "Focus filters this view. Saves update .skyra/project.json for the whole workspace."
        )
        .font(.caption).foregroundStyle(Color.quiet).padding(10)
      } else {
        Spacer()
      }
    }.frame(maxWidth: .infinity, maxHeight: .infinity).background(Color.night).preferredColorScheme(
      .dark
    )
    .task {
      if browser.snapshot == nil { await browser.load() }
      if let id = session.reviewNode {
        session.reviewNode = nil
        if browser.snapshot?.project.nodes[id] != nil {
          browser.selected = id
        } else {
          browser.error = "This proposal belongs to a different or missing node."
        }
      }
    }
    .onChange(of: browser.directories[focus]?.id) { _, _ in
      if browser.directories[focus] == nil { focusOn(".") } else if focus != "." { focusOn(focus) }
    }
  }
  func label(_ row: ProjectRow) -> some View {
    HStack {
      Label(row.name, systemImage: row.icon).lineLimit(1)
      if row.icon == "folder", let dir = browser.snapshot?.project.nodes[row.id]?.directory,
        dir != focus
      {
        Spacer()
        Button {
          focusOn(dir)
        } label: {
          Image(systemName: "scope")
        }.buttonStyle(.borderless).help("Focus on this directory")
      }
      if let snapshot = browser.snapshot, !snapshot.historical,
        let proposal = session.proposals[row.id], proposal.treeID == snapshot.project.id
      {
        Image(systemName: "text.bubble").foregroundStyle(Color.ice).help("Proposed intent")
      }
      if row.undocumented {
        Image(systemName: "text.badge.minus").foregroundStyle(Color.quiet).help("No intent")
      }
      if row.missing {
        Image(systemName: "exclamationmark.circle").foregroundStyle(.orange).help(
          "Missing implementation")
      }
    }.tag(row.id)
  }
}

struct ProjectDetail: View {
  @ObservedObject var session: Session
  @ObservedObject var browser: ProjectBrowser
  let snapshot: ProjectSnapshot
  let id: String
  let slot: ProjectSlot
  let focusRoot: String
  let focusOn: (String) -> Void
  @State private var goal = ""
  @State private var source = ""
  @State private var child = ""
  @State private var reconstructing = false
  @State private var choosing = false
  @State private var relinking = false
  @State private var query = ""
  @State private var adding = false
  var acceptedDecisions: [TreeCommit] {
    let entries = tree.commits ?? [:]
    return entries.values.filter { entry in
      entry.proposal.changes.contains { $0.node == id }
        && entry.proposal.decisions?.contains { $0.node == nil || $0.node == id } == true
    }.sorted { ($0.acceptedAt ?? "") > ($1.acceptedAt ?? "") }.map { $0.proposal }
  }
  var tree: ProjectTree { snapshot.project }
  var code: ProjectCode? { slot.implementation.flatMap { tree.implementations[$0] } }
  var intent: String { slot.intent.flatMap { tree.intents[$0] } ?? "" }
  var body: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 14) {
        HStack {
          Text(verbatim: slot.name).font(.title2.bold()).textSelection(.enabled)
          Spacer()
          if !snapshot.historical {
            Button("Add slot", systemImage: "plus") { adding = true }
              .alert("New child slot", isPresented: $adding) {
                TextField("Name", text: $child)
                Button("Cancel", role: .cancel) {}
                Button("Add") {
                  save(child: child)
                  child = ""
                }.disabled(child.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
              }
          }
        }
        if let dir = slot.directory, let row = browser.directories[dir] {
          directoryOverview(row)
        }
        DisclosureGroup("Identity") {
          VStack(alignment: .leading, spacing: 6) {
            info("Tree", tree.id)
            info("Tree revision", tree.revision)
            info("Node", id)
            info("Node revision", slot.revision)
          }.padding(.top, 6)
        }.foregroundStyle(Color.quiet)
        if let kind = slot.kind { info("Kind", kind) }
        if let signature = slot.signature { info("Signature", signature) }
        if slot.absent == true { Text("Declaration missing from source").foregroundStyle(.orange) }
        if id != focusRoot, let parent = slot.parent {
          Button("↑ " + (tree.nodes[parent]?.name ?? "")) { browser.selected = parent }.buttonStyle(
            .plain
          ).foregroundStyle(Color.ice)
        }
        if let dir = slot.directory {
          info("Directory", dir)
          if dir != "." && id != focusRoot {
            Button("Focus on directory", systemImage: "scope") { focusOn(dir) }
          }
        }
        Divider()
        HStack {
          Text("Intent").font(.headline)
          if !snapshot.historical && !snapshot.base.isEmpty {
            Button("Ask Think") {
              session.nextFocus = "."
              if !session.draft.isEmpty { session.draft += "\n" }
              session.draft +=
                "Review the intent for " + slot.name + " (node " + id + "). Use tools.tree("
                + String(reflecting: slot.name)
                + ") to find the exact node and propose an intent if needed."
              session.mode = .think
            }.disabled(session.busy || !session.grants.isSuperset(of: ["ls", "cat"]))
          }
          if let provenance = slot.intentSource {
            Text(
              provenance == "comment"
                ? "Go documentation" : provenance == "think" ? "Think · approved" : "Human"
            ).foregroundStyle(
              Color.quiet)
          }
          Spacer()
          if !snapshot.historical {
            Button("Save intent") { save() }.disabled(goal == intent)
          }
        }
        ForEach(acceptedDecisions) { proposal in
          DisclosureGroup("Decision · " + proposal.message) {
            DecisionNotes(session: session, proposal: proposal, node: id)
          }
        }
        if let hash = slot.intent { info("SHA-256", hash) }
        if snapshot.historical {
          Text(verbatim: intent.isEmpty ? "No intent assigned" : intent).textSelection(.enabled)
        } else {
          TextEditor(text: $goal).font(.body).scrollContentBackground(.hidden)
            .overlay(alignment: .topLeading) {
              if goal.isEmpty {
                Text("What should this slot fulfill?").foregroundStyle(Color.quiet).padding(
                  .leading, 5
                ).allowsHitTesting(false)
              }
            }
            .padding(10).frame(height: 80).background(
              Color.white.opacity(0.06), in: RoundedRectangle(cornerRadius: 8))
        }
        if !snapshot.historical, let proposal = session.proposals[id], proposal.treeID == tree.id {
          IntentReview(proposal: proposal, snapshot: snapshot, session: session, browser: browser)
            .id(proposal)
        }
        Divider()
        HStack {
          Text("Implementation").font(.headline)
          Spacer()
          if !snapshot.historical {
            if slot.kind == "function", slot.implementation == slot.imported, let code,
              code.missing != true, !code.path.hasSuffix("_test.go")
            {
              Button("Reconstruct…") { reconstructing = true }
                .disabled(
                  session.busy || snapshot.base.isEmpty || intent.isEmpty || goal != intent
                    || source.isEmpty || source == "Loading…"
                )
                .help(
                  "Import the project and save an intent first. Supports pure functions of one string returning int, bool or string."
                )
                .sheet(isPresented: $reconstructing) {
                  ReconstructionView(
                    session: session, browser: browser, snapshot: snapshot, id: id, slot: slot,
                    intent: intent, source: source, path: code.path)
                }
            }
            if code?.missing == true {
              Button("Relink…") {
                relinking = true
                choosing = true
              }
              .help("Keep the implementation identity and point it to moved or rewritten source")
            }
            Button("Assign…") {
              relinking = false
              choosing = true
            }.popover(isPresented: $choosing) { picker }
            if code != nil {
              Button("Detach") { bind(nil) }.help("Keep the slot, intent, and source file")
            }
          }
        }
        if let key = slot.implementation, let code {
          info("Identity", key)
          info("Source", code.label)
          if code.missing == true {
            Label("Source missing", systemImage: "exclamationmark.circle").foregroundStyle(.orange)
          } else {
            info("SHA-256", code.digest)
            Text(verbatim: source).font(.system(size: 12, design: .monospaced)).textSelection(
              .enabled
            )
            .frame(maxWidth: .infinity, alignment: .leading).padding(12)
            .background(Color.white.opacity(0.05), in: RoundedRectangle(cornerRadius: 8))
          }
        } else {
          Text(slot.structural ? "Structural node" : "No implementation assigned").foregroundStyle(
            Color.quiet)
        }
      }.padding(20).frame(maxWidth: .infinity, alignment: .leading)
    }.onAppear { goal = intent }
      .task(id: [code?.digest, code?.label, code?.missing?.description]) {
        guard let code, code.missing != true else { return }
        source = "Loading…"
        do {
          let text = try await ProjectHelper.call(
            String.self, "source", browser.folder, snapshot.historical ? snapshot.head : "",
            input: JSONEncoder().encode(code))
          if !Task.isCancelled { source = text }
        } catch { if !Task.isCancelled { source = error.localizedDescription } }
      }
  }
  @ViewBuilder func directoryOverview(_ row: ProjectRow) -> some View {
    let children = row.children ?? []
    let folders = children.filter { $0.icon == "folder" }
    if !folders.isEmpty {
      Text("Focus on a directory").foregroundStyle(Color.quiet)
      LazyVGrid(columns: [GridItem(.adaptive(minimum: 165), spacing: 8)], spacing: 8) {
        ForEach(folders) { child in
          Button {
            if let path = tree.nodes[child.id]?.directory { focusOn(path) }
          } label: {
            HStack {
              Image(systemName: "folder").foregroundStyle(Color.ice)
              Text(verbatim: child.name).lineLimit(1)
              Spacer()
              Image(systemName: "scope").foregroundStyle(Color.quiet)
            }.padding(10).background(Color.ice.opacity(0.07), in: RoundedRectangle(cornerRadius: 8))
          }.buttonStyle(.plain).help(child.name)
        }
      }
    }
  }
  func info(_ title: String, _ value: String) -> some View {
    HStack(alignment: .top) {
      Text(title).foregroundStyle(Color.quiet).frame(width: 75, alignment: .leading)
      Text(verbatim: value).font(.caption.monospaced()).textSelection(.enabled)
    }
  }
  var picker: some View {
    VStack(alignment: .leading) {
      Text(relinking ? "Relink this implementation" : "Assign an existing implementation").font(
        .headline)
      if relinking {
        let count = tree.nodes.values.filter { $0.implementation == slot.implementation }.count
        Text(
          "Keep the current implementation ID and update its source for all \(count) referencing slots."
        ).foregroundStyle(Color.quiet)
      }
      TextField("Search paths or functions", text: $query)
      List(
        tree.implementations.keys.filter { key in
          guard let i = tree.implementations[key], i.missing != true else { return false }
          return query.isEmpty || i.label.localizedCaseInsensitiveContains(query)
        }.sorted { tree.implementations[$0]!.label < tree.implementations[$1]!.label }, id: \.self
      ) { key in
        Button {
          choosing = false
          bind(key, relink: relinking)
        } label: {
          Text(verbatim: tree.implementations[key]!.label).lineLimit(2).truncationMode(.middle)
            .frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
        }.buttonStyle(.plain)
      }
    }.padding(14).frame(width: 420, height: 370)
  }
  func bind(_ key: String?, relink: Bool = false) {
    var next = snapshot
    if relink, let old = slot.implementation, let key, let target = tree.implementations[key] {
      next.project.implementations[old] = target
    } else {
      next.project.nodes[id]?.implementation = key
    }
    Task {
      await browser.load(
        "save", change: ProjectChange(snapshot: next, node: "", goal: "", child: ""))
    }
  }
  func save(child: String = "") {
    if child.isEmpty && !snapshot.base.isEmpty {
      let edit = IntentEdit(
        treeID: tree.id, branch: snapshot.branch, head: snapshot.head, node: id,
        revision: slot.revision, goal: goal, proposed: false)
      Task { await browser.load("intent", edit: edit) }
      return
    }
    let change = ProjectChange(
      snapshot: snapshot, node: id, goal: child.isEmpty ? goal : "", child: child)
    Task { await browser.load("save", change: change) }
  }
}

struct IntentReview: View {
  let proposal: IntentProposal
  let snapshot: ProjectSnapshot
  @ObservedObject var session: Session
  @ObservedObject var browser: ProjectBrowser
  @State private var draft = ""
  var body: some View {
    VStack(alignment: .leading, spacing: 10) {
      Label("Think’s proposed intent", systemImage: "text.bubble").font(.headline).foregroundStyle(
        Color.ice)
      Text(
        "Based on node " + proposal.revision.prefix(9) + " · tree "
          + proposal.treeRevision.prefix(9)
      )
      .font(.caption.monospaced()).foregroundStyle(Color.quiet)
      if proposal.matches(snapshot) {
        TextEditor(text: $draft).scrollContentBackground(.hidden).padding(8).frame(height: 88)
          .background(Color.white.opacity(0.06), in: RoundedRectangle(cornerRadius: 8))
      } else {
        Text("The node or branch changed. Ask Think for a fresh review.").foregroundStyle(.orange)
        if !proposal.previous.isEmpty {
          Text("Previous intent").font(.caption)
          Text(verbatim: proposal.previous)
        }
        Text(verbatim: proposal.goal).textSelection(.enabled)
      }
      HStack {
        Button("Dismiss") { session.dismiss(proposal) }
        Spacer()
        if proposal.matches(snapshot) {
          Button(draft == proposal.goal ? "Accept intent" : "Save edited intent") {
            let edit = proposal.edit(draft)
            Task {
              await browser.load("intent", edit: edit)
              if browser.error.isEmpty,
                browser.snapshot?.project.nodes[proposal.node]?.revision != proposal.revision
              {
                session.dismiss(proposal)
              }
            }
          }.buttonStyle(.borderedProminent).disabled(
            draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
              || draft == proposal.previous)
        }
      }
    }.padding(12).background(Color.ice.opacity(0.08), in: RoundedRectangle(cornerRadius: 10))
      .onAppear { draft = proposal.goal }
  }
}
