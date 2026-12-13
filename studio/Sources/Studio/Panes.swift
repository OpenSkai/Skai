import SwiftUI

extension Workspace {
  var conversation: some View {
    VStack(spacing: 0) {
      if s.chat.isEmpty {
        Spacer()
        VStack(alignment: .leading, spacing: 16) {
          Text("What’s on your mind?").font(.system(size: 38, weight: .medium, design: .serif))
          Text("Ask about \(s.folder.lastPathComponent), or start with an idea.").font(
            .system(size: 16)
          ).foregroundStyle(Color.quiet)
          Spacer().frame(height: 6)
          ForEach(
            [
              (
                "point.3.connected.trianglepath.dotted",
                "Explore this workspace and draft a tree for my task"
              ),
              ("text.alignleft", "Summarize the key files"),
              ("point.3.connected.trianglepath.dotted", "How do these files fit together?"),
            ], id: \.1
          ) { icon, title in
            Button {
              s.draft = title
              typing = true
            } label: {
              HStack(spacing: 14) {
                Image(systemName: icon).frame(width: 18).foregroundStyle(Color(0xc6b3fa))
                Text(title).font(.system(size: 15))
                Spacer()
                Image(systemName: "arrow.up.left").font(.caption).foregroundStyle(Color.quiet)
              }.contentShape(Rectangle()).padding(.vertical, 6)
            }
            Divider()
          }
        }.frame(maxWidth: 550).padding(.horizontal, 40)
        Spacer()
      } else {
        log(s.chat)
      }
      VStack(spacing: 12) {
        if !s.busy, let id = s.outstandingAcceptance {
          HStack {
            Label("Accepted changes waiting for Think", systemImage: "checkmark.circle")
            Spacer()
            Button("Continue Think") { s.accepted(id) }.buttonStyle(.bordered)
          }.font(.callout).foregroundStyle(Color.ice)
        }
        if let path = s.nextFocus {
          HStack {
            Label("Project focus  " + path, systemImage: "scope").lineLimit(1).truncationMode(.head)
            Spacer()
            Button {
              s.nextFocus = nil
            } label: {
              Image(systemName: "xmark.circle.fill")
            }.help("Remove pending focus")
          }.font(.callout).foregroundStyle(Color.ice)
        }
        // Measure the draft at the current pane width, including a trailing blank line.
        Text(s.draft + "\u{200B}")
          .lineLimit(2...6).fixedSize(horizontal: false, vertical: true)
          .frame(maxWidth: .infinity, alignment: .leading)
          .hidden().accessibilityHidden(true)
          .overlay(alignment: .topLeading) {
            if s.draft.isEmpty {
              Text("Message Think…").foregroundStyle(Color.quiet).allowsHitTesting(false)
            }
            TextEditor(text: $s.draft)
              .scrollContentBackground(.hidden).focused($typing)
              .padding(.horizontal, -5)
          }
          .font(.system(size: 16))
          .onAppear {
            if CommandLine.arguments.contains("--smoke") { typing = true }
            guard composerMonitor == nil else { return }
            composerMonitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { event in
              guard typing, event.keyCode == 36 || event.keyCode == 76,
                event.modifierFlags.intersection([.shift, .command, .option, .control]).isEmpty,
                let editor = event.window?.firstResponder as? NSTextView,
                !editor.hasMarkedText()
              else { return event }
              if !actorLoader.running && s.canRun && !CommandLine.arguments.contains("--smoke") {
                s.run()
              }
              return nil
            }
          }
          .onDisappear {
            if let composerMonitor { NSEvent.removeMonitor(composerMonitor) }
            composerMonitor = nil
          }
        HStack {
          if s.running == .think {
            ProgressView().controlSize(.small)
            liveStatus
          } else {
            Button {
              if s.nativeGo { s.nativeGo = false } else { confirmNativeGo = true }
            } label: {
              Label(s.nativeGo ? "Native Go on" : "Native Go off",
                systemImage: s.nativeGo ? "checkmark.circle.fill" : "hammer")
                .foregroundStyle(s.nativeGo ? Color.ice : Color.quiet)
            }.buttonStyle(.bordered).disabled(s.busy)
              .help("Let Think verify reconstruction handles and build matched runtimes")
              .alert("Allow native Go tests and builds?", isPresented: $confirmNativeGo) {
                Button("Cancel", role: .cancel) {}
                Button("Enable Native Go") { s.nativeGo = true }
              } message: {
                Text("Think can run this workspace’s Go tests with generated candidates using your account’s permissions. Test output goes to Claude. Builds are saved under build/runtimes. Enable only for trusted workspaces. Access resets when you reopen the conversation.")
              }
          }
          Spacer()
          Button {
            if s.running == .think { s.cancel() } else { s.run() }
          } label: {
            Image(systemName: s.running == .think ? "stop.fill" : "arrow.up").font(
              .system(size: 17, weight: .semibold)
            )
            .foregroundStyle(Color.night).frame(width: 34, height: 34)
            .background(Color.ice.opacity(s.canRun || s.running == .think ? 1 : 0.5), in: Circle())
          }.keyboardShortcut(.return, modifiers: .command).disabled(
            (!s.canRun || actorLoader.running) && s.running != .think
          )
          .help(s.running == .think ? "Stop" : "Send (⌘↩)")
        }.font(.system(size: 12)).foregroundStyle(Color.quiet)
      }.padding(18).background(Color(0x1e1f2c), in: RoundedRectangle(cornerRadius: 19))
        .overlay(
          RoundedRectangle(cornerRadius: 19).stroke(typing ? Color.ice.opacity(0.55) : .line)
        )
        .padding(.horizontal, 36).padding(.vertical, 12)
      Text("Think shares messages and file observations with Claude.   ⇧↩ New line   ⌘↩ Send")
        .font(.system(size: 11)).foregroundStyle(Color.quiet).padding(.bottom, 22)
    }
  }

