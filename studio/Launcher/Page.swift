import Foundation

struct Stroke: Codable, Equatable {
  let points: [[Double]]
  let color: String
  let size: Double

  func validate() throws {
    guard points.count >= 2, points.allSatisfy({ $0.count == 2 }), size > 0,
      color.utf8.count == 7, color.first == "#", color.dropFirst().allSatisfy(\.isHexDigit)
    else { throw PageError.invalid }
  }
  var value: Object { ["points": points, "color": color, "size": size] }
}

struct HistoryItem: Decodable, Equatable {
  let act: Int
  let id: String
}

struct FullView {
  struct Metadata: Decodable {
    let drawing, session, by, core, state: String
    let seq, delivery, projection: Int
    let mine: [Int]
    let history: [HistoryItem]
    let places: [[String]]
  }
  let meta: Metadata
  let strokes: [Stroke]
  let covered: Set<String>
  let targets: [[String]]

  init(_ body: Object, session: String, old: FullView?) throws {
    let decoder = JSONDecoder()
    let info = try decoder.decode(
      Metadata.self,
      from: JSONSerialization.data(
        withJSONObject: body.filter { $0.key != "handles" }))
    let ids = Set(info.history.map(\.id))
    guard body["base"] is NSNull, info.session == session, info.core == "canvas",
      info.projection == 1, info.seq >= 0, info.delivery > 0, !info.drawing.isEmpty,
      !info.by.isEmpty, !info.state.isEmpty, ids.count == info.history.count,
      info.mine == info.history.map(\.act), info.mine.allSatisfy({ $0 > 0 }),
      zip(info.mine, info.mine.dropFirst()).allSatisfy(<),
      let handles = body["handles"] as? [String: Object]
    else { throw PageError.invalid }
    if let previous = old?.meta {
      guard info.drawing == previous.drawing, info.by == previous.by,
        info.seq >= previous.seq, info.delivery >= previous.delivery,
        info.history.starts(with: previous.history),
        info.seq != previous.seq || info.state == previous.state,
        info.delivery != previous.delivery || info.state == previous.state
      else { throw PageError.invalid }
    }

    var names = Set<String>()
    var marks: [Stroke] = []
    var visible: [[String]] = []
    for pair in info.places {
      guard pair.count == 2, names.insert(pair[0]).inserted else { throw PageError.invalid }
      // Combined marks retain the original parts, including equal strokes. Walk
      // iteratively so nesting many combines never consumes the call stack.
      var stack = [(pair[1], false)]
      var path = Set<String>()
      while let (name, leaving) = stack.popLast() {
        if leaving {
          path.remove(name)
          continue
        }
        guard let handle = handles[name], let parts = handle["parts"] as? [String],
          let value = handle["value"] as? Object
        else { throw PageError.invalid }
        if pair[0].hasPrefix("lost/") {
          guard parts.allSatisfy({ handles[$0] != nil }) else { throw PageError.invalid }
        } else if let places = value["of"] as? [String] {
          guard value["as"] != nil, !parts.isEmpty, places.count == parts.count,
            path.insert(name).inserted
          else { throw PageError.invalid }
          stack.append((name, true))
          for part in parts.reversed() { stack.append((part, false)) }
        } else {
          guard parts.isEmpty else { throw PageError.invalid }
          let stroke = try decoder.decode(
            Stroke.self, from: JSONSerialization.data(withJSONObject: value))
          try stroke.validate()
          marks.append(stroke)
        }
      }
      if !pair[0].hasPrefix("lost/") { visible.append(pair) }
    }
    targets = visible
    meta = info
    strokes = marks
    covered = ids
  }
}

struct Gesture: Codable, Equatable {
  let drawing, session, by, core, state: String
  let delivery: Int
  let viewport: [String: Double]
  let color: String
  let size: Double
  let pending: [String]

  func encode(id: String, value: Object, parts: [String] = [], dependency: String? = nil) throws
    -> Data
  {
    let scene: Object = ["view": viewport, "brush": ["color": color, "size": size] as Object]
    var body: Object = [
      "drawing": drawing, "session": session, "delivery": delivery,
      "by": by, "core": core, "op": "act", "id": id,
      "scene": ["value": ["scene": scene, "pending": pending] as Object, "parts": [state]]
        as Object,
      "made": ["value": value, "parts": parts] as Object,
    ]
    if let dependency { body["dependencies"] = [dependency] }
    return try frame("A", body)
  }
}

