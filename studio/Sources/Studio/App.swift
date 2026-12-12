import SwiftUI

@main struct StudioApp: App {
  @StateObject var session = Session()
  @NSApplicationDelegateAdaptor(AppDelegate.self) var delegate
  var body: some Scene {
    Window("Skyra Studio", id: "studio") {
      Workspace(s: session)
        .frame(minWidth: 920, minHeight: 660)
        .onDisappear { session.clear() }
        .task {
          if CommandLine.arguments.contains("--smoke") { await smoke(session) }
          if CommandLine.arguments.contains("--check-history") { await checkHistory(session) }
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
  @State var settings = false
  @State var resetting = false
  @State var history = false
  @State var folder: URL?
  @State var grants = Set<String>()
  @FocusState var typing: Bool
  var body: some View {
    HStack(spacing: 0) {
      sidebar.frame(width: 300)
      VStack(spacing: 0) {
        header
        if s.mode == .think { conversation } else { editor }
      }
      .background(Color.night)
    }
    .background(Color.night).ignoresSafeArea()
    .preferredColorScheme(.dark).buttonStyle(.plain)
    .sheet(isPresented: $history) { HistoryPicker(s: s) }
    .sheet(isPresented: $settings) { permissions }
    .alert("Start a fresh conversation?", isPresented: $resetting) {
      Button("Cancel", role: .cancel) {}
      Button("Start fresh") { s.clear() }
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
      }.padding(.vertical, 14).disabled(s.busy).keyboardShortcut("o")
      HStack {
        Label("Read only", systemImage: "lock").foregroundStyle(Color.ice)
        Spacer()
        Button {
          editSettings()
        } label: {
          Image(systemName: "slider.horizontal.3")
        }.disabled(s.busy).help("Configure access")
      }.font(.system(size: 13, weight: .medium))
      LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 5), count: 5), spacing: 7)
      {
        ForEach(Session.readers, id: \.self) { name in
          Text(name).font(.system(size: 11, design: .monospaced))
            .frame(maxWidth: .infinity).padding(.vertical, 6)
            .background(.white.opacity(0.065), in: RoundedRectangle(cornerRadius: 5))
            .opacity(s.grants.contains(name) ? 1 : 0.25)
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
      Text("Read-only executables").font(.headline)
      LazyVGrid(
        columns: Array(repeating: GridItem(.flexible(), alignment: .leading), count: 3), spacing: 12
      ) {
        ForEach(Session.readers, id: \.self) { name in
          Toggle(
            name,
            isOn: Binding(
              get: { grants.contains(name) },
              set: { if $0 { grants.insert(name) } else { grants.remove(name) } }))
        }
      }
      Text(
        "Think sends your messages and observations, including file contents, to Claude. Act runs locally. Applying changes clears the conversation and previous results."
      ).foregroundStyle(.secondary)
      HStack {
        Spacer()
        Button("Cancel") { settings = false }.keyboardShortcut(.cancelAction)
        Button("Apply") {
          s.clear()
          s.folder = folder ?? s.folder
          s.grants = grants
          settings = false
        }.keyboardShortcut(.defaultAction)
          .disabled(folder == s.folder && grants == s.grants)
      }
    }.padding(28).frame(width: 460).buttonStyle(.bordered)
  }
  var header: some View {
    HStack(spacing: 4) {
      ForEach(Mode.allCases, id: \.self) { mode in
        Button {
          s.mode = mode
        } label: {
          Label(
            mode.rawValue,
            systemImage: mode == .think
              ? "bubble.left.and.bubble.right" : "chevron.left.forwardslash.chevron.right"
          )
          .font(.system(size: 14, weight: .medium)).padding(.horizontal, 17).padding(.vertical, 10)
          .foregroundStyle(mode == s.mode ? Color.ice : Color.quiet)
          .background(mode == s.mode ? Color.ice.opacity(0.11) : .clear, in: Capsule())
        }.disabled(s.busy).keyboardShortcut(mode == .think ? "1" : "2")
      }
      Spacer()
      if let item = s.saved, s.mode == .think {
        Button {
          s.restore(item)
        } label: {
          Image(systemName: "arrow.clockwise").padding(8)
        }
        .help("Restart runtime and replay saved turns").keyboardShortcut(
          "r", modifiers: [.command, .shift]
        ).disabled(s.busy)
      }
      Button {
        history = true
      } label: {
        Label("History", systemImage: "clock.arrow.circlepath").foregroundStyle(Color.quiet)
          .padding(.trailing, 14)
      }
      .disabled(s.busy).keyboardShortcut("y")
      Button {
        resetting = true
      } label: {
        Label("New session", systemImage: "square.and.pencil").foregroundStyle(Color.quiet)
      }
      .keyboardShortcut("n").disabled(s.busy)
    }.padding(.horizontal, 30).frame(height: 80).overlay(alignment: .bottom) { Divider() }
  }
}
