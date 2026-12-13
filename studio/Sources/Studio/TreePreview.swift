import SwiftUI

struct PlanNode: Decodable, Sendable {
  let goal: String
  let image: String
  let directory: String
  let executables: [String]
  let children: [PlanNode]?
  var count: Int { 1 + (children ?? []).reduce(0) { $0 + $1.count } }

  static func parse(_ source: String) async throws -> PlanNode {
    try await Task.detached {
      let child = Process()
      child.executableURL = Bundle.main.executableURL!.deletingLastPathComponent()
        .appendingPathComponent("skyra-boot")
      child.arguments = ["--inspect"]
      let input = Pipe()
      let output = Pipe()
      child.standardInput = input
      child.standardOutput = output
      child.standardError = output
      try child.run()
      let writer = input.fileHandleForWriting
      // The helper reads the whole document before emitting the decoded tree.
      do {
        try writer.write(contentsOf: Data(source.utf8))
        try writer.close()
      } catch {
        try? writer.close()
        if child.isRunning { child.terminate() }
        throw error
      }
      let data = output.fileHandleForReading.readDataToEndOfFile()
      child.waitUntilExit()
      guard child.terminationStatus == 0 else {
        throw NSError(
          domain: "Skyra", code: 1,
          userInfo: [NSLocalizedDescriptionKey: String(decoding: data, as: UTF8.self)])
      }
      return try JSONDecoder().decode(PlanNode.self, from: data)
    }.value
  }
}

struct TreePreview: View {
  let source: String
  var spec: String?
  var decoded: PlanNode?
  @State private var tree: PlanNode?
  @State private var error = ""
  @State private var page = "Tree"
  @State private var zoom: CGFloat?
  @State private var folded = Set<String>()

  var body: some View {
    VStack(spacing: 10) {
      HStack {
        Picker("View", selection: $page) {
          Text("Tree").tag("Tree")
          Text("YAML").tag("YAML")
          if spec != nil { Text("Spec").tag("Spec") }
        }.labelsHidden().pickerStyle(.segmented).frame(width: spec == nil ? 156 : 220)
        Spacer()
        if let tree, page == "Tree" {
          Text("\(tree.count) " + (tree.count == 1 ? "node" : "nodes")).foregroundStyle(Color.quiet)
          if !folded.isEmpty {
            Button("Expand all") { folded = [] }.buttonStyle(.plain).foregroundStyle(Color.ice)
          }
        }
      }.font(.callout)
      Group {
        if page != "Tree" {
          ScrollView {
            Text(verbatim: page == "Spec" ? spec ?? "" : source)
              .font(.system(.body, design: .monospaced)).textSelection(.enabled)
              .frame(maxWidth: .infinity, alignment: .leading).padding(12)
          }
        } else if let tree {
          TreeDiagram(root: tree, folded: $folded, zoom: $zoom)
        } else if !error.isEmpty {
          Text(verbatim: error).foregroundStyle(Color.orange).textSelection(.enabled).padding(16)
        } else {
          ProgressView().controlSize(.small).padding()
        }
      }.frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color(0x11121c), in: RoundedRectangle(cornerRadius: 12))
    }.task(id: source) {
      tree = decoded
      error = ""
      page = "Tree"
      folded = []
      zoom = nil
      guard decoded == nil else { return }
      do {
        let decoded = try await PlanNode.parse(source)
        if !Task.isCancelled { tree = decoded }
      } catch {
        if !Task.isCancelled { self.error = error.localizedDescription }
      }
    }
  }
}

// A leaf owns one horizontal slot. Parents sit over their visible children.
struct TreeLayout {
  struct Item: Identifiable {
    let id: String
    let node: PlanNode
    let center: CGPoint
    let children: [CGPoint]
  }
  static let card = CGSize(width: 222, height: 112)
  var items: [Item] = []
  var size: CGSize = .zero
  init(_ root: PlanNode, folded: Set<String>) {
    let dx = Self.card.width + 24
    let dy = Self.card.height + 46
    var leaves = 0
    func place(_ node: PlanNode, _ id: String, _ depth: Int) -> CGPoint {
      var children: [CGPoint] = []
      if !folded.contains(id) {
        for (i, child) in (node.children ?? []).enumerated() {
          children.append(place(child, id + "." + String(i), depth + 1))
        }
      }
      let x: CGFloat
      if let first = children.first, let last = children.last {
        x = (first.x + last.x) / 2
      } else {
        x = CGFloat(leaves) * dx + dx / 2
        leaves += 1
      }
      let y = CGFloat(depth) * dy + Self.card.height / 2 + 16
      let center = CGPoint(x: x, y: y)
      items.append(Item(id: id, node: node, center: center, children: children))
      size.height = max(size.height, y + Self.card.height / 2 + 16)
      return center
    }
    _ = place(root, "1", 0)
    size.width = CGFloat(leaves) * dx
  }
}

