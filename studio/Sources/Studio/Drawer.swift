import SwiftUI

// Each $n in a reply links to the value Think's frame holds at that level.
// A $ inside a word, or digits running into letters, stay text.
func handles(_ text: String) -> AttributedString {
  let word = { (c: Character?) in c.map { $0.isLetter || $0.isNumber || $0 == "_" || $0 == "$" } ?? false }
  var out = AttributedString()
  var start = text.startIndex
  var i = text.startIndex
  while let dollar = text[i...].firstIndex(of: "$") {
    let digits = text[text.index(after: dollar)...].prefix(while: \.isASCII).prefix(while: \.isNumber)
    i = digits.endIndex
    let before = dollar > text.startIndex ? text[text.index(before: dollar)] : nil
    guard !digits.isEmpty, !word(before), !word(digits.endIndex < text.endIndex ? text[digits.endIndex] : nil)
    else {
      if digits.isEmpty { i = text.index(after: dollar) }
      continue
    }
    out += AttributedString(text[start..<dollar])
    var link = AttributedString(text[dollar..<digits.endIndex])
    link.link = URL(string: "skyra-handle://\(digits)")
    link.foregroundColor = .ice
    link.font = .system(size: 15, design: .monospaced)
    out += link
    start = digits.endIndex
  }
  return out + AttributedString(text[start...])
}

extension Session {
  func insertReference(_ level: Int) {
    if let last = draft.last, !last.isWhitespace { draft += " " }
    draft += "$\(level) "
  }
}

extension Workspace {
  @ViewBuilder var drawer: some View {
    if let e = s.drawer {
      VStack(alignment: .leading, spacing: 0) {
        HStack {
          Text(e.kind == "window" ? "Context window" : "$\(e.level ?? 0)")
            .font(.system(.title3, design: e.kind == "window" ? .default : .monospaced).bold())
            .foregroundStyle(Color.ice)
          if let origin = e.origin { Text(source(origin)).foregroundStyle(Color.quiet) }
          Spacer()
          Button {
            withAnimation(.easeInOut(duration: 0.22)) { s.drawer = nil }
          } label: {
            Image(systemName: "xmark").padding(6)
          }.help("Close").keyboardShortcut(.escape, modifiers: [])
        }.padding(20)
        Divider()
        ScrollView {
          VStack(alignment: .leading, spacing: 18) {
            if let error = e.error {
              Text(error).foregroundStyle(Color.orange)
            } else if e.kind == "window" {
              window(e)
            } else {
              handle(e)
            }
          }.padding(20).frame(maxWidth: .infinity, alignment: .leading).textSelection(.enabled)
        }
      }
      .frame(width: 375).background(Color(0x0b1421))
      .overlay(alignment: .leading) { Divider() }
      .transition(.move(edge: .trailing))
    }
  }

  func source(_ origin: String) -> String {
    switch origin {
    case "tool": return "Tool result"
    case "program": return "Held by a program"
    case "message": return "Your message"
    case "intent": return "The intent"
    default: return origin
    }
  }

  @ViewBuilder func handle(_ e: Event) -> some View {
    if let request = e.request { section("Request", request) }
    if let program = e.program { section("Program", program) }
    ForEach(e.notices ?? [], id: \.self) { note in
      Label(note, systemImage: note.contains("changed") || note.contains("stale") ? "exclamationmark.triangle" : "clock")
        .font(.caption).foregroundStyle(note.contains("changed") || note.contains("stale") ? Color.orange : Color.quiet)
    }
    HStack {
      Text("Value").font(.caption.bold()).foregroundStyle(Color.quiet)
      Spacer()
      if let level = e.level {
        Button("Insert $\(level)") {
          s.insertReference(level)
          typing = true
        }.font(.caption).foregroundStyle(Color.ice).help("Reference this handle in your message")
      }
      Button("Copy") {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(e.text, forType: .string)
      }.font(.caption).foregroundStyle(Color.ice)
    }
    block(e.text.isEmpty ? "Empty" : e.text)
  }

  // Exactly what the Claude CLI sent: its system blocks, then each message.
  @ViewBuilder func window(_ e: Event) -> some View {
    let messages = e.messages ?? []
    let chars = (e.system ?? []).joined().count + messages.flatMap(\.text).joined().count
    Text("\(messages.count) messages · \(chars.formatted()) characters, as the Claude CLI last sent them")
      .font(.caption).foregroundStyle(Color.quiet)
    ForEach(Array((e.system ?? []).enumerated()), id: \.offset) { _, text in section("System", text) }
    ForEach(Array(messages.enumerated()), id: \.offset) { i, m in
      ForEach(Array(m.text.enumerated()), id: \.offset) { j, text in
        section(j == 0 ? "\(i + 1) · \(m.role.capitalized)" : "", text)
      }
    }
  }

  func section(_ title: String, _ text: String) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      if !title.isEmpty { Text(title).font(.caption.bold()).foregroundStyle(Color.quiet) }
      block(text)
    }
  }

  func block(_ text: String) -> some View {
    Text(verbatim: text).font(.system(size: 12, design: .monospaced))
      .frame(maxWidth: .infinity, alignment: .leading).padding(10)
      .background(Color.white.opacity(0.045), in: RoundedRectangle(cornerRadius: 8))
  }
}
