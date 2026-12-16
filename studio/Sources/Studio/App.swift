import SwiftUI

let pencils = Bundle.main.bundleIdentifier == "local.skyra.pencils"

@main struct StudioApp: App {
  @StateObject var session = Session()
  @State private var launched = false
  private var normalLaunch: Bool {
    !CommandLine.arguments.contains("--check-history") && !CommandLine.arguments.contains("--smoke")
  }
  @NSApplicationDelegateAdaptor(AppDelegate.self) var delegate
  var body: some Scene {
    Window(pencils ? "Skyra Pencils" : "Skyra Planets", id: "studio") {
      Group {
        if pencils { PencilWorkspace() } else { Workspace(s: session) }
      }
        .frame(minWidth: 920, minHeight: 660)
        .onDisappear { session.clear() }
        .task {
          if CommandLine.arguments.contains("--check-history") { await checkHistory(session) }
          guard !pencils, normalLaunch, !launched else { return }
          launched = true
          if let item = SavedThink.last(in: session.folder) { session.restore(item) }
        }
        .onChange(of: session.saved?.id) { _, id in
          if normalLaunch, let id { UserDefaults.standard.set(id, forKey: SavedThink.lastKey) }
        }
    }
    .windowStyle(.hiddenTitleBar)
    .defaultSize(width: 1280, height: 820)
    .commands { CommandGroup(replacing: .newItem) {} }
  }
}
final class AppDelegate: NSObject, NSApplicationDelegate {
  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
}

struct Workspace: View {
  @ObservedObject var s: Session
  var book: PencilBook? = nil
  @State var planFocus = "."
  @State var settings = false
  @State var resetting = false
  @State var history = false
  @State var confirmNativeGo = false
  @State var folder: URL?
  @State var grants = Set<String>()
  @State var humanGrants = Set<String>()
  @FocusState var typing: Bool
  @State var composerMonitor: Any?
  @State var projectSheet = false
  @State var runtimeSheet = false
  var body: some View {
    Group {
      if let book {
        PencilCanvas(session: s, book: book) { action in
          switch action {
          case "history": history = true
          case "access": editSettings()
          case "new": resetting = true
          case "plan": projectSheet = true
          case "runtime": runtimeSheet = true
          default: break
          }
        }
      } else {
        planetWorkspace
      }
    }
    .sheet(isPresented: $projectSheet) {
      VStack {
        HStack { Spacer(); Button("Done") { projectSheet = false }.keyboardShortcut(.cancelAction) }
        ProjectView(folder: s.folder, focus: $planFocus, session: s).id(s.folder)
      }.padding().frame(minWidth: 1050, minHeight: 690).background(Color.night)
    }
    .sheet(isPresented: $runtimeSheet) {
      HStack {
        if let runtime = s.runtime { RuntimeMenu(session: s, runtime: runtime).disabled(busy) }
        Button("Done") { runtimeSheet = false }.keyboardShortcut(.cancelAction)
      }.padding(32)
    }
    .background(Color.night).ignoresSafeArea()
    .preferredColorScheme(.dark).buttonStyle(.plain)
    .task { if !pencils && CommandLine.arguments.contains("--smoke") { await smoke(s) } }
    .onChange(of: s.folder) { _, _ in planFocus = "." }
    .alert(
      "Runtime switch failed",
      isPresented: Binding(get: { s.switchError != nil }, set: { if !$0 { s.switchError = nil } })
    ) {
      Button("OK") { s.switchError = nil }
    } message: {
      Text(s.switchError ?? "")
    }
    .sheet(isPresented: $history) { HistoryPicker(s: s, book: book) }
    .sheet(isPresented: $settings) { permissions }
    .alert("Start a fresh conversation?", isPresented: $resetting) {
      Button("Cancel", role: .cancel) {}
      Button("Start fresh") {
        UserDefaults.standard.set("", forKey: SavedThink.lastKey)
        s.clear()
      }
    } message: {
      Text("Completed Think turns remain in History. Your program stays in the editor.")
    }
  }
  @ViewBuilder var activePane: some View {
    switch s.mode {
    case .think: conversation
    case .plan: ProjectView(folder: s.folder, focus: $planFocus, session: s).id(s.folder)
    case .act: editor
    }
  }

