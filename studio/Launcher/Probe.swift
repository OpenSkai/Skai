import Foundation

// Exercise the packaged page with no WindowServer. A draw waits for BOTH the
// correlated answer and a covering installation, in either order.
func runProbe(_ mode: String, _ page: Page) -> Never {
  var held: Gesture?
  var step = 0
  var started = false
  var initialState = ""
  var passed = false
  page.pipe.onLoss = {
    page.disconnected()
    exit(2)
  }
  page.pipe.onClose = { exit(passed ? 0 : 2) }
  page.changed = { fputs("Studio \(page.message)\n", stderr) }
  page.diagnostic = { kind, body in
    guard let full = page.view, !page.quitting else { return }
    if kind == "V" {
      let overlays = page.pending.filter { !$0.installed && $0.stroke != nil }.count
      fputs(
        "Studio installed \(full.meta.delivery) strokes=\(full.strokes.count) state=\(full.meta.state) overlays=\(overlays)\n",
        stderr)
    }
    if mode == "recover" {
      if page.pending.isEmpty || page.paused != nil {
        passed = true
        page.quit()
      }
      return
    }
    func draw(_ origin: Gesture) {
      let stroke = Stroke(points: [[0, 1], [2, 3]], color: origin.color, size: origin.size)
      page.submit(origin, value: stroke.value, overlay: stroke)
    }
    if let origin = held, full.meta.state != initialState {
      held = nil
      draw(origin)
      return
    }
    if !started, let origin = page.startGesture() {
      started = true
      initialState = origin.state
      let stroke = Stroke(points: [[0, 1], [2, 3]], color: "#5856D6", size: 3)
      switch mode {
      case "draw", "edits", "merge": draw(origin)
      case "mid":
        draw(origin)
        draw(page.startGesture()!)
        page.viewport = ["scale": 1]
        held = page.startGesture()!
        page.viewport = ["scale": 2]
        page.size = 10
      case "immediate", "skip", "drain":
        draw(origin)
        page.edit(combine: false)
        guard page.message.hasPrefix("Wait for") else { exit(2) }
        page.undo()
        if mode == "drain" {
          passed = true
          page.quit()
        }
        page.size = 10
      case "null":
        var invalid = stroke.value
        invalid["points"] = [[NSNull(), 1], [2, 3]] as [[Any]]
        page.submit(origin, value: invalid, overlay: nil)
      case "reopen":
        passed = full.strokes.contains { $0.points == stroke.points && $0.color == stroke.color }
        page.quit()
      default: exit(2)
      }
    } else if page.pending.isEmpty {
      if mode == "edits" {
        guard page.message == "Saved" else { exit(2) }
        step += 1
        switch (step, full.targets.count, full.strokes.count) {
        case (1, 1, 1): draw(page.startGesture()!)
        case (2, 2, 2): page.edit(combine: true)
        case (3, 1, 2): page.undo()
        case (4, 2, 2): page.undo(redo: true)
        case (5, 1, 2): page.edit(combine: false)
        case (6, 0, 0): page.undo()
        case (7, 1, 2): page.undo(redo: true)
        case (8, 0, 0):
          passed = true
          page.quit()
        default: exit(2)
        }
        return
      } else if mode == "mid" {
        passed = full.strokes.count == 3 && full.strokes.last?.size == 3
      } else if mode == "immediate" {
        passed = full.strokes.isEmpty && full.meta.history.count == 2 && page.message == "Saved"
      } else if mode == "skip" {
        passed = full.meta.state == initialState && page.message.hasPrefix("Undo skipped")
      } else if mode == "null" {
        passed =
          full.meta.state == initialState
          && (body["done"] as? Object)?["refused"] as? String == "a point is two numbers"
      } else {
        passed =
          page.message == "Saved" && full.meta.state != initialState
          && full.strokes.last?.points == [[0, 1], [2, 3]]
      }
      page.quit()
    }
  }
  page.pipe.listen(page.receive)
  DispatchQueue.main.asyncAfter(deadline: .now() + 12) { exit(2) }
  dispatchMain()
}
