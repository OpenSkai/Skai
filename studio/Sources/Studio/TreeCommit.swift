import SwiftUI

struct TreeCommit: Codable, Identifiable {
  let id, nonce, treeID, treeRevision, branch, head, message: String
  let changes: [Change]
  struct Change: Codable, Identifiable {
    let node, name, revision, previous, previousID, proposedID, goal: String
    let parents: [String]
    var id: String { node }
  }
  var summary: String {
    let added = changes.filter { $0.previousID.isEmpty }.count
    return "\(added) added · \(changes.count - added) revised"
  }
}

struct TreeDecision: Codable {
  let id, status: String
  let reason, before, after: String?
  let count: Int
}

extension Session {
  func decide(_ proposal: TreeCommit, action: String) async {
    struct Request: Encodable {
      let proposal: TreeCommit
      let action: String
    }
    let id = proposal.id
    guard decisions[id] == nil, deciding.insert(id).inserted else { return }
    reviewErrors[id] = nil
    defer { deciding.remove(id) }
    do {
      let request = Request(proposal: proposal, action: action)
      let decision = try await ProjectHelper.call(
        TreeDecision.self, "decide", folder, input: JSONEncoder().encode(request))
      if chat.contains(where: { $0.proposal?.id == id }) {
        decisions[id] = decision
        if decision.status == "accepted" { accepted(id) }
      }
    } catch {
      reviewErrors[id] = error.localizedDescription
    }
  }
}

struct CommitCard: View {
  @ObservedObject var session: Session
  let proposal: TreeCommit
  var expanded = false
  private var decision: TreeDecision? { session.decisions[proposal.id] }
  var body: some View {
    VStack(alignment: .leading, spacing: 10) {
      HStack {
        Label("Think · Tree commit", systemImage: "point.3.connected.trianglepath.dotted")
          .foregroundStyle(Color.ice)
        Spacer()
        Text(decision?.status.capitalized ?? "Pending")
          .foregroundStyle(decision?.status == "accepted" ? Color.ice : .orange)
      }.font(.subheadline.weight(.semibold))
      Text(verbatim: proposal.message).font(.headline).fixedSize(horizontal: false, vertical: true)
      Text(proposal.summary).foregroundStyle(Color.quiet)
      if let reason = decision?.reason ?? session.reviewErrors[proposal.id] {
        Text(reason).foregroundStyle(.orange).fixedSize(horizontal: false, vertical: true)
      }
      if let after = decision?.after {
        Text("Tree revision  " + String(after.prefix(12))).font(.caption.monospaced())
      }
      HStack {
        if !expanded {
          Button("Inspect") { withAnimation { session.reviewing = proposal } }
        }
        Spacer()
        if decision == nil {
          if session.deciding.contains(proposal.id) {
            ProgressView().controlSize(.small)
          } else {
            Button("Reject") { Task { await session.decide(proposal, action: "reject") } }
            Button("Accept all") { Task { await session.decide(proposal, action: "accept") } }
              .buttonStyle(.borderedProminent).tint(Color.ice).foregroundStyle(Color.night)
          }
        }
      }
    }.padding(14).background(Color.ice.opacity(0.07), in: RoundedRectangle(cornerRadius: 12))
  }
}

struct TreeCommitReview: View {
  @ObservedObject var session: Session
  let proposal: TreeCommit
  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      HStack {
        Text("Review intents").font(.title2.bold())
        Spacer()
        Button { withAnimation { session.reviewing = nil } } label: {
          Image(systemName: "xmark.circle.fill")
        }.buttonStyle(.plain).help("Close review")
      }
      ScrollView {
        VStack(alignment: .leading, spacing: 14) {
          CommitCard(session: session, proposal: proposal, expanded: true)
          Text("Base  " + proposal.branch + "  " + proposal.treeRevision.prefix(12))
            .font(.caption.monospaced()).foregroundStyle(Color.quiet)
          ChangeOutline(changes: proposal.changes, depth: 0)
        }.frame(maxWidth: .infinity, alignment: .leading).textSelection(.enabled)
      }
    }.padding(20).background(Color(0x181926))
  }
}

private struct ChangeOutline: View {
  let changes: [TreeCommit.Change]
  let depth: Int
  var body: some View {
    let groups = Dictionary(grouping: changes.filter { $0.parents.count > depth }) {
      $0.parents[depth]
    }
    VStack(alignment: .leading, spacing: 12) {
      ForEach(changes.filter { $0.parents.count == depth }) { change in
        IntentDiff(change: change)
      }
      ForEach(groups.keys.sorted(), id: \.self) { name in
        VStack(alignment: .leading, spacing: 10) {
          Label(name, systemImage: "folder").font(.subheadline.weight(.medium))
          ChangeOutline(changes: groups[name] ?? [], depth: depth + 1)
            .padding(.leading, depth < 6 ? 14 : 4)
            .overlay(alignment: .leading) { Divider() }
        }
      }
    }
  }
}

private struct IntentDiff: View {
  let change: TreeCommit.Change
  @State private var open = true
  var body: some View {
    DisclosureGroup(isExpanded: $open) {
      VStack(alignment: .leading, spacing: 8) {
        diff("Before", change.previousID.isEmpty ? "No intent" : change.previous, Color.lavender)
        diff("Proposed", change.goal, Color.ice)
      }.padding(.vertical, 6)
    } label: {
      Text(verbatim: change.name).font(.body.monospaced().bold()).help(change.node)
    }
  }
  func diff(_ title: String, _ value: String, _ tint: Color) -> some View {
    VStack(alignment: .leading, spacing: 5) {
      Text(title).font(.caption.bold()).foregroundStyle(tint)
      Text(verbatim: value).fixedSize(horizontal: false, vertical: true)
    }.padding(10).frame(maxWidth: .infinity, alignment: .leading)
      .background(tint.opacity(0.07), in: RoundedRectangle(cornerRadius: 8))
  }
}