struct Pending {
  let id: String
  let origin: Gesture
  let stroke: Stroke?
  let undoOf: String?
  var request: Data?
  var bytes: Int { request?.count ?? 1 << 20 }
  var isRedo = false
  var sent = false
  var act: Int?
  var answered: Bool { act != nil }
  var installed = false
}

final class Page {
  let session: String
  let pipe: PipeLink
  private(set) var view: FullView?
  private(set) var pending: [Pending] = []
  private(set) var message = "Opening…"
  private(set) var quitting = false
  private var closing = false
  private(set) var closeWarning = false
  private var recovery: Recovery?
  private(set) var paused: String?
  private var replaying = Set<String>()

  private func pause(_ reason: String) {
    closeWarning = true
    paused = reason
    fputs("Studio " + reason + "\n", stderr)
    report(reason)
  }

  private func restore(_ info: FullView.Metadata) {
    do {
      let store = try Recovery(info)
      pending = try store.load(info)
      recovery = store
      replaying = store.saved
      message = pending.isEmpty ? "Ready" : "Recovering edits…"
    } catch {
      pause("Drawing paused — cannot read or safely merge recovery (\(error))")
    }
  }

  private func persist() {
    do { try recovery?.save(pending) } catch {
      pause("Recovery write failed — pending edits may be lost (\(error))")
    }
  }
  var changed: () -> Void = {}
  var diagnostic: (String, Object) -> Void = { _, _ in }

  init(session: String, pipe: PipeLink) {
    self.session = session
    self.pipe = pipe
  }

  func report(_ text: String) {
    message = paused ?? text
    changed()
  }

  var viewport: [String: Double] = [:]
  var color = "#5856D6"
  var size = 3.0
  private var redoTarget: Int?

  func startGesture() -> Gesture? {
    guard !quitting, paused == nil, let info = view?.meta else { return nil }
    guard pending.count < 32, pending.reduce(0, { $0 + $1.bytes }) <= 7 << 20
    else {
      report("Drawing paused — waiting for Skai")
      return nil
    }
    return Gesture(
      drawing: info.drawing, session: session, by: info.by, core: info.core,
      state: info.state, delivery: info.delivery, viewport: viewport, color: color, size: size,
      pending: pending.compactMap { !$0.installed && $0.stroke != nil ? $0.id : nil })
  }

  func submit(
    _ origin: Gesture, value: Object, overlay: Stroke?, parts: [String] = [], isRedo: Bool = false
  ) {
    guard !quitting, paused == nil else { return }
    let id = UUID().uuidString
    do {
      let data = try origin.encode(id: id, value: value, parts: parts)
      pending.append(
        Pending(id: id, origin: origin, stroke: overlay, undoOf: nil, request: data, isRedo: isRedo)
      )
      redoTarget = nil
      flush()
      report("Saving…")
    } catch { report("Gesture too large or invalid — discarded") }
  }

  // Keep later requests behind the captured undo until its target has an answer.
  private func flush() {
    guard paused == nil, !closing else { return }
    for i in pending.indices {
      // Serialize replay until the previous outcome is known, including a
      // possible conflict with an ID already present in the full view.
      if pending[i].sent {
        if replaying.contains(pending[i].id) { return }
        continue
      }
      guard let request = pending[i].request else { return }
      pending[i].sent = true
      pipe.submit(request)
      if replaying.contains(pending[i].id) { return }
    }
  }

  func edit(combine: Bool) {
    guard let origin = startGesture(), let view else { return }
    guard pending.allSatisfy(\.installed) else {
      report("Wait for the latest marks to appear before erasing or combining")
      return
    }
    let count = combine ? 2 : 1
    let targets = view.targets.suffix(count)
    guard targets.count == count else {
      report(combine ? "Combine needs two marks" : "Nothing to erase")
      return
    }
    let places = targets.map { $0[0] }
    let value: Object = combine ? ["combine": places, "as": "group"] : ["erase": places]
    submit(origin, value: value, overlay: nil, parts: targets.map { $0[1] })
  }

  func undo(redo: Bool = false) {
    guard let origin = startGesture(), let view else { return }
    let latest = pending.last(where: { !$0.installed || $0.id == view.meta.history.last?.id })
    if redo {
      guard let target = redoTarget, target == (latest?.act ?? view.meta.mine.last) else {
        report("Nothing to redo")
        return
      }
      submit(origin, value: ["undo": target], overlay: nil, isRedo: true)
    } else if let latest, !latest.answered {
      guard latest.undoOf == nil else {
        report("Waiting for the previous undo")
        return
      }
      pending.append(
        Pending(
          id: UUID().uuidString, origin: origin, stroke: nil,
          undoOf: latest.id, request: nil))
      report("Waiting to undo…")
    } else if let target = latest?.act ?? view.meta.mine.last {
      submit(origin, value: ["undo": target], overlay: nil)
    } else {
      report("Nothing to undo")
    }
  }

