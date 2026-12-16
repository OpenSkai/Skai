import SwiftUI
import WebKit

// Only slot names, kinds and hierarchy cross into the offline renderer.
// Selection goes through the same binding as the native outline.
struct ProjectGalaxy: NSViewRepresentable {
  let root: ProjectRow
  let tree: ProjectTree
  @Binding var selection: String?

  struct Slot: Encodable {
    let id, name, kind: String
    let children: [Slot]
    init(_ row: ProjectRow) {
      id = row.id
      name = row.name
      kind = row.missing ? "missing" : row.icon
      children = (row.children ?? []).map(Slot.init)
    }
  }

  final class Coordinator: NSObject, WKScriptMessageHandler, WKNavigationDelegate {
    var owner: ProjectGalaxy
    var revision: String?
    var selected: String?
    var ready = false

    init(_ owner: ProjectGalaxy) { self.owner = owner }

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
      guard message.frameInfo.isMainFrame, let id = message.body as? String,
            owner.tree.nodes[id] != nil else { return }
      selected = id
      owner.selection = id
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
      ready = true
      refresh(webView)
    }

    func refresh(_ view: WKWebView) {
      guard ready else { return }
      if revision != owner.tree.revision {
        guard let data = try? JSONEncoder().encode(Slot(owner.root)) else { return }
        revision = owner.tree.revision
        selected = owner.selection
        view.callAsyncJavaScript("loadTree(JSON.parse(json), id)",
          arguments: ["json": String(decoding: data, as: UTF8.self), "id": selected ?? ""],
          in: nil, in: .page, completionHandler: nil)
      } else if selected != owner.selection {
        selected = owner.selection
        view.callAsyncJavaScript("reveal(id)", arguments: ["id": selected ?? ""],
          in: nil, in: .page, completionHandler: nil)
      }
    }
  }

  func makeCoordinator() -> Coordinator { Coordinator(self) }

  func makeNSView(context: Context) -> WKWebView {
    let config = WKWebViewConfiguration()
    config.websiteDataStore = .nonPersistent()
    config.userContentController.add(context.coordinator, name: "select")
    let view = WKWebView(frame: .zero, configuration: config)
    view.navigationDelegate = context.coordinator
    view.underPageBackgroundColor = NSColor(Color.night)
    if let file = Bundle.main.url(forResource: "Galaxy", withExtension: "html") {
      view.loadFileURL(file, allowingReadAccessTo: file.deletingLastPathComponent())
    }
    return view
  }

  func updateNSView(_ view: WKWebView, context: Context) {
    context.coordinator.owner = self
    context.coordinator.refresh(view)
  }

  static func dismantleNSView(_ view: WKWebView, coordinator: Coordinator) {
    view.configuration.userContentController.removeScriptMessageHandler(forName: "select")
    view.stopLoading()
  }
}
