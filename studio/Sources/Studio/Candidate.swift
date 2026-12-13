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
        Text("Choose a function in focus to review its intent and generate a candidate with Act.")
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

struct Candidate: Decodable {
  let tree_id, node, revision, branch, head, name, path, intent, original, candidate: String
  let status: String
  let candidate_sha256: String?
  var legacy: Bool {
    (status == "built" || status == "matched") && samples?.original_varied != true
  }
  let verified, binary, version: String?
  let checks: [ReconstructionReport.Check]?
  let warning: String?
  let samples: SampleCoverage?
  let counterexample: Mismatch?
  var label: String {
    if legacy { return "Reverification needed" }
    switch status {
    case "built": return "Runtime built"
    case "inconclusive": return "Inconclusive · Constant output"
    case "matched": return "Samples matched"
    case "divergent": return "Behavior differs"
    case "failed": return "Checks failed"
    default: return "View reconstruction"
    }
  }
  func reviewReport(at currentHead: String) -> ReconstructionReport {
    guard head != currentHead else { return report }
    return ReconstructionReport(
      candidate: candidate, verified: "", binary: "", version: "", checks: [],
      warning: "The checkout changed. Verify this candidate again before building or applying it.")
  }
  var report: ReconstructionReport {
    ReconstructionReport(
      candidate: candidate, verified: legacy ? "" : (verified ?? ""),
      binary: legacy ? "" : (binary ?? ""),
      version: legacy ? "" : (version ?? ""), checks: legacy ? [] : (checks ?? []),
      candidate_sha256: candidate_sha256,
      warning: legacy
        ? "This result predates output coverage checks. Verify the candidate again before using it."
        : warning, samples: samples,
      counterexample: counterexample)
  }
}

extension ThinkValue {
  var reconstruction: Candidate? {
    guard kind == "reconstruction" else { return nil }
    return try? JSONDecoder().decode(Candidate.self, from: Data(text.utf8))
  }
}

struct CandidatePreview: View {
  let value: Candidate
  var body: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 14) {
        Text("Reconstruction · " + value.name).font(.title2.bold())
        Text(verbatim: value.path).font(.caption.monospaced()).foregroundStyle(Color.quiet)
        Text(verbatim: value.intent)
        Text(
          value.status == "generated" ? "Generated by Act · Unverified at generation" : value.label
        )
        .font(.headline).foregroundStyle(Color.ice)
        EvidenceDetails(report: value.report)
        ForEach(value.report.checks, id: \.name) { check in
          DisclosureGroup {
            Text(verbatim: check.detail).font(.caption.monospaced())
          } label: {
            Label(
              check.name, systemImage: check.passed ? "checkmark.circle.fill" : "xmark.circle.fill"
            )
            .foregroundStyle(check.passed ? Color.ice : Color.orange)
          }
        }
        if !value.report.binary.isEmpty {
          Text(verbatim: value.report.binary).font(.caption.monospaced())
        }
        code("Candidate", value.candidate)
        code("Original", value.original)
      }.frame(maxWidth: .infinity, alignment: .leading).textSelection(.enabled)
    }
  }
  func code(_ label: String, _ text: String) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      Text(label).font(.headline)
      Text(verbatim: text).font(.body.monospaced()).padding(12)
        .frame(maxWidth: .infinity, alignment: .leading).background(
          Color.white.opacity(0.05), in: RoundedRectangle(cornerRadius: 10))
    }
  }
}
