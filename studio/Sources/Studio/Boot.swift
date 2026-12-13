import SwiftUI
import UniformTypeIdentifiers

@MainActor final class BootLoader: ObservableObject {
  let planning: Bool
  @Published var returned: URL? {
    didSet { returnedSource = returned.flatMap { try? String(contentsOf: $0, encoding: .utf8) } }
  }
  @Published private(set) var returnedSource: String?
  init(planning: Bool) { self.planning = planning }
  @Published var selected: URL?
  @Published var inputName: String?

  @Published private(set) var workspace: URL?
  func stage(_ value: ThinkValue, workspace: URL? = nil) {
    self.workspace = planning ? nil : workspace
    selected = nil
    returned = nil
    error = ""
    output = ""
    inputName = value.title
    preview = value.text
  }
  @Published var files: [URL] = []
  @Published var preview = ""
  @Published var output = ""
  @Published var error = ""
  @Published var running = false
  private var recent: [URL] = []
  private var folder: URL?
  private var process: Process?
  var searchPath = NSHomeDirectory() + "/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"

  static func accepts(_ file: URL) -> Bool {
    file.isFileURL
      && (file.lastPathComponent == "spec.md"
        || ["yaml", "yml"].contains(file.pathExtension.lowercased()))
  }

  func refresh(_ directory: URL) {
    folder = directory
    let local =
      (try? FileManager.default.contentsOfDirectory(
        at: directory,
        includingPropertiesForKeys: nil, options: [.skipsHiddenFiles])) ?? []
    var seen = Set<URL>()
    files =
      (recent + local.filter(Self.accepts).sorted { $0.lastPathComponent < $1.lastPathComponent })
      .filter { seen.insert($0.standardizedFileURL).inserted }
  }

  func choose() {
    let panel = NSOpenPanel()
    panel.directoryURL = folder
    panel.allowedContentTypes = planning ? [UTType(filenameExtension: "md") ?? .plainText] : [.yaml]
    panel.message = planning ? "Choose spec.md" : "Choose a YAML tree"
    if panel.runModal() == .OK, let url = panel.url { stage([url]) }
  }

  @discardableResult
  func stage(_ urls: [URL]) -> Bool {
    guard !running else { return false }
    guard urls.count == 1, let file = urls.first, Self.accepts(file),
      planning == (file.lastPathComponent == "spec.md")
    else {
      error =
        planning
        ? "Plan takes one spec.md. Drop a YAML tree on Act."
        : "Act takes one YAML tree."
      return false
    }
    workspace = nil
    inputName = nil
    returned = nil
    output = ""
    preview = ""
    error = ""
    selected = nil
    do {
      guard try file.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile == true else {
        throw CocoaError(.fileReadUnsupportedScheme)
      }
      preview = try String(contentsOf: file, encoding: .utf8)
      selected = file
      recent.removeAll { $0 == file }
      recent.insert(file, at: 0)
      if let folder { refresh(folder) }
      return true
    } catch {
      self.error = error.localizedDescription
      return false
    }
  }

  func stop() {
    if let process, process.isRunning { process.terminate() }
  }