  func reconstructionLinks(_ event: Event) -> some View {
    ForEach(event.reconstructions, id: \.ref) { value in
      if let candidate = value.reconstruction {
        let title = "\(candidate.label) · \(candidate.name)  \(value.ref ?? "")"
        Button { focus(value, pin: true) } label: {
          Label(title, systemImage: "hammer")
        }.buttonStyle(.bordered).contextMenu { pinActions(value) }
      }
    }
  }

  func log(_ events: [Event]) -> some View {
    ScrollViewReader { reader in
      ScrollView {
        LazyVStack(alignment: .leading, spacing: 16) {
          ForEach(events) { event in
            let isMessage = event.kind == "user" || event.kind == "reply"
            let accent = event.kind == "user" ? Color.lavender : Color.ice
            VStack(alignment: .leading, spacing: 8) {
              switch event.kind {
              case "tree_commit":
                if let proposal = event.proposal { CommitCard(session: s, proposal: proposal) }
              case "exec", "end":
                DisclosureGroup {
                  if let cwd = event.cwd {
                    VStack(alignment: .leading, spacing: 4) {
                      Text("Working directory  \(cwd)")
                      if let origin = event.origin, origin != cwd {
                        Text("Result origin  \(origin)")
                      }
                    }.font(.caption).foregroundStyle(Color.quiet)
                      .frame(maxWidth: .infinity, alignment: .leading)
                  }
                  Text(event.output?.isEmpty == false ? event.output! : "No output")
                    .font(.system(size: 12, design: .monospaced)).padding(.vertical, 8)
                    .frame(maxWidth: .infinity, alignment: .leading)
                } label: {
                  HStack {
                    Text(event.text).font(.system(size: 13, design: .monospaced))
                    Spacer()
                    if event.kind == "exec", let status = event.exit {
                      Text("exit \(status)").foregroundStyle(status == 0 ? Color.ice : .orange)
                    } else {
                      Text("Program end").foregroundStyle(Color.quiet)
                    }
                  }
                }.padding(12).background(
                  Color.white.opacity(0.045), in: RoundedRectangle(cornerRadius: 9))
              default:
                VStack(alignment: .leading, spacing: 7) {
                  Text(event.kind == "user" ? "You" : event.kind == "error" ? "Session" : "Think")
                    .font(.headline).foregroundStyle(event.kind == "error" ? Color.orange : accent)
                  if event.citations.isEmpty {
                    Text(event.text).font(.system(size: 15)).lineSpacing(4)
                  } else {
                    ReplyText(event: event) { value, pin, follow in
                      focus(value, pin: pin, follow: follow)
                    }.fixedSize(horizontal: false, vertical: true)
                  }
                  ForEach(event.proposals.indices, id: \.self) { index in
                    let proposal = event.proposals[index]
                    Button {
                      planFocus = "."
                      s.reviewNode = proposal.node
                      s.mode = .plan
                    } label: {
                      Label(
                        (s.proposals[proposal.node] == proposal ? "Review intent for " : "View ")
                          + proposal.name + " in Plan",
                        systemImage: "text.badge.checkmark")
                    }.buttonStyle(.bordered)
                  }
                  reconstructionLinks(event)
                  if let artifact = event.artifact { valueRow(artifact) }
                  if let context = event.contextRef {
                    Button {
                      focus(context)
                    } label: {
                      Label("$context = " + (context.ref ?? ""), systemImage: "square.stack.3d.up")
                        .font(.system(size: 12, design: .monospaced)).foregroundStyle(Color.quiet)
                        .padding(.vertical, 4)
                    }.help(context.tip).contextMenu { pinActions(context) }
                  }
                }
              }
              if !event.trace.isEmpty {
                DisclosureGroup {
                  ForEach(event.trace) { ping in
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                      Text("#" + String(ping.seq ?? 0)).monospacedDigit().foregroundStyle(
                        Color.quiet)
                      statusLabel(ping)
                    }.padding(.vertical, 3).help(ping.ts ?? "")
                  }
                } label: {
                  Text(traceTitle(event)).foregroundStyle(Color.quiet)
                }.font(.system(size: 12))
              }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, isMessage ? 14 : 0)
            .padding(.vertical, isMessage ? 12 : 0)
            .background(
              isMessage ? accent.opacity(0.08) : Color.clear,
              in: RoundedRectangle(cornerRadius: 12, style: .continuous)
            )
            .textSelection(.enabled).id(event.id)
          }
        }.padding(.horizontal, s.showingDetails ? 20 : 36).padding(.vertical, 20)
      }.onChange(of: events.last?.id, initial: true) { _, id in
        if let id { reader.scrollTo(id, anchor: .bottom) }
      }
    }
  }

  func traceTitle(_ event: Event) -> String {
    let count = event.trace.count
    let lost = event.dropped ?? 0
    return "\(count) status " + (count == 1 ? "update" : "updates")
      + (lost > 0 ? " · \(lost) dropped" : "")
  }

  func statusLabel(_ ping: Event) -> some View {
    HStack(spacing: 6) {
      Text(ping.kind.capitalized).foregroundStyle(Color.ice)
      Text(ping.text)
      if let ref = ping.ref {
        Text(ref).font(.system(size: 11, design: .monospaced)).foregroundStyle(Color.quiet)
      }
    }
  }

  @ViewBuilder var liveStatus: some View {
    if let ping = s.live {
      statusLabel(ping).lineLimit(1).help(ping.text)
    } else {
      Text(s.restoring ? "Restoring…" : s.mode == .think ? "Thinking…" : "Running…")
    }
  }

  var editor: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack {
        Text("Goal").foregroundStyle(Color.quiet)
        TextField("Describe the goal", text: $s.goal).textFieldStyle(.plain).font(.title3)
        Menu("Examples") {
          ForEach(Recipe.all) { recipe in
            Button(recipe.name) {
              s.goal = recipe.name
              s.source = recipe.source
              s.results = []
            }
          }
        }.fixedSize()
      }.padding(.vertical, 20).disabled(s.busy)
      VStack(spacing: 0) {
        HStack {
          Picker("Image", selection: $s.human) {
            Text("Human · Create").tag(true)
            Text("Act · Derive").tag(false)
          }.labelsHidden().pickerStyle(.segmented).frame(width: 235).disabled(s.busy)
          if s.human {
            Button {
              s.resetEditor()
            } label: {
              Image(systemName: "arrow.counterclockwise")
            }.help("Reset Human variables").disabled(s.busy)
          }
          Spacer()
          Button {
            if s.running == .act { s.cancel() } else { s.run() }
          } label: {
            Label(
              s.running == .act ? "Stop" : "Run",
              systemImage: s.running == .act ? "stop.fill" : "play.fill"
            )
            .foregroundStyle(Color.night).font(.system(size: 13, weight: .semibold))
            .padding(.vertical, 7).padding(.horizontal, 14).background(Color.ice, in: Capsule())
          }.keyboardShortcut(.return, modifiers: .command).disabled(
            (!s.canRun || actorLoader.running) && s.running != .act)
        }.padding(.horizontal, 16).padding(.vertical, 10)
        Divider()
        TextEditor(text: $s.source).font(.system(size: 14, design: .monospaced))
          .scrollContentBackground(.hidden).padding(14).disabled(s.busy)
          .onAppear {
            DispatchQueue.main.async {
              NSApp.windows.flatMap { $0.contentView?.textViews ?? [] }.forEach {
                $0.isAutomaticQuoteSubstitutionEnabled = false
                $0.isAutomaticDashSubstitutionEnabled = false
                $0.isAutomaticTextReplacementEnabled = false
              }
            }
          }
      }.background(Color(0x191b28), in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).stroke(Color.line))
      HStack {
        Text("Run output").font(.headline)
        Spacer()
        if s.running == .act {
          liveStatus.font(.caption)
        } else {
          Text(
            s.canWrite
              ? "Local · Writes enabled"
              : (s.human ? "Local · Variables persist for this goal" : "Local · Read only")
          )
          .foregroundStyle(Color.quiet)
        }
      }.padding(.top, 22).padding(.bottom, 12)
      Divider()
      if s.results.isEmpty {
        Text("Run a program to inspect its calls and return.").foregroundStyle(Color.quiet)
          .frame(maxWidth: .infinity, minHeight: 148, maxHeight: 200)
      } else {
        log(s.results).frame(minHeight: 148, maxHeight: 225)
      }
    }.padding(.horizontal, 32).padding(.bottom, 14)
  }
}
extension NSView {
  var textViews: [NSTextView] {
    (self as? NSTextView).map { [$0] } ?? subviews.flatMap(\.textViews)
  }
}
