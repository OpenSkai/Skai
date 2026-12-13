import SwiftUI

struct TreeCommit: Codable, Identifiable {
  let id, nonce, treeID, treeRevision, branch, head, message: String
  let changes: [Change]
  let batch: String?
  let decisions: [DecisionRecord]?
  struct DecisionRecord: Codable {
    let node: String?
    let question, recommendation, reasoning, confidence: String
    let alternatives: [String]
    let evidence: [Citation]
    struct Citation: Codable {
      let ref, tool, snapshot: String
    }
  }
  struct ImplementationReview: Codable {
    let ref, status, intent, details: String
    struct Plan: Codable {
      let previous, intent: String
      let allowed: [Allowance]?
      struct Allowance: Codable {
        let key: String
        let decision: Int
      }
    }
    let plan: Plan?
    let differences, unexplained: Int?
    var ready: Bool { status == "matched" || status == "intentional" }
    let compared: Int?
    let challenge_sha256: String?
  }
  var blocked: Bool { batch != nil && changes.contains { $0.source?.ready != true } }
  struct Change: Codable, Identifiable {
    let node, name, revision, previous, previousID, proposedID, goal: String
    let parents: [String]
    let source: ImplementationReview?
    var id: String { node }
  }
  var differences: Int { changes.reduce(0) { $0 + ($1.source?.differences ?? 0) } }
  var summary: String {
    if changes.contains(where: { $0.source?.plan != nil }) {
      let revised = changes.compactMap { $0.source?.plan }.filter { $0.intent != $0.previous }.count
      let total = changes.reduce(0) { $0 + ($1.source?.compared ?? 0) }
      let unknown = changes.reduce(0) { $0 + ($1.source?.unexplained ?? 0) }
      return "\(revised) intents revised · \(total - differences) samples preserved · \(differences) changed · \(unknown) unexplained"
    }
    if batch != nil {
      let files = Set(changes.map { $0.parents }).count
      let matched = changes.filter { $0.source?.status == "matched" }.count
      return "\(files) \(files == 1 ? "file" : "files") · \(matched) of \(changes.count) matched"
    }
    let added = changes.filter { $0.previousID.isEmpty }.count
    return "\(added) added · \(changes.count - added) revised"
  }
}

struct TreeDecision: Codable {
  let id, status: String
  let reason, before, after, superseded_by: String?
  let count: Int
}