  func receive(_ kind: String, _ body: Object) {
    guard !closing else { return }
    switch kind {
    case "H":
      if let tick = integer(body["tick"]) { pipe.send("H", ["tick": tick]) }
      return
    case "S":
      if body["status"] as? String == "unresponsive" {
        report("Studio missed heartbeats — waiting for a reply")
      } else if body["status"] as? String == "stalled" {
        report("View stalled — requesting a fresh drawing")
        pipe.send("R")
      } else {
        report("Connected")
      }
    case "V":
      do {
        let full = try FullView(body, session: session, old: view)
        if full.meta.delivery != view?.meta.delivery {
          let first = view == nil
          view = full
          if first { restore(full.meta) }
          for i in pending.indices where full.covered.contains(pending[i].id) {
            pending[i].installed = true
          }
          pending.removeAll { $0.answered && $0.installed }
          changed()
        }
        pipe.send("I", ["session": session, "delivery": full.meta.delivery])
        flush()
      } catch {
        report("Invalid view — requesting a fresh drawing")
        pipe.send("R")
        return
      }
    case "A":
      guard body["session"] as? String == session,
        body["drawing"] as? String == view?.meta.drawing,
        let id = body["id"] as? String,
        let i = pending.firstIndex(where: { $0.id == id && !$0.answered }),
        pending[i].sent, integer(body["delivery"]) == pending[i].origin.delivery
      else { return }
      if body["conflict"] != nil || body["unresolved"] != nil {
        pause(
          body["conflict"] != nil
            ? "Drawing paused — request conflict for " + id
            : "Drawing paused — command outcome unknown for " + id)
        diagnostic(kind, body)
        return
      }
      let done = body["done"] as? Object
      let waiting = pending.firstIndex { $0.undoOf == id && $0.request == nil }
      if let why = (body["error"] ?? body["failed"] ?? done?["refused"] ?? done?["lost"]) as? String
      {
        if let waiting { pending.remove(at: waiting) }
        pending.remove(at: i)
        report((waiting == nil ? "Edit not saved — " : "Undo skipped — ") + why)
      } else if let act = integer(body["act"]), act > 0,
        done?["landed"] != nil || done?["erased"] != nil || integer(done?["undone"]) != nil
      {
        pending[i].act = act
        if done?["undone"] != nil && !pending[i].isRedo && i == pending.count - 1 {
          redoTarget = act
        }
        var skipped = false
        if let waiting {
          let intent = pending[waiting]
          do {
            pending[waiting].request = try intent.origin.encode(
              id: intent.id, value: ["undo": act], dependency: id)
          } catch {
            pending.remove(at: waiting)
            skipped = true
          }
        }
        if pending[i].installed { pending.remove(at: i) }
        report(
          skipped
            ? "Undo skipped — invalid request"
            : pending.contains(where: { !$0.answered }) ? "Saving…" : "Saved")
      } else {
        report("Unrecognized answer — save status unknown")
        diagnostic(kind, body)
        return
      }
      replaying.remove(id)
      if recovery?.saved.contains(id) == true { persist() }
      flush()
      drain()
    default: return
    }
    diagnostic(kind, body)
  }

  func quit() {
    guard !quitting else { return }
    quitting = true
    report("Closing…")
    drain()
    DispatchQueue.main.asyncAfter(deadline: .now() + 5) { [self] in
      if !closing {
        finish("Timed out waiting for Skai")
        pipe.send("Q")
      }
    }
    DispatchQueue.main.asyncAfter(deadline: .now() + 6) { [self] in pipe.onLoss() }
  }

  private func finish(_ reason: String) {
    guard !closing else { return }
    closing = true
    closeWarning = true
    quitting = true
    let remaining = pending.filter { !$0.answered }.count
    if remaining > 0 { persist() }
    let status = remaining > 0 ? " — \(remaining) pending. Check recovery on reopen" : ""
    fputs("Studio " + reason + status + "\n", stderr)
    report(reason + status)
  }

  func disconnected() {
    finish("Lost connection to Skai")
  }

  private func drain() {
    if quitting && !closing && pending.allSatisfy(\.answered) {
      closing = true
      pipe.send("Q")
    }
  }
}
