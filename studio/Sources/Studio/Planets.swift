import SwiftUI

extension Workspace {
  var planetWorkspace: some View {
    VStack(spacing: 0) {
      HStack(spacing: 17) {
        HStack(spacing: 9) {
          ZStack {
            Circle().stroke(Color.ice, lineWidth: 1).frame(width: 18, height: 18)
            Ellipse().stroke(Color.ice, lineWidth: 1).frame(width: 30, height: 7)
              .rotationEffect(.degrees(-34))
            Circle().fill(.white).frame(width: 4, height: 4).offset(x: 11, y: -9)
          }
          Text("Skyra Studio").font(.system(size: 17, weight: .semibold))
        }
        Spacer()
        ForEach(Mode.allCases, id: \.self) { mode in
          Button { s.mode = mode } label: {
            HStack(spacing: 5) {
              if s.running == mode { ProgressView().controlSize(.mini) }
              Text(mode.rawValue).font(.system(size: 14, weight: .medium))
            }.frame(width: 60, height: 46).contentShape(Rectangle())
              .foregroundStyle(s.mode == mode ? .white : Color.quiet)
              .overlay(alignment: .bottom) {
                if s.mode == mode {
                  Capsule().fill(Color.ice).frame(height: 2).shadow(color: .ice, radius: 5)
                }
              }
          }.keyboardShortcut(mode == .think ? "1" : mode == .plan ? "2" : "3")
        }
        Spacer()
        Button { editSettings() } label: {
          HStack {
            Image(systemName: "folder")
            Text(verbatim: s.folder.lastPathComponent).lineLimit(1).truncationMode(.middle)
            Image(systemName: "chevron.down").font(.caption)
          }.frame(width: 195, alignment: .trailing).foregroundStyle(Color.ice)
        }.keyboardShortcut("o").disabled(busy).help(s.folder.path)
      }.padding(.leading, 92).padding(.trailing, 24).frame(height: 62)
      Divider()
      HStack(spacing: 0) {
        activePane
          .frame(maxWidth: .infinity, maxHeight: .infinity)
          .background {
            if s.mode != .plan {
              Galaxy().opacity(s.mode == .think && s.chat.isEmpty ? 1 : 0.18)
            }
          }
        if s.mode == .think { drawer }
      }
      Divider()
      HStack(spacing: 16) {
        Button { editSettings() } label: {
          Label(s.mode == .think ? "Think · Read only" :
            (s.canWrite ? "Human · Writes enabled" : "Human · Read only"),
            systemImage: "slider.horizontal.3")
        }.disabled(busy).foregroundStyle(Color.ice)
        Text("FD 3").font(.caption.monospaced()).help("Workspace descriptor")
        Spacer()
        HStack(spacing: 5) { sessionActions }
      }.foregroundStyle(Color.quiet).padding(.horizontal, 24).frame(height: 46)
      .background {
        Button("Project") { s.mode = .plan }.keyboardShortcut("4").hidden()
      }
    }.tint(Color.ice)
  }

  var planetWelcome: some View {
    VStack(spacing: 14) {
      Spacer()
      Planet(color: Color(0x9583ff), core: true)
        .frame(minWidth: 40, maxWidth: 108, minHeight: 40, maxHeight: 108)
        .padding(.bottom, 30)
      Text("What’s on your mind?").font(.system(size: 32, weight: .medium))
      HStack(spacing: 12) {
        prompt("Summarize key files", "text.alignleft", "Summarize the key files")
        prompt("Explore structure", "point.3.connected.trianglepath.dotted", "How do these files fit together?")
      }.padding(.top, 9)
      Spacer()
    }.padding(.horizontal, 24)
  }

  func prompt(_ title: String, _ icon: String, _ message: String) -> some View {
    Button { s.draft = message; typing = true } label: {
      Label(title, systemImage: icon).foregroundStyle(Color.ice).padding(.horizontal, 14)
        .padding(.vertical, 9).background(.black.opacity(0.3), in: Capsule())
        .overlay(Capsule().stroke(Color.ice.opacity(0.24)))
    }
  }
}
