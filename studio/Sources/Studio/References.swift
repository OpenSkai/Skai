import SwiftUI

struct ThinkValue: Codable, Hashable {
  var name: String?
  var ref: String?
  var kind: String
  var text: String
  var source: String?

  var title: String { [name.map { "$" + $0 }, ref].compactMap { $0 }.joined(separator: "  ") }
  var tip: String { title + "\n" + (kind == "unbound" ? "Unbound" : String(text.prefix(420))) }
  var number: Int? { ref.flatMap { Int($0.dropFirst()) } }
  var token: URL { URL(string: "skyra-value://" + UUID().uuidString)! }
}

struct ContextUpdate: Codable {
  var focus: String? = nil
  let ref: String
  let held: [ThinkValue]?
  let variables: [ThinkValue]?
  let directory: String
  let next: Int
}

struct Citation: Identifiable {
  let range: NSRange
  let value: ThinkValue
  var id: Int { range.location }
}

struct TurnSnapshot {
  var focus: String? = nil
  let variables: [String: ThinkValue]
  let directory: String
  let next: Int
}

struct ThinkContext {
  var snapshots: [String: TurnSnapshot] = [:]
  var current: ThinkValue?
  var parent: (ThinkValue, Bool, Bool)?
  var snapshot: TurnSnapshot? {
    guard let key = visible?.ref, visible?.kind == "context" else { return nil }
    return snapshots[key]
  }
  var levels: [ThinkValue] {
    let limit = snapshot?.next ?? Int.max
    return held.values.filter { ($0.number ?? 0) < limit }.sorted {
      ($0.number ?? 0) > ($1.number ?? 0)
    }
  }

  var held: [String: ThinkValue] = [:]
  var variables = [
    "tree": ThinkValue(name: "tree", kind: "unbound", text: ""),
    "spec": ThinkValue(name: "spec", kind: "unbound", text: ""),
  ]
  var directory = ""
  var showing = false
  var selection: ThinkValue?
  var following: String?
  var pinned = false
  var visible: ThinkValue? {
    if let following {
      if following == "context" { return current }
      return variables[following] ?? ThinkValue(name: following, kind: "unbound", text: "")
    }
    return selection
  }

  mutating func focus(_ value: ThinkValue?, pin: Bool = false, follow: Bool = false) {
    if let previous = visible, previous.kind == "context", value?.kind != "context", value != nil {
      parent = (previous, pinned, following != nil)
    } else {
      parent = nil
    }
    selection = value
    showing = true
    pinned = pin
    following = follow ? value?.name : nil
  }

  mutating func beginReplay() {
    held.removeAll()
    variables.removeAll()
    snapshots.removeAll()
  }

  mutating func close() {
    parent = nil
    showing = false
    selection = nil
    following = nil
    pinned = false
  }

