import SwiftUI

@main enum Program {
  @MainActor static func main() {
    if Launcher.isThis { Launcher.main() } else { StudioApp.main() }
  }
}
struct StudioApp: App {
  @NSApplicationDelegateAdaptor(AppDelegate.self) var delegate
  init() { Ink.prepare() }
  var body: some Scene {
    Window("Skai Pencils", id: "studio") {
      PencilWorkspace()
        .frame(minWidth: 920, minHeight: 660)
    }
    .windowStyle(.hiddenTitleBar)
    .defaultSize(width: 1280, height: 820)
    .commands { CommandGroup(replacing: .newItem) {} }
  }
}
final class AppDelegate: NSObject, NSApplicationDelegate {
  // The app's Info.plist is for the launcher, which has no icon in the Dock. Studio has.
  func applicationWillFinishLaunching(_ notification: Notification) {
    if NSApp.setActivationPolicy(.regular) { NSApp.activate(ignoringOtherApps: true) }
  }
  func applicationDidFinishLaunching(_ notification: Notification) { Ink.shared?.launched() }
  func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
    Ink.shared?.quit() ?? .terminateNow
  }
  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
}

struct Workspace: View {
  @ObservedObject var s: Session
  let book: PencilBook
  @State var planFocus = "."
  @State var settings = false
  @State var history = false
  @State var folder: URL?
  @State var grants = Set<String>()
  @State var humanGrants = Set<String>()
  @State var projectSheet = false
  @State var runtimeSheet = false
  var body: some View {
    PencilCanvas(session: s, book: book) { action in
      switch action {
      case "history": history = true
      case "access": editSettings()
      case "plan": projectSheet = true
      case "runtime": runtimeSheet = true
      default: break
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
        if let runtime = s.runtime { RuntimeMenu(session: s, runtime: runtime).disabled(s.busy) }
        Button("Done") { runtimeSheet = false }.keyboardShortcut(.cancelAction)
      }.padding(32)
    }
    .background(Color.night).ignoresSafeArea()
    .preferredColorScheme(.dark).buttonStyle(.plain)
    .onChange(of: s.folder) { _, _ in planFocus = "." }
    .alert(
      "Runtime switch failed",
      isPresented: Binding(get: { s.switchError != nil }, set: { if !$0 { s.switchError = nil } })
    ) {
      Button("OK") { s.switchError = nil }
    } message: {
      Text(s.switchError ?? "")
    }
    .sheet(isPresented: $history) { HistoryPicker(book: book) }
    .sheet(isPresented: $settings) { permissions }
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
          let target = book.fresh()
          target.folder = folder ?? s.folder
          target.grants = grants
          target.humanGrants = humanGrants
          settings = false
        }.keyboardShortcut(.defaultAction)
          .disabled(folder == s.folder && grants == s.grants && humanGrants == s.humanGrants)
      }
    }.padding(28).frame(width: 460).buttonStyle(.bordered)
  }
}