  func editSettings() {
    folder = s.folder
    grants = s.grants
    humanGrants = s.humanGrants
    settings = true
  }

  var permissions: some View {
    VStack(alignment: .leading, spacing: 18) {
      Text("Workspace access").font(.title2.bold())
      HStack {
        Text(folder?.path ?? "").lineLimit(2).truncationMode(.middle).textSelection(.enabled)
        Spacer()
        Button("Choose…") {
          let panel = NSOpenPanel()
          panel.canChooseFiles = false
          panel.canChooseDirectories = true
          if panel.runModal() == .OK { folder = panel.url }
        }
      }
      Divider()
      Text("Capabilities").font(.headline)
      Text(
        "Human grants apply to your editor and Plan. Think only reads."
      ).foregroundStyle(.secondary)
      Grid(horizontalSpacing: 32, verticalSpacing: 5) {
        GridRow {
          Text("Executable").frame(maxWidth: .infinity, alignment: .leading)
          Text("Human")
          Text("Think")
        }.font(.headline)
        ForEach(Session.readers + Session.writers, id: \.self) { name in
          GridRow {
            Text(name).font(.body.monospaced()).frame(maxWidth: .infinity, alignment: .leading)
            Toggle(
              "Human " + name,
              isOn: Binding(
                get: { humanGrants.contains(name) },
                set: { enabled in
                  if enabled {
                    humanGrants.insert(name)
                  } else {
                    humanGrants.remove(name)
                    grants.remove(name)
                  }
                })
            ).labelsHidden()
            if Session.writers.contains(name) {
              Text("—").foregroundStyle(.secondary).help("Think cannot write")
            } else {
              Toggle(
                "Think " + name,
                isOn: Binding(
                  get: { grants.contains(name) },
                  set: { enabled in
                    if enabled { grants.insert(name) } else { grants.remove(name) }
                  })
              ).labelsHidden().disabled(!humanGrants.contains(name))
            }
          }
        }
      }
      Text(
        "Claude receives messages and observations, including file contents. Applying changes starts a new session."
      ).foregroundStyle(.secondary)
      HStack {
        Spacer()
        Button("Cancel") { settings = false }.keyboardShortcut(.cancelAction)
        Button("Apply") {
          UserDefaults.standard.set("", forKey: SavedThink.lastKey)
          let target = book?.fresh() ?? s
          if book == nil { s.clear() }
          target.folder = folder ?? s.folder
          target.grants = grants
          target.humanGrants = humanGrants
          settings = false
        }.keyboardShortcut(.defaultAction)
          .disabled(folder == s.folder && grants == s.grants && humanGrants == s.humanGrants)
      }
    }.padding(28).frame(width: 460).buttonStyle(.bordered)
  }
  @ViewBuilder var sessionActions: some View {
    if s.mode == .think {
      Button {
        s.showContext()
      } label: {
        Label("Context", systemImage: "text.alignleft").foregroundStyle(Color.quiet)
      }.help("Show the model's context window").disabled(busy || !s.conversing).padding(.trailing, 12)
      if let runtime = s.runtime {
        RuntimeMenu(session: s, runtime: runtime).disabled(busy)
      }
    }
    if let item = s.saved, s.mode == .think {
      Button {
        s.restore(item)
      } label: {
        Image(systemName: "arrow.clockwise").padding(8)
      }
      .help("Restart runtime and replay saved turns").keyboardShortcut(
        "r", modifiers: [.command, .shift]
      ).disabled(busy)
    }
    Button {
      history = true
    } label: {
      Image(systemName: "clock.arrow.circlepath").foregroundStyle(Color.quiet)
        .padding(.trailing, 14)
    }
    .help("History").accessibilityLabel("History").disabled(busy).keyboardShortcut("y")
    Button {
      resetting = true
    } label: {
      Label("New session", systemImage: "square.and.pencil").foregroundStyle(Color.quiet)
    }
    .keyboardShortcut("n").disabled(busy)
  }
  var busy: Bool { s.busy }
}