  func boot(humanGrants: Set<String>) {
    guard !running else { return }
    var temporary: URL?
    var destination: URL?
    var source = selected ?? workspace
    if inputName != nil && workspace == nil {
      let panel = NSSavePanel()
      panel.nameFieldStringValue = "tree.yaml"
      panel.allowedContentTypes = [.yaml]
      panel.message = "Save the tree in the folder it should run in."
      guard panel.runModal() == .OK, let url = panel.url else { return }
      do {
        if planning {
          let dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
          try FileManager.default.createDirectory(
            at: dir, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
          temporary = dir
          destination = url
          source = dir.appendingPathComponent("spec.md")
        } else {
          source = url
        }
        try preview.write(to: source!, atomically: true, encoding: .utf8)
      } catch {
        if let temporary { try? FileManager.default.removeItem(at: temporary) }
        self.error = error.localizedDescription
        return
      }
    }
    guard let file = source else { return }
    guard inputName != nil || (try? String(contentsOf: file, encoding: .utf8)) == preview else {
      if stage([file]) { error = "File changed. Review the updated preview before continuing." }
      return
    }
    let makingTree = planning
    let child = Process()
    child.executableURL = Bundle.main.executableURL!.deletingLastPathComponent()
      .appendingPathComponent("skyra-boot")
    // Execute the reviewed bytes even if a saved tree changes after validation.
    let input = makingTree ? nil : Pipe()
    let bytes = Data(preview.utf8)
    if let input {
      child.standardInput = input
      child.arguments = ["--run-held", (workspace ?? file.deletingLastPathComponent()).path]
    } else {
      child.arguments = ["plan", file.path]
    }
    child.arguments =
      ["--allow=" + humanGrants.sorted().joined(separator: ",")] + (child.arguments ?? [])
    var env = ProcessInfo.processInfo.environment
    env["PATH"] = searchPath
    child.environment = env
    let pipe = Pipe()
    child.standardOutput = pipe
    child.standardError = pipe
    error = ""
    output = ""
    do { try child.run() } catch {
      if let temporary { try? FileManager.default.removeItem(at: temporary) }
      self.error = error.localizedDescription
      return
    }
    running = true
    process = child
    Task {
      defer { if let temporary { try? FileManager.default.removeItem(at: temporary) } }
      let text = await Task.detached {
        if let writer = input?.fileHandleForWriting {
          try? writer.write(contentsOf: bytes)
          try? writer.close()
        }
        let data = pipe.fileHandleForReading.readDataToEndOfFile()
        child.waitUntilExit()
        return String(decoding: data, as: UTF8.self)
      }.value
      running = false
      process = nil
      if child.terminationStatus != 0 {
        error = text.isEmpty ? "Boot stopped." : text
      } else if makingTree {
        let path = text.hasSuffix("\n") ? String(text.dropLast()) : text
        var tree = URL(fileURLWithPath: path)
        if let destination {
          do {
            try Data(contentsOf: tree).write(to: destination, options: .atomic)
            tree = destination
          } catch {
            self.error = error.localizedDescription
            return
          }
        }
        returned = tree
        recent.insert(tree, at: 0)
        if let folder { refresh(folder) }
      } else {
        output = text.trimmingCharacters(in: .newlines).isEmpty ? "Finished with no output." : text
      }
    }
  }
}

extension Workspace {
  var busy: Bool { s.busy || actorLoader.running }
  func refresh(_ folder: URL) {
    actorLoader.refresh(folder)
  }

  @discardableResult func pass(_ urls: [URL], to mode: Mode) -> Bool {
    guard !busy, mode == .act else { return false }
    if urls.count == 1, let (token, value) = s.dragged, urls.first == token {
      s.dragged = nil
      guard value.kind != "context", value.kind != "unbound" else { return false }
      stageValue(value, to: mode)
      return true
    }
    s.mode = mode
    s.editing = false
    return actorLoader.stage(urls)
  }

  func stageValue(_ value: ThinkValue, to mode: Mode) {
    guard !busy, mode == .act else { return }
    s.mode = mode
    s.editing = false
    actorLoader.stage(value, workspace: s.folder)
  }

  func openReference(_ file: URL) {
    pass([file], to: .act)
  }

  var files: [URL] {
    var seen = Set<URL>()
    return actorLoader.files.filter {
      $0.lastPathComponent != "spec.md" && seen.insert($0.standardizedFileURL).inserted
    }
  }