extension Session {
  func decide(_ proposal: TreeCommit, action: String) async {
    struct Request: Encodable {
      let proposal: TreeCommit
      let action: String
      let recheck: TreeCommit?
    }
    let id = proposal.id
    guard decisions[id] == nil, deciding.insert(id).inserted else { return }
    reviewErrors[id] = nil
    defer { deciding.remove(id) }
    do {
      let request = Request(proposal: proposal, action: action, recheck: action == "accept" ? rechecks[id] : nil)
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
  private var checked: TreeCommit { session.rechecks[proposal.id] ?? proposal }
  private var decision: TreeDecision? { session.decisions[proposal.id] }
  var body: some View {
    VStack(alignment: .leading, spacing: 10) {
      HStack {
        Label(proposal.batch == nil ? "Think · Tree commit" : "Think · Implementation commit", systemImage: "point.3.connected.trianglepath.dotted")
          .foregroundStyle(Color.ice)
        Spacer()
        Text(decision?.status.capitalized ?? (checked.blocked ? "Blocked" : "Pending"))
          .foregroundStyle(decision?.status == "superseded" ? Color.quiet : (decision?.status == "accepted" ? Color.ice : .orange))
      }.font(.subheadline.weight(.semibold))
      Text(verbatim: proposal.message).font(.headline).fixedSize(horizontal: false, vertical: true)
      Text(checked.summary).foregroundStyle(checked.differences > 0 ? Color.orange : Color.quiet)
      if decision == nil && checked.differences > 0 && !checked.blocked {
        Label("This commit changes behavior. Review the cases and decisions below.", systemImage: "exclamationmark.triangle")
          .foregroundStyle(.orange)
      }
      if let records = proposal.decisions, !records.isEmpty {
        Label("Decisions · " + String(records.count), systemImage: "text.book.closed")
          .font(.subheadline).foregroundStyle(Color.ice)
      }
      if proposal.batch != nil {
        ForEach(checked.changes) { change in
          if let review = change.source {
            HStack {
              Image(systemName: review.status == "matched" ? "checkmark.circle" : "exclamationmark.triangle")
                .foregroundStyle(review.status == "matched" ? Color.ice : Color.orange)
              Text(verbatim: change.name).font(.callout.monospaced())
              Spacer()
              Text(review.status.capitalized + "  " + review.ref).foregroundStyle(Color.quiet)
            }
          }
        }
        if decision == nil {
          Text(checked.blocked ? "Some checks failed. Inspect the evidence before revising this batch." :
            "Acceptance updates the workspace source and Skyra tree together.")
            .font(.caption).foregroundStyle(Color.quiet)
        }
      }
      if session.rechecks[proposal.id] != nil {
        Label("Rechecked against the updated workspace", systemImage: "arrow.clockwise")
          .font(.caption).foregroundStyle(Color.quiet)
      }
      if let reason = decision?.reason ?? session.reviewErrors[proposal.id] {
        Text(reason).foregroundStyle(decision?.status == "superseded" ? Color.quiet : Color.orange).fixedSize(horizontal: false, vertical: true)
      }
      if let after = decision?.after {
        Text("Tree revision  " + String(after.prefix(12))).font(.caption.monospaced())
      }
      HStack {
        if proposal.batch != nil && decision == nil {
          Button("Reverify") { Task { await session.reverify(proposal) } }
            .disabled(!session.nativeGo || session.deciding.contains(proposal.id))
            .help("Run native Go checks against the current module without applying the changes")
          if !session.nativeGo { Text("Enable Native Go in Think").font(.caption).foregroundStyle(Color.quiet) }
        }
        Spacer()
        if decision == nil {
          if session.deciding.contains(proposal.id) {
            ProgressView().controlSize(.small)
          } else {
            Button("Reject") { Task { await session.decide(proposal, action: "reject") } }
            if !checked.blocked {
              Button(proposal.batch == nil ? "Accept all" : "Accept commit") { Task { await session.decide(proposal, action: "accept") } }
              .buttonStyle(.borderedProminent).tint(Color.ice).foregroundStyle(Color.night)
            }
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
        Text(proposal.batch == nil ? "Review intents" : "Review implementations").font(.title2.bold())
        Spacer()
        Button { withAnimation { session.reviewing = nil } } label: {
          Image(systemName: "xmark.circle.fill")
        }.buttonStyle(.plain).help("Close review")
      }
      ScrollView {
        VStack(alignment: .leading, spacing: 14) {
          CommitCard(session: session, proposal: proposal)
          let checked = session.rechecks[proposal.id] ?? proposal
          Text("Base  " + proposal.branch + "  " + checked.treeRevision.prefix(12))
            .font(.caption.monospaced()).foregroundStyle(Color.quiet)
          DecisionNotes(session: session, proposal: proposal)
          ChangeOutline(changes: checked.changes, depth: 0)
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
        ChangeDiff(change: change)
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

private struct ChangeDiff: View {
  let change: TreeCommit.Change
  @State private var open = true
  var body: some View {
    DisclosureGroup(isExpanded: $open) {
      VStack(alignment: .leading, spacing: 8) {
        if let source = change.source {
          if let plan = source.plan, plan.previous != plan.intent {
            diff("Previous intent", plan.previous.isEmpty ? "No intent" : plan.previous, Color.lavender)
            diff("Proposed intent", plan.intent, Color.ice)
          } else {
            Text(verbatim: source.intent).font(.callout)
          }
          Text(verbatim: source.details).font(.caption.monospaced())
            .foregroundStyle(source.status == "matched" ? Color.quiet : Color.orange)
            .fixedSize(horizontal: false, vertical: true)
        }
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
      Text(verbatim: value).font(change.source == nil ? .body : .callout.monospaced()).fixedSize(horizontal: false, vertical: true)
    }.padding(10).frame(maxWidth: .infinity, alignment: .leading)
      .background(tint.opacity(0.07), in: RoundedRectangle(cornerRadius: 8))
  }
}

struct ApprovalReceipt: Decodable {
  let id: String
  let argv: [String]
}

extension Session {
  var openReviews: [TreeCommit] {
    chat.reversed().compactMap { event in
      guard let proposal = event.proposal, decisions[proposal.id] == nil else { return nil }
      return proposal
    }
  }

  func reverify(_ proposal: TreeCommit) async {
    let id = proposal.id
    guard nativeGo, proposal.batch != nil, decisions[id] == nil, deciding.insert(id).inserted else { return }
    let owner = sessionID
    reviewErrors[id] = nil
    defer { deciding.remove(id) }
    do {
      let checked = try await ProjectHelper.call(
        TreeCommit.self, "reverify", folder, input: JSONEncoder().encode(proposal))
      if owner == sessionID { rechecks[id] = checked }
    } catch {
      if owner == sessionID { reviewErrors[id] = error.localizedDescription }
    }
  }
}

struct PendingApprovals: View {
  @ObservedObject var session: Session
  @State private var expanded = true
  var body: some View {
    let rows = session.openReviews
    let blocked = rows.filter { (session.rechecks[$0.id] ?? $0).blocked }.count
    if !rows.isEmpty {
      DisclosureGroup(isExpanded: $expanded) {
        ScrollView {
          VStack(spacing: 2) {
            ForEach(rows) { proposal in
              ApprovalRow(session: session, proposal: proposal)
            }
          }
        }.frame(height: CGFloat(min(3, rows.count)) * 36)
      } label: {
        HStack {
          Label("Pending approvals", systemImage: "checklist")
          Text(String(rows.count - blocked)).monospacedDigit().foregroundStyle(Color.ice)
          if blocked > 0 { Text("·  \(blocked) blocked").foregroundStyle(.orange) }
        }.font(.callout.weight(.semibold))
      }.padding(12).background(Color.ice.opacity(0.05), in: RoundedRectangle(cornerRadius: 12))
        .padding(.horizontal, 36)
    }
  }
}

struct ApprovalRow: View {
  @ObservedObject var session: Session
  let proposal: TreeCommit
  var body: some View {
    let decision = session.decisions[proposal.id]
    let checked = session.rechecks[proposal.id] ?? proposal
    Button {
      withAnimation { session.reviewing = proposal }
    } label: {
      HStack(spacing: 9) {
        Text(session.receiptRefs[proposal.id] ?? String(proposal.id.prefix(7)))
          .font(.callout.monospaced()).foregroundStyle(Color.ice)
        Text(proposal.batch == nil ? "Intents" : "Apply").foregroundStyle(Color.quiet)
        Text(verbatim: proposal.changes.map(\.name).joined(separator: ", ")).lineLimit(1)
        Spacer(minLength: 2)
        if let decision {
          Text(decision.status.capitalized).foregroundStyle(Color.quiet)
        } else if checked.blocked {
          Text("Blocked").foregroundStyle(.orange)
        } else if checked.differences > 0 {
          Text("Behavior change").foregroundStyle(.orange)
        }
        Image(systemName: "chevron.right").font(.caption).foregroundStyle(Color.quiet)
      }.padding(.horizontal, 8).frame(height: 34).contentShape(Rectangle())
        .background(Color.ice.opacity(session.reviewing?.id == proposal.id ? 0.12 : 0.03),
                    in: RoundedRectangle(cornerRadius: 7))
    }.buttonStyle(.plain).help(proposal.message)
  }
}

struct DecisionNotes: View {
  @ObservedObject var session: Session
  let proposal: TreeCommit
  var node: String? = nil

  var body: some View {
    let notes = (proposal.decisions ?? []).filter { node == nil || $0.node == nil || $0.node == node }
    ForEach(notes.indices, id: \.self) { index in
      let note = notes[index]
      VStack(alignment: .leading, spacing: 9) {
        let scope = proposal.changes.first(where: { $0.node == note.node })?.name ?? "Whole commit"
        Text(verbatim: "Decision " + String(index + 1) + " · " + scope + " · " + note.confidence + " confidence")
          .font(.caption).foregroundStyle(Color.ice)
        Text(verbatim: note.question).font(.headline)
        Text(verbatim: "Options · " + note.alternatives.joined(separator: " / ")).foregroundStyle(Color.quiet)
        Text(verbatim: "Recommendation · " + note.recommendation).bold()
        Text(verbatim: note.reasoning)
        ForEach(note.evidence.indices, id: \.self) { i in
          let item = note.evidence[i]
          DisclosureGroup(item.tool + "  " + item.ref) {
            Text(verbatim: item.snapshot).font(.caption.monospaced()).textSelection(.enabled)
              .frame(maxWidth: .infinity, alignment: .leading)
          }
        }
        Button("Ask Think to reconsider") {
          if !session.draft.isEmpty { session.draft += "\n" }
          session.draft += "Reconsider “" + note.question + "” for " + scope + " in " + proposal.message
            + ". What evidence would change your recommendation of “" + note.recommendation + "”?"
          session.reviewing = nil
          session.mode = .think
        }
      }.fixedSize(horizontal: false, vertical: true).padding(12)
        .background(Color.ice.opacity(0.05), in: RoundedRectangle(cornerRadius: 10))
    }
  }
}