private struct TreeDiagram: View {
  let root: PlanNode
  @Binding var folded: Set<String>
  @Binding var zoom: CGFloat?
  @State private var detail: String?
  var body: some View {
    let layout = TreeLayout(root, folded: folded)
    GeometryReader { area in
      let fit = min(
        1, area.size.width / layout.size.width, max(1, area.size.height - 38) / layout.size.height)
      let scale = zoom ?? max(0.78, fit)
      VStack(spacing: 0) {
        ScrollView([.horizontal, .vertical]) {
          ZStack(alignment: .topLeading) {
            Canvas { context, _ in
              for item in layout.items {
                let start = CGPoint(x: item.center.x, y: item.center.y + TreeLayout.card.height / 2)
                for child in item.children {
                  let end = CGPoint(x: child.x, y: child.y - TreeLayout.card.height / 2)
                  let mid = (start.y + end.y) / 2
                  var path = Path()
                  path.move(to: start)
                  path.addCurve(
                    to: end, control1: CGPoint(x: start.x, y: mid + 12),
                    control2: CGPoint(x: end.x, y: mid - 12))
                  context.stroke(path, with: .color(Color.ice.opacity(0.62)), lineWidth: 2)
                  context.fill(
                    Path(ellipseIn: CGRect(x: end.x - 3, y: end.y - 3, width: 6, height: 6)),
                    with: .color(Color.ice))
                }
              }
            }
            ForEach(layout.items) { item in
              card(item).position(item.center)
            }
          }.frame(width: layout.size.width, height: layout.size.height)
            .scaleEffect(scale, anchor: .topLeading)
            .frame(
              width: layout.size.width * scale, height: layout.size.height * scale,
              alignment: .topLeading
            )
            .frame(minWidth: area.size.width)
        }.defaultScrollAnchor(UnitPoint(x: 0.5, y: 0))
        Divider()
        HStack(spacing: 14) {
          Text("Select a node for details").foregroundStyle(Color.quiet).lineLimit(1)
          Spacer()
          Button {
            zoom = max(0.1, scale / 1.25)
          } label: {
            Image(systemName: "minus")
          }.help("Zoom out")
          Button {
            zoom = nil
          } label: {
            Text("\(Int((scale*100).rounded()))%").monospacedDigit()
          }.help("Reset zoom")
          Button {
            zoom = min(2, scale * 1.25)
          } label: {
            Image(systemName: "plus")
          }.help("Zoom in")
          Button("Fit") { zoom = fit }.foregroundStyle(Color.ice)
        }.font(.callout).buttonStyle(.plain).padding(.horizontal, 14).frame(height: 37)
      }
    }
  }

  func card(_ item: TreeLayout.Item) -> some View {
    let node = item.node
    let tint: Color = node.image == "act" ? .ice : Color(0xc6b3fa)
    let tools = node.executables.isEmpty ? "No tools" : node.executables.joined(separator: "  ")
    return VStack(alignment: .leading, spacing: 5) {
      HStack {
        Label(
          node.image.uppercased(), systemImage: node.image == "act" ? "play.fill" : "bubble.left"
        )
        .font(.system(size: 11, weight: .bold)).foregroundStyle(tint)
        Spacer()
        if let children = node.children, !children.isEmpty {
          Button {
            if folded.contains(item.id) { folded.remove(item.id) } else { folded.insert(item.id) }
          } label: {
            HStack(spacing: 5) {
              Text("\(children.count)")
              Image(systemName: folded.contains(item.id) ? "chevron.right" : "chevron.down")
            }.padding(.horizontal, 8).padding(.vertical, 3).background(
              tint.opacity(0.13), in: Capsule())
          }.buttonStyle(.plain).foregroundStyle(tint).help(
            folded.contains(item.id) ? "Expand children" : "Collapse children")
        }
      }.frame(height: 19)
      Button {
        detail = item.id
      } label: {
        VStack(alignment: .leading, spacing: 4) {
          Text(verbatim: node.goal).font(.system(size: 14, weight: .semibold)).lineLimit(2)
            .multilineTextAlignment(.leading).frame(
              maxWidth: .infinity, minHeight: 34, alignment: .topLeading)
          Label(node.directory, systemImage: "folder").foregroundStyle(tint).truncationMode(.middle)
          Label(tools, systemImage: "terminal").foregroundStyle(Color.quiet)
        }.font(.system(size: 11, design: .monospaced)).lineLimit(1).contentShape(Rectangle())
      }.buttonStyle(.plain).help(node.goal)
    }.padding(.horizontal, 12).frame(width: TreeLayout.card.width, height: TreeLayout.card.height)
      .background(Color(0x202230), in: RoundedRectangle(cornerRadius: 12))
      .overlay(RoundedRectangle(cornerRadius: 12).stroke(tint.opacity(item.id == "1" ? 0.8 : 0.38)))
      .popover(isPresented: Binding(get: { detail == item.id }, set: { if !$0 { detail = nil } })) {
        ScrollView {
          VStack(alignment: .leading, spacing: 14) {
            Text(node.image.capitalized).font(.headline).foregroundStyle(tint)
            Text(verbatim: node.goal).font(.title3)
            Label(node.directory, systemImage: "folder")
            Label(tools, systemImage: "terminal")
          }.frame(maxWidth: .infinity, alignment: .leading).padding(20).textSelection(.enabled)
        }.frame(width: 340, height: 230).preferredColorScheme(.dark)
      }
  }
}
