import SwiftUI

struct EligibleFunctions: Decodable, Sendable {
  let revision: String
  let ids: [String]
  let blocked: [String: String]
  let diagnostics: [String: String]
}

struct ReconstructionPicker: View {
  @ObservedObject var session: Session
  @ObservedObject var browser: ProjectBrowser
  let snapshot: ProjectSnapshot
  let scope: Set<String>
  @Environment(\.dismiss) var dismiss
  @State private var ids: [String]?
  @State private var blocked: [String: String] = [:]
  @State private var diagnostics: [String: String] = [:]
  @State private var showBlocked = false
  @State private var search = ""
  @State private var error = ""
  @State private var selection: String?
  @State private var source = ""
  @State private var loading = false

  func path(_ id: String) -> String {
    snapshot.project.implementations[snapshot.project.nodes[id]?.implementation ?? ""]?.path ?? ""
  }

  @ViewBuilder func functionLabel(_ id: String) -> some View {
    Text(verbatim: snapshot.project.nodes[id]?.signature ?? "").font(.body.monospaced())
    Text(verbatim: path(id)).font(.caption).foregroundStyle(Color.quiet)
  }

  func choose(_ id: String) async {
    guard let key = snapshot.project.nodes[id]?.implementation,
      let code = snapshot.project.implementations[key]
    else { return }
    loading = true
    defer { loading = false }
    do {
      source = try await ProjectHelper.call(
        String.self, "source", browser.folder,
        input: JSONEncoder().encode(code))
      browser.selected = id
      selection = id
    } catch { self.error = error.localizedDescription }
  }

  var body: some View {
    if let id = selection, let slot = snapshot.project.nodes[id] {
      ReconstructionView(
        session: session, browser: browser, snapshot: snapshot, id: id, slot: slot,
        intent: snapshot.project.intents[slot.intent ?? ""] ?? "", source: source, path: path(id))
    } else {
      VStack(alignment: .leading, spacing: 14) {
        HStack {
          Text("Reconstruction").font(.title2.bold())
          Spacer()
          Button("Close") { dismiss() }.keyboardShortcut(.cancelAction)
        }
        Text("Choose a function in focus to review its intent and reconstruct it.")
        if !error.isEmpty { Text(error).foregroundStyle(.orange) }
        if let ids {
          TextField("Search functions and paths", text: $search).textFieldStyle(.roundedBorder)
          Picker("Eligibility", selection: $showBlocked) {
            Text("Eligible · \(ids.count)").tag(false)
            Text("Blocked · \(blocked.count)").tag(true)
          }.pickerStyle(.segmented).labelsHidden()
          let visible =
            showBlocked
            ? blocked.keys.sorted { a, b in
              (snapshot.project.nodes[a]?.name ?? "", a) < (
                snapshot.project.nodes[b]?.name ?? "", b
              )
            } : ids
          let matches = visible.filter { id in
            search.isEmpty
              || (snapshot.project.nodes[id]?.name ?? "").localizedCaseInsensitiveContains(search)
              || path(id).localizedCaseInsensitiveContains(search)
              || (blocked[id] ?? "").localizedCaseInsensitiveContains(search)
              || (diagnostics[id] ?? "").localizedCaseInsensitiveContains(search)
          }
          if matches.isEmpty {
            Text(
              !showBlocked && ids.isEmpty
                ? "Try clearing directory focus. Eligible Go functions need a saved intent, one string input and an int, bool or string result. Methods and unsupported dependencies are excluded."
                : "No functions match your search."
            )
            .foregroundStyle(Color.quiet)
          }
          ScrollView {
            LazyVStack(alignment: .leading, spacing: 8) {
              ForEach(matches, id: \.self) { id in
                if let reason = blocked[id] {
                  VStack(alignment: .leading, spacing: 6) {
                    functionLabel(id)
                    Label(reason, systemImage: "info.circle").foregroundStyle(.orange)
                    if let detail = diagnostics[id] {
                      DisclosureGroup("Compiler details") {
                        Text(verbatim: detail).font(.caption.monospaced()).textSelection(.enabled)
                      }
                    }
                  }.frame(maxWidth: .infinity, alignment: .leading).padding(12)
                    .background(Color.ice.opacity(0.07), in: RoundedRectangle(cornerRadius: 10))
                } else {
                  Button {
                    Task { await choose(id) }
                  } label: {
                    VStack(alignment: .leading, spacing: 6) {
                      functionLabel(id)
                      if snapshot.project.nodes[id]?.intentSource == "comment" {
                        Text("Comment · Awaiting human review").font(.caption).foregroundStyle(
                          .orange)
                      }
                    }.frame(maxWidth: .infinity, alignment: .leading).padding(12)
                      .background(Color.ice.opacity(0.07), in: RoundedRectangle(cornerRadius: 10))
                  }.buttonStyle(.plain)
                }
              }
            }
          }.disabled(loading)
        } else if error.isEmpty {
          ProgressView("Finding eligible functions…")
        }
        Spacer()
      }.padding(22).frame(width: 670, height: 500).background(Color.night).preferredColorScheme(
        .dark
      )
      .task {
        do {
          let result = try await ProjectHelper.call(
            EligibleFunctions.self, "candidates", browser.folder)
          guard result.revision == snapshot.project.revision else {
            error = "The tree changed. Refresh Working tree and reopen Reconstruction."
            return
          }
          diagnostics = result.diagnostics
          blocked = result.blocked.filter { scope.contains($0.key) }
          ids = result.ids.filter { scope.contains($0) }.sorted {
            (snapshot.project.nodes[$0]?.name ?? "", path($0)) < (
              snapshot.project.nodes[$1]?.name ?? "", path($1)
            )
          }
        } catch { self.error = error.localizedDescription }
      }
    }
  }
}
