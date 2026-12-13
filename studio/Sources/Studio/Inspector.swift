import SwiftUI

extension Workspace {
  func focus(_ value: ThinkValue?, pin: Bool = false, follow: Bool = false) {
    withAnimation(.easeInOut(duration: 0.22)) {
      if let ref = value?.ref,
        let receipt = s.receiptRefs.first(where: { $0.value == ref }),
        let proposal = s.chat.first(where: { $0.proposal?.id == receipt.key })?.proposal {
        s.reviewing = proposal
        return
      }
      s.reviewing = nil
      s.inspection.focus(value, pin: pin, follow: follow)
    }
  }

  func drag(_ value: ThinkValue) -> NSItemProvider {
    let token = value.token
    s.dragged = (token, value)
    return NSItemProvider(object: token as NSURL)
  }

  func valueRow(_ value: ThinkValue) -> some View {
    Button {
      focus(value)
    } label: {
      HStack(spacing: 10) {
        Image(
          systemName: value.name == "tree"
            ? "point.3.connected.trianglepath.dotted"
            : value.kind == "result" ? "terminal" : "doc.text"
        ).foregroundStyle(
          Color.ice)
        VStack(alignment: .leading, spacing: 4) {
          Text(verbatim: value.title).font(.system(.body, design: .monospaced)).lineLimit(1)
          Text(verbatim: value.kind == "unbound" ? "Unbound" : String(value.text.prefix(100)))
            .lineLimit(1).foregroundStyle(Color.quiet).font(.caption)
        }
        Spacer()
        Text(value.source ?? "").font(.caption).foregroundStyle(Color.quiet)
        Image(systemName: "chevron.right").font(.caption)
      }.padding(12).background(.white.opacity(0.055), in: RoundedRectangle(cornerRadius: 10))
    }.help(value.tip).contextMenu { pinActions(value) }.onDrag { drag(value) }
  }

  @ViewBuilder func pinActions(_ value: ThinkValue) -> some View {
    if let name = value.name {
      Button("Pin $" + name + " · Follow revisions") { focus(value, pin: true, follow: true) }
    }
    Button("Pin " + (value.ref ?? "this version")) { focus(value, pin: true) }
    if value.kind != "context" { Button("Copy value") { copy(value) } }
    if value.kind == "text" {
      if value.name == "tree" {
        Button("Review in Act") { stageValue(value, to: .act) }.disabled(busy)
      }
    }
  }

  func copy(_ value: ThinkValue) {
    NSPasteboard.general.clearContents()
    NSPasteboard.general.setString(value.text, forType: .string)
  }

  var inspector: some View {
    VStack(alignment: .leading, spacing: 16) {
      HStack {
        if let value = s.inspection.visible {
          if value.kind != "context" {
            Button {
              if let (context, pinned, follow) = s.inspection.parent {
                focus(context, pin: pinned, follow: follow)
              } else {
                focus(s.inspection.current, follow: true)
              }
            } label: {
              Image(systemName: "chevron.left")
            }.help("Back to context")
          }
          Text(verbatim: value.title).font(.system(.headline, design: .monospaced)).lineLimit(1)
            .foregroundStyle(Color.ice).onDrag { drag(value) }.contextMenu { pinActions(value) }
          Spacer()
          if s.inspection.pinned {
            Button {
              withAnimation { s.inspection.close() }
            } label: {
              Label("Unpin", systemImage: "pin.fill")
            }.foregroundStyle(Color.ice)
          } else {
            Menu {
              pinActions(value)
            } label: {
              Label("Pin", systemImage: "pin")
            }.fixedSize()
          }
        } else {
          Text("Context").font(.title2.bold())
          Spacer()
        }
        Button {
          withAnimation { s.inspection.close() }
        } label: {
          Image(systemName: "xmark").padding(6)
        }.help("Close inspector")
      }
      if let value = s.inspection.visible, value.kind != "context" {
        HStack {
          Text(
            [
              s.inspection.following != nil ? "Following variable" : "Snapshot", value.source,
              value.kind,
            ].compactMap { $0 }.joined(separator: "  ·  ")
          ).font(.caption).foregroundStyle(Color.quiet)
          Spacer()
          Button {
            copy(value)
          } label: {
            Image(systemName: "doc.on.doc")
          }.help("Copy value")
          Button {
            saveValue(value)
          } label: {
            Image(systemName: "square.and.arrow.down")
          }.help("Save as…")
        }
        Divider()
        if let candidate = value.reconstruction {
          CandidatePreview(value: candidate).id(value)
        } else {
          InspectedDocument(value: value, busy: busy) { mode in
            stageValue(value, to: mode)
          }.id(value)
        }
      } else {
        let variables = s.inspection.snapshot?.variables ?? s.inspection.variables
        let levels = s.inspection.levels
        Text(
          s.inspection.following == "context"
            ? "Following conversation  ·  System" : "Turn snapshot  ·  System"
        ).foregroundStyle(Color.ice).font(.caption)
        if let path = s.inspection.snapshot?.focus {
          Label("Project focus  " + path, systemImage: "scope").font(.caption).foregroundStyle(
            Color.ice
          ).textSelection(.enabled)
        }
        Text(s.inspection.snapshot?.directory ?? s.folder.path)
          .font(.caption).foregroundStyle(Color.quiet).lineLimit(2).textSelection(.enabled)
        ScrollView {
          LazyVStack(alignment: .leading, spacing: 8) {
            Text("Variables").font(.headline)
            ForEach(variables.keys.sorted(), id: \.self) { key in
              if let value = variables[key] { valueRow(value) }
            }
            Text("Held values · " + String(levels.count)).font(.headline).padding(
              .top, 12)
            ForEach(
              levels, id: \.ref
            ) { value in valueRow(value) }
          }
        }
      }
    }.padding(24).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
      .background(Color(0x181926))
  }

