import SwiftUI

struct ReconstructionRequest: Encodable {
  let treeID, node, revision, branch, head, candidate, verified: String
}

struct ReconstructionReport: Decodable, Sendable {
  struct Check: Decodable, Sendable {
    let name, detail: String
    let passed: Bool
  }
  let candidate, verified, binary, version: String
  let checks: [Check]
}

struct ReconstructionView: View {
  @ObservedObject var session: Session
  @ObservedObject var browser: ProjectBrowser
  let snapshot: ProjectSnapshot
  let id: String
  let slot: ProjectSlot
  let intent, source, path: String
  @Environment(\.dismiss) var dismiss
  @State var report: ReconstructionReport? = nil
  @State var checks: [ReconstructionReport.Check] = []
  @State private var running = ""
  @State private var error = ""
  @State private var confirmApply = false

  func run(_ op: String, _ title: String) {
    guard running.isEmpty else { return }
    running = title
    error = ""
    let request = ReconstructionRequest(
      treeID: snapshot.project.id, node: id, revision: slot.revision, branch: snapshot.branch,
      head: snapshot.head, candidate: report?.candidate ?? "", verified: report?.verified ?? "")
    Task {
      defer { running = "" }
      do {
        let result = try await ProjectHelper.call(
          ReconstructionReport.self, op, browser.folder, input: JSONEncoder().encode(request))
        if op == "apply" {
          dismiss()
          await browser.load()
          return
        }
        report = result
        if op != "build" { checks = result.checks }
      } catch { self.error = error.localizedDescription }
    }
  }
  func implementation(_ title: String, _ text: String) -> some View {
    VStack(alignment: .leading, spacing: 8) {
      Text(title).font(.headline)
      ScrollView {
        Text(verbatim: text).font(.system(size: 12, design: .monospaced)).textSelection(.enabled)
          .frame(maxWidth: .infinity, alignment: .leading).padding(12)
      }.frame(maxWidth: .infinity).background(
        .white.opacity(0.055), in: RoundedRectangle(cornerRadius: 10))
    }
  }
  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      HStack {
        Text("Reconstruct " + slot.name).font(.title2.bold())
        Spacer()
        Text("Node " + slot.revision.prefix(9)).font(.caption.monospaced()).foregroundStyle(
          Color.quiet)
      }
      Text(verbatim: path).font(.caption.monospaced()).foregroundStyle(Color.quiet).textSelection(
        .enabled)
      ScrollView {
        Text(verbatim: intent).frame(maxWidth: .infinity, alignment: .leading).textSelection(
          .enabled)
      }.frame(maxHeight: 58)
      HStack(spacing: 12) {
        implementation("Current", source)
        implementation(
          "Candidate",
          report?.candidate
            ?? "Act receives the intent, signature and allowed dependency interfaces in a fresh Claude session. It can only write the candidate in a temporary folder."
        )
      }
      if !checks.isEmpty {
        ScrollView {
          VStack(alignment: .leading, spacing: 6) {
            ForEach(checks, id: \.name) { check in
              DisclosureGroup {
                Text(verbatim: check.detail.isEmpty ? "Completed successfully" : check.detail).font(
                  .caption.monospaced()
                ).textSelection(.enabled)
                  .frame(maxWidth: .infinity, alignment: .leading)
              } label: {
                Label(
                  check.name,
                  systemImage: check.passed ? "checkmark.circle.fill" : "xmark.circle.fill"
                )
                .foregroundStyle(check.passed ? Color.ice : Color.orange)
              }
            }
          }
        }.frame(maxHeight: 102)
      }
      if !running.isEmpty {
        HStack {
          ProgressView().controlSize(.small)
          Text(running)
        }
      } else if !error.isEmpty {
        ScrollView {
          Text(verbatim: error).foregroundStyle(.orange).textSelection(.enabled).frame(
            maxWidth: .infinity, alignment: .leading)
        }.frame(maxHeight: 62)
      } else if let report {
        if !report.binary.isEmpty {
          Button("Show runtime " + report.version + " in Finder") {
            NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: report.binary)])
          }
          .foregroundStyle(Color.ice)
          if session.runtime == nil {
            Text("Open a Think conversation and choose this binary from the Runtime menu.").font(
              .caption)
          }
        } else if !report.verified.isEmpty {
          Text("5,470 sample inputs matched. Building leaves the source file unchanged.").font(
            .callout)
        } else {
          Text(
            "Verify runs native Go tests in a temporary module copy with your account’s permissions. Review the code first."
          ).font(.callout)
        }
      } else {
        Text(
          "This experiment supports pure Go functions taking one string and returning int, bool or string."
        ).font(.callout)
      }
      Divider()
      HStack {
        Button(report == nil || report?.binary.isEmpty == false ? "Close" : "Reject") { dismiss() }
          .keyboardShortcut(.cancelAction)
        Spacer()
        if let report {
          if report.verified.isEmpty {
            Button("Try again") { run("reconstruct", "Reconstructing with Act…") }
            Button("Verify") { run("verify", "Compiling, testing and comparing behavior…") }
              .buttonStyle(.borderedProminent)
          } else {
            Button("Apply to source…") { confirmApply = true }
            if report.binary.isEmpty {
              Button("Accept and build runtime") {
                run("build", "Building a replacement Think runtime…")
              }.buttonStyle(.borderedProminent)
            } else if session.runtime != nil {
              Button("Switch Think to " + report.version) {
                dismiss()
                session.switchRuntime(to: URL(fileURLWithPath: report.binary))
                session.mode = .think
              }.buttonStyle(.borderedProminent).disabled(session.busy)
            }
          }
        } else {
          Button("Generate with Act") { run("reconstruct", "Reconstructing with Act…") }
            .buttonStyle(.borderedProminent)
        }
      }.disabled(!running.isEmpty)
    }.padding(24).frame(width: 800, height: 600).background(Color.night).preferredColorScheme(.dark)
      .buttonStyle(.bordered)
      .interactiveDismissDisabled(!running.isEmpty)
      .alert("Replace " + slot.name + " in " + path + "?", isPresented: $confirmApply) {
        Button("Cancel", role: .cancel) {}
        Button("Replace function") { run("apply", "Updating the source file…") }
      } message: {
        Text(
          "This edits the Go file in your working tree. Runtime rollback does not undo source edits."
        )
      }
  }
}
