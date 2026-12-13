import SwiftUI

@main struct StudioApp: App {
  @StateObject var session = Session()
  @State private var launched = false
  private var normalLaunch: Bool {
    !CommandLine.arguments.contains("--check-history") && !CommandLine.arguments.contains("--smoke")
  }
  @NSApplicationDelegateAdaptor(AppDelegate.self) var delegate
  var body: some Scene {
    Window("Skyra Studio", id: "studio") {
      Workspace(s: session)
        .frame(minWidth: 920, minHeight: 660)
        .onDisappear { session.clear() }
        .task {
          if CommandLine.arguments.contains("--check-history") { await checkHistory(session) }
          guard normalLaunch, !launched else { return }
          launched = true
          if let item = SavedThink.last(in: session.folder) { session.restore(item) }
        }
        .onChange(of: session.saved?.id) { _, id in
          if normalLaunch, let id { UserDefaults.standard.set(id, forKey: SavedThink.lastKey) }
        }
    }
    .windowStyle(.hiddenTitleBar)
    .defaultSize(width: 1100, height: 760)
    .commands { CommandGroup(replacing: .newItem) {} }
  }
}
final class AppDelegate: NSObject, NSApplicationDelegate {
  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
}

struct Workspace: View {
  @ObservedObject var s: Session
  @State var planFocus = "."
  @State var settings = false
  @State var resetting = false
  @State var history = false
  @State var confirmNativeGo = false
  @StateObject var actorLoader = BootLoader(planning: false)
  @State var targeting: Mode?
  @State var folder: URL?
  @State var grants = Set<String>()
  @State var humanGrants = Set<String>()
  @FocusState var typing: Bool
  @State var composerMonitor: Any?
  var body: some View {
    HStack(spacing: 0) {
      if s.mode != .plan && (s.mode != .think || !s.showingDetails) {
        sidebar.frame(width: 300).transition(.move(edge: .leading))
      }
      VStack(spacing: 0) {
        header
        switch s.mode {
        case .think:
          GeometryReader { geometry in
            HStack(spacing: 0) {
              conversation.frame(
                width: s.showingDetails
                  ? max(360, geometry.size.width * 0.40) : geometry.size.width)
              if let proposal = s.reviewing {
                Divider()
                TreeCommitReview(session: s, proposal: proposal).id(proposal.id)
              } else if s.inspection.showing {
                Divider()
                inspector.transition(.move(edge: .trailing).combined(with: .opacity))
              }
            }
          }
        case .plan:
          ProjectView(folder: s.folder, focus: $planFocus, session: s).id(s.folder)
        case .act:
          Picker("Act", selection: $s.editing) {
            Text("Tree").tag(false)
            Text("Starlark editor").tag(true)
          }.labelsHidden().pickerStyle(.segmented).frame(width: 250).padding(.top, 14).disabled(
            busy)
          if s.editing {
            editor
          } else {
            BootPanel(loader: actorLoader, humanGrants: s.humanGrants) { _ in }.disabled(s.busy)
          }
        }
      }
      .background(Color.night)
    }
    .background(Color.night).ignoresSafeArea()
    .preferredColorScheme(.dark).buttonStyle(.plain)
    .task { if CommandLine.arguments.contains("--smoke") { await smoke(s, loader: actorLoader) } }
    .onChange(of: s.folder, initial: true) { _, folder in refresh(folder) }
    .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification))
    { _ in refresh(s.folder) }
    .onDisappear {
      actorLoader.stop()
    }
    .onChange(of: s.folder) { _, _ in planFocus = "." }
    .alert(
      "Runtime switch failed",
      isPresented: Binding(get: { s.switchError != nil }, set: { if !$0 { s.switchError = nil } })
    ) {
      Button("OK") { s.switchError = nil }
    } message: {
      Text(s.switchError ?? "")
    }
    .sheet(isPresented: $history) { HistoryPicker(s: s) }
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
  var sidebar: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack(spacing: 10) {
        Image(systemName: "sparkle").font(.system(size: 25)).foregroundStyle(Color.ice)
        Text("Skyra").font(.system(size: 24, weight: .semibold, design: .rounded))
        Spacer()
      }.padding(.top, 55)
      Spacer()
      Button {
        s.mode = .plan
      } label: {
        HStack {
          Label("Project tree", systemImage: "point.3.connected.trianglepath.dotted")
          Spacer()
          Image(systemName: "arrow.up.right")
        }.padding(12).foregroundStyle(Color.ice).background(
          Color.ice.opacity(0.08), in: RoundedRectangle(cornerRadius: 10))
      }.keyboardShortcut("4").padding(.bottom, 12)
      references
      Text("WORKSPACE").tracking(1.8).font(.system(size: 10, weight: .bold)).foregroundStyle(
        Color.quiet)
      Button {
        editSettings()
      } label: {
        HStack {
          Image(systemName: "folder").foregroundStyle(Color.ice)
          Text(s.folder.lastPathComponent).font(.system(size: 15, weight: .medium)).lineLimit(1)
          Spacer()
          Image(systemName: "chevron.up.chevron.down").font(.caption)
        }.padding(13).background(.white.opacity(0.055), in: RoundedRectangle(cornerRadius: 10))
      }.padding(.vertical, 14).disabled(busy).keyboardShortcut("o")
      HStack {
        Label(
          s.mode == .think
            ? "Think · Read only" : (s.canWrite ? "Human · Writes enabled" : "Human · Read only"),
          systemImage: s.mode != .think && s.canWrite ? "pencil" : "lock"
        )
        .foregroundStyle(Color.ice)
        Spacer()
        Button {
          editSettings()
        } label: {
          Image(systemName: "slider.horizontal.3")
        }.disabled(busy).help("View all capabilities")
      }.font(.system(size: 13, weight: .medium))
      LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 5), count: 5), spacing: 7)
      {
        ForEach(Session.readers + (s.mode == .think ? [] : Session.writers), id: \.self) { name in
          Text(name).font(.system(size: 11, design: .monospaced))
            .frame(maxWidth: .infinity).padding(.vertical, 6)
            .background(.white.opacity(0.065), in: RoundedRectangle(cornerRadius: 5))
            .opacity((s.mode == .think ? s.grants : s.humanGrants).contains(name) ? 1 : 0.25)
        }
      }.padding(.top, 14)
      Spacer().frame(height: 34)
    }.padding(.horizontal, 24).background(alignment: .top) {
      Dusk(calls: (s.mode == .think ? s.chat : s.results).filter { $0.kind == "exec" }.count)
        .frame(maxWidth: .infinity, maxHeight: .infinity).padding(.bottom, 213)
    }.background(Color(0x141522))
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
        "Human grants apply to your editor and trees you run. Think can propose changes and only run checked read tools."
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
              Text("—").foregroundStyle(.secondary).help("Think can only propose this tool")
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
        "Claude receives messages and observations, including file contents. Applying changes clears the current session."
      ).foregroundStyle(.secondary)
      HStack {
        Spacer()
        Button("Cancel") { settings = false }.keyboardShortcut(.cancelAction)
        Button("Apply") {
          UserDefaults.standard.set("", forKey: SavedThink.lastKey)
          s.clear()
          s.folder = folder ?? s.folder
          s.grants = grants
          s.humanGrants = humanGrants
          settings = false
        }.keyboardShortcut(.defaultAction)
          .disabled(folder == s.folder && grants == s.grants && humanGrants == s.humanGrants)
      }
    }.padding(28).frame(width: 460).buttonStyle(.bordered)
  }
  var header: some View {
    HStack(spacing: 4) {
      ForEach(Mode.allCases, id: \.self) { mode in
        Button {
          if mode == .act && s.running != .act { s.editing = false }
          s.mode = mode
        } label: {
          Label(
            mode.rawValue,
            systemImage: s.running == mode || (mode == .act && actorLoader.running)
              ? "hourglass" : mode.icon
          )
          .font(.system(size: 14, weight: .medium)).padding(.horizontal, 15).padding(
            .vertical, 10
          )
          .foregroundStyle(mode == s.mode || targeting == mode ? Color.ice : Color.quiet)
          .background(
            Color.ice.opacity(targeting == mode ? 0.25 : mode == s.mode ? 0.11 : 0), in: Capsule()
          )
        }.keyboardShortcut(mode == .think ? "1" : mode == .plan ? "2" : "3")
          .help(
            mode == .plan
              ? "Inspect the workspace"
              : mode == .act ? "Drop a YAML tree here" : "Open conversation"
          )
          .dropDestination(for: URL.self) { urls, _ in
            pass(urls, to: mode)
          } isTargeted: { over in
            targeting = over && mode == .act ? mode : nil
          }
      }
      Spacer()
      if s.mode == .plan {
        Button {
          s.nextFocus = planFocus
          s.mode = .think
        } label: {
          Label("Use in Think", systemImage: "scope").foregroundStyle(Color.ice)
        }
        .disabled(busy || !s.grants.isSuperset(of: ["ls", "cat"]))
        .help(
          "Use this directory for Think’s project queries on your next message. Requires ls and cat."
        ).padding(.trailing, 12)
        Button {
          editSettings()
        } label: {
          Label("Workspace", systemImage: "folder").foregroundStyle(Color.ice)
        }.disabled(busy).keyboardShortcut("o").padding(.trailing, 12)
      }
      if s.mode == .think {
        if let runtime = s.runtime {
          RuntimeMenu(session: s, runtime: runtime).disabled(busy)
        }
        Button {
          withAnimation(.easeInOut(duration: 0.22)) {
            if s.reviewing != nil {
              s.reviewing = nil
              if !s.inspection.showing { s.inspection.focus(s.inspection.current, follow: true) }
            } else if s.inspection.showing {
              s.inspection.close()
            } else {
              s.inspection.focus(s.inspection.current, follow: true)
            }
          }
        } label: {
          Label("Context", systemImage: "sidebar.right").foregroundStyle(
            s.inspection.showing ? Color.ice : Color.quiet)
        }.help("Inspect variables and held values").padding(.trailing, 8)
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
    }.padding(.horizontal, 30).frame(height: 80).overlay(alignment: .bottom) { Divider() }
  }
}