  static let pattern = try! NSRegularExpression(
    pattern: #"\$(?:[0-9]+|[A-Za-z_]\w*)\b|`[A-Za-z_]\w*`"#)

  mutating func apply(_ update: ContextUpdate, to event: inout Event) {
    for level in update.held ?? [] { if let ref = level.ref { held[ref] = level } }
    directory = update.directory
    let old = variables["spec"]
    let previousTree = variables["tree"]
    variables = [:]
    for var item in update.variables ?? [] {
      guard var name = item.name else { continue }
      if name == "context" {
        name = "local.context"
        item.name = name
      }
      if item.kind == "handle", let key = item.ref, let found = held[key] {
        item = found
        item.name = name
      }
      variables[name] = item
    }
    if variables["spec"] == nil {
      variables["spec"] = ThinkValue(name: "spec", kind: "unbound", text: "")
    }
    snapshots[update.ref] = TurnSnapshot(
      focus: update.focus, variables: variables, directory: directory, next: update.next)
    current = ThinkValue(
      name: "context", ref: update.ref, kind: "context",
      text: "\(variables.count) variables · \(held.count) held values\n" + directory,
      source: "system")
    event.contextRef = current
    let body = event.text as NSString
    for match in Self.pattern.matches(
      in: event.text, range: NSRange(location: 0, length: body.length))
    {
      let key = body.substring(with: match.range)
      let name = key.trimmingCharacters(in: CharacterSet(charactersIn: "$`"))
      if let value = held[key] ?? variables[name] {
        event.citations.append(Citation(range: match.range, value: value))
      }
    }
    if let tree = variables["tree"], tree != previousTree, tree.kind != "unbound" {
      event.artifact = tree
    } else if let spec = variables["spec"], spec != old, spec.kind != "unbound" {
      event.artifact = spec
    }
  }
}

// Use native text hit testing so wrapped citations remain selectable and keep
// the turn's original value even when the variable changes later.
final class CitationText: NSTextView {
  var refs: [Citation] = []
  var show: ((ThinkValue, Bool, Bool) -> Void)?
  func reference(_ event: NSEvent) -> ThinkValue? {
    let point = convert(event.locationInWindow, from: nil)
    guard let layout = layoutManager, let container = textContainer else { return nil }
    let local = NSPoint(x: point.x - textContainerOrigin.x, y: point.y - textContainerOrigin.y)
    let index = layout.characterIndex(
      for: local, in: container, fractionOfDistanceBetweenInsertionPoints: nil)
    guard let hit = refs.first(where: { NSLocationInRange(index, $0.range) }) else { return nil }
    let glyphs = layout.glyphRange(forCharacterRange: hit.range, actualCharacterRange: nil)
    return layout.boundingRect(forGlyphRange: glyphs, in: container).contains(local)
      ? hit.value : nil
  }
  override func mouseDown(with event: NSEvent) {
    if let value = reference(event) {
      show?(value, false, false)
      return
    }
    super.mouseDown(with: event)
  }
  override func menu(for event: NSEvent) -> NSMenu? {
    guard let value = reference(event) else { return super.menu(for: event) }
    let menu = NSMenu()
    for follow in (value.name == nil ? [false] : [true, false]) {
      let title =
        follow
        ? "Pin $" + (value.name ?? "") + " · Follow revisions"
        : "Pin " + (value.ref ?? "this version")
      let item = NSMenuItem(title: title, action: #selector(pin(_:)), keyEquivalent: "")
      item.target = self
      item.representedObject = CitationAction(value: value, follow: follow)
      menu.addItem(item)
    }
    return menu
  }
  struct CitationAction {
    let value: ThinkValue
    let follow: Bool
  }
  @objc func pin(_ sender: NSMenuItem) {
    guard let action = sender.representedObject as? CitationAction else { return }
    show?(action.value, true, action.follow)
  }
}

struct ReplyText: NSViewRepresentable {
  let event: Event
  let show: (ThinkValue, Bool, Bool) -> Void
  func makeNSView(context: Context) -> CitationText {
    let view = CitationText()
    view.drawsBackground = false
    view.isEditable = false
    view.isSelectable = true
    view.isVerticallyResizable = false
    view.textContainerInset = .zero
    view.textContainer?.lineFragmentPadding = 0
    view.textContainer?.widthTracksTextView = true
    return view
  }
  func updateNSView(_ view: CitationText, context: Context) {
    view.show = show
    guard view.string != event.text || view.refs.isEmpty else { return }
    view.refs = event.citations
    let para = NSMutableParagraphStyle()
    para.lineSpacing = 4
    let string = NSMutableAttributedString(
      string: event.text,
      attributes: [
        .font: NSFont.systemFont(ofSize: 15), .foregroundColor: NSColor.labelColor,
        .paragraphStyle: para,
      ])
    for hit in event.citations {
      string.addAttributes(
        [
          .foregroundColor: NSColor(Color.ice), .underlineStyle: NSUnderlineStyle.single.rawValue,
          .toolTip: hit.value.tip, .cursor: NSCursor.pointingHand,
        ], range: hit.range)
    }
    view.textStorage?.setAttributedString(string)
  }
  func sizeThatFits(_ proposal: ProposedViewSize, nsView view: CitationText, context: Context)
    -> CGSize?
  {
    guard let width = proposal.width, width > 0, width.isFinite else { return nil }
    let container = NSTextContainer(size: NSSize(width: width, height: .greatestFiniteMagnitude))
    container.lineFragmentPadding = 0
    let layout = NSLayoutManager()
    let storage = NSTextStorage(attributedString: view.attributedString())
    storage.addLayoutManager(layout)
    layout.addTextContainer(container)
    layout.ensureLayout(for: container)
    return CGSize(width: width, height: ceil(layout.usedRect(for: container).height) + 4)
  }
}