  var references: some View {
    VStack(alignment: .leading, spacing: 8) {
      HStack {
        Text("REFERENCES").tracking(1.8).font(.system(size: 10, weight: .bold))
        Spacer()
        Button {
          let panel = NSOpenPanel()
          panel.directoryURL = s.folder
          panel.allowedContentTypes = [.yaml]
          if panel.runModal() == .OK, let file = panel.url { openReference(file) }
        } label: {
          Image(systemName: "plus")
        }.help("Choose a reference")
      }.foregroundStyle(Color.quiet)
      if files.isEmpty {
        Text("Drag a YAML tree to Act.").font(.caption).foregroundStyle(
          Color.quiet)
      } else {
        ScrollView {
          VStack(spacing: 5) {
            ForEach(files, id: \.self) { file in
              Button {
                openReference(file)
              } label: {
                HStack {
                  Image(systemName: "doc.text").foregroundStyle(Color.ice)
                  Text(file.lastPathComponent).lineLimit(1).truncationMode(.middle)
                  Spacer()
                  Image(systemName: "arrow.up.right").foregroundStyle(Color.quiet)
                }.padding(8).background(.white.opacity(0.06), in: RoundedRectangle(cornerRadius: 7))
              }.draggable(file).help(file.path)
            }
          }
        }.frame(height: CGFloat(min(files.count, 3)) * 38)
      }
    }.disabled(busy).padding(12).background(
      Color.night.opacity(0.85), in: RoundedRectangle(cornerRadius: 12)
    )
    .padding(.bottom, 18)
  }
}

struct BootPanel: View {
  @ObservedObject var loader: BootLoader
  let humanGrants: Set<String>
  let handoff: (URL) -> Void
  @State var targeted = false
  static let manifest = Bundle.main.url(forResource: "planner", withExtension: "yaml").flatMap {
    try? String(contentsOf: $0, encoding: .utf8)
  }
  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      HStack {
        Text(loader.planning ? "Plan node" : "Run a tree").font(
          .system(size: 29, weight: .medium, design: .serif))
        Spacer()
        Button(loader.planning ? "Choose spec.md…" : "Choose tree…") { loader.choose() }.disabled(
          loader.running)
      }
      if loader.planning, let manifest = Self.manifest {
        DisclosureGroup("Plan  ·  Act image  ·  cat, plan") {
          Text(verbatim: manifest).font(.system(.body, design: .monospaced)).textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading).padding(.top, 8)
        }.foregroundStyle(Color.ice)
      }
      VStack(alignment: .leading, spacing: 8) {
        if let name = loader.inputName {
          Label("Think  ·  " + name, systemImage: "doc.text").foregroundStyle(Color.ice)
          Text(
            loader.workspace.map { "Workspace  " + $0.path }
              ?? "Choose where to save the tree when you continue. Its folder becomes the workspace."
          )
          .font(.caption).foregroundStyle(Color.quiet)
        } else if let url = loader.selected {
          HStack {
            Label(url.lastPathComponent, systemImage: "doc.text").draggable(url)
            Spacer()
            Button("Show in Finder") { NSWorkspace.shared.activateFileViewerSelecting([url]) }
          }
          Text(url.deletingLastPathComponent().path).font(.caption).foregroundStyle(Color.quiet)
            .textSelection(.enabled)
        } else {
          VStack(spacing: 12) {
            Image(systemName: loader.planning ? "doc.text" : "arrow.down.doc").font(.title)
              .foregroundStyle(Color.ice)
            Text(loader.planning ? "Drop spec.md here" : "Drop a YAML tree here").font(.headline)
            Text(
              loader.planning
                ? "Plan returns a tree to your References for review."
                : "Review the tree before Act runs it."
            ).foregroundStyle(Color.quiet)
          }.frame(maxWidth: .infinity).padding(36)
        }
      }.padding(14).background(
        Color.ice.opacity(targeted ? 0.2 : 0.05), in: RoundedRectangle(cornerRadius: 12)
      )
      .overlay(
        RoundedRectangle(cornerRadius: 12).stroke(
          Color.ice.opacity(0.5), style: StrokeStyle(lineWidth: 1, dash: [5, 4]))
      )
      .dropDestination(for: URL.self) { urls, _ in
        loader.stage(urls)
      } isTargeted: {
        targeted = $0
      }
      if loader.selected != nil || loader.inputName != nil {
        if !loader.planning {
          TreePreview(source: loader.preview)
        } else if let tree = loader.returnedSource {
          TreePreview(source: tree, spec: loader.preview)
        } else {
          ScrollView {
            Text(verbatim: loader.preview).font(.system(.body, design: .monospaced)).textSelection(
              .enabled
            )
            .frame(maxWidth: .infinity, alignment: .leading)
          }.padding(12).background(Color.night, in: RoundedRectangle(cornerRadius: 10))
        }
        if !loader.planning && !humanGrants.isDisjoint(with: Session.writers) {
          Label(
            "Granted writes take effect as each node runs. Stopping keeps completed changes.",
            systemImage: "pencil"
          ).font(.callout).foregroundStyle(.orange)
        }
        Text(
          loader.planning
            ? "Claude receives this spec. Plan returns a tree for review."
            : "Tree tools must be within your Human grants. Claude receives goals, child answers and Think observations."
        )
        .font(.callout).foregroundStyle(Color.quiet)
      }
      if let tree = loader.returned {
        HStack {
          Label(tree.lastPathComponent, systemImage: "doc.text").draggable(tree).foregroundStyle(
            Color.ice)
          Spacer()
          Button("Review in Act") { handoff(tree) }
        }.padding(12).background(Color.ice.opacity(0.08), in: RoundedRectangle(cornerRadius: 10))
      }
      if !loader.error.isEmpty || !loader.output.isEmpty {
        ScrollView {
          Text(verbatim: loader.error.isEmpty ? loader.output : loader.error)
            .foregroundStyle(loader.error.isEmpty ? Color.ice : Color.orange).textSelection(
              .enabled
            )
            .frame(maxWidth: .infinity, alignment: .leading)
        }.frame(maxHeight: 130)
      }
      Spacer(minLength: 0)
      HStack {
        if loader.running {
          ProgressView().controlSize(.small)
          Text(loader.planning ? "Planning…" : "Running tree…")
          Spacer()
          Button("Stop") { loader.stop() }
        } else {

          Spacer()
          Button(loader.planning ? "Make tree" : "Run tree") {
            loader.boot(humanGrants: humanGrants)
          }
          .buttonStyle(.borderedProminent).disabled(
            loader.selected == nil && loader.inputName == nil)
        }
      }
    }.padding(30).frame(maxWidth: .infinity, maxHeight: .infinity).buttonStyle(.bordered)
  }
}