  func saveValue(_ value: ThinkValue) {
    let panel = NSSavePanel()
    panel.nameFieldStringValue =
      value.name == "tree"
      ? "tree.yaml" : (value.name ?? "value") + (value.kind == "text" ? ".md" : ".json")
    if value.name == "tree" { panel.directoryURL = s.folder }
    if panel.runModal() == .OK, let url = panel.url {
      do {
        try value.text.write(to: url, atomically: true, encoding: .utf8)
        refresh(s.folder)
      } catch { NSAlert(error: error).runModal() }
    }
  }
}

struct ValueDocument: View {
  let value: ThinkValue
  @State private var raw = false
  var body: some View {
    VStack(alignment: .leading, spacing: 12) {
      if value.kind != "unbound" {
        Picker("View", selection: $raw) {
          Text("Preview").tag(false)
          Text("Source").tag(true)
        }.labelsHidden().pickerStyle(.segmented).frame(width: 180)
      }
      ScrollView {
        VStack(alignment: .leading, spacing: 10) {
          if value.kind == "unbound" {
            Text("No value yet.").foregroundStyle(Color.quiet)
          } else if raw {
            Text(verbatim: value.text).font(.system(.body, design: .monospaced))
          } else if ["list", "dictionary", "result"].contains(value.kind),
            let object = try? JSONSerialization.jsonObject(with: Data(value.text.utf8))
          {
            DataRows(object: object)
          } else {
            let lines = value.text.components(separatedBy: "\n")
            ForEach(lines.indices, id: \.self) { index in
              let line = lines[index]
              let level = line.prefix(while: { $0 == "#" }).count
              if (1...6).contains(level), line.dropFirst(level).first == " " {
                Text(verbatim: String(line.dropFirst(level + 1))).font(
                  level == 1 ? .title.bold() : level == 2 ? .title2.bold() : .headline
                ).padding(.top, 6)
              } else if !line.isEmpty {
                Text(
                  (try? AttributedString(
                    markdown: line,
                    options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace)))
                    ?? AttributedString(line)
                ).font(.system(size: 15)).lineSpacing(4)
              } else {
                Spacer().frame(height: 2)
              }
            }
          }
        }.textSelection(.enabled).frame(maxWidth: .infinity, alignment: .leading)
      }.frame(maxWidth: .infinity, maxHeight: .infinity)
    }
  }
}

struct DataRows: View {
  let object: Any
  var body: some View {
    if let map = object as? [String: Any] {
      ForEach(map.keys.sorted(), id: \.self) { key in row(key, map[key]!) }
    } else if let list = object as? [Any] {
      ForEach(list.indices, id: \.self) { i in row(String(i), list[i]) }
    }
  }
  @ViewBuilder func row(_ key: String, _ item: Any) -> some View {
    if item is [String: Any] || item is [Any] {
      DisclosureGroup(key) { AnyView(DataRows(object: item)) }
    } else {
      VStack(alignment: .leading, spacing: 4) {
        Text(verbatim: key).font(.caption.bold()).foregroundStyle(Color.ice)
        Text(verbatim: String(describing: item)).font(.system(.body, design: .monospaced))
      }
    }
  }
}

private struct InspectedDocument: View {
  let value: ThinkValue
  let busy: Bool
  let stage: (Mode) -> Void
  @State private var plan: PlanNode?

  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      if value.name == "tree" || plan != nil {
        TreePreview(source: value.text, decoded: plan)
      } else {
        ValueDocument(value: value)
      }
      HStack {
        Text("Drag an executable tree to Act").foregroundStyle(Color.quiet).font(.caption)
        Spacer()
        if value.name == "tree" || plan != nil {
          Button("Review in Act") { stage(.act) }.buttonStyle(.borderedProminent).disabled(busy)
        }
      }
    }.task {
      guard value.name != "tree", value.text.contains("executables"), value.text.contains("goal"),
        value.text.contains("directory"), value.text.contains("image")
      else { return }
      plan = try? await PlanNode.parse(value.text)
    }
  }
}
