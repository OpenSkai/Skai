import SwiftUI
import WebKit

// Draws in the real window with real mouse events. scripts/skai3-studio.sh runs each
// stage in its own launch, so whatever the next one finds came from the log.
//   -Skai3Check draw|reopen|undo|undone   -Skai3Out FOLDER
@MainActor func checkStrokes(_ web: WKWebView, _ stage: String) async {
  let out = URL(fileURLWithPath: UserDefaults.standard.string(forKey: "Skai3Out") ?? ".")
  func js(_ source: String) async throws -> Any? { try await web.evaluateJavaScript(source) }
  func until(_ condition: String) async throws {
    for _ in 0..<200 {
      if try await js("!!(\(condition))") as? Bool == true { return }
      try await Task.sleep(for: .milliseconds(25))
    }
    print("Failed", stage, condition, try await js("JSON.stringify({marks,acts:[...skai3.acts.keys()],frame:skai3.frame,entries:entries.map(e=>e.text)})") ?? "")
    exit(1)
  }
  func mouse(_ type: NSEvent.EventType, _ x: CGFloat, _ y: CGFloat) {
    let window = web.window!
    let at = web.convert(NSPoint(x: x, y: web.isFlipped ? y : web.bounds.height - y), to: nil)
    let event = NSEvent.mouseEvent(
      with: type, location: at, modifierFlags: [], timestamp: ProcessInfo.processInfo.systemUptime,
      windowNumber: window.windowNumber, context: nil, eventNumber: 0, clickCount: 1, pressure: 1)!
    switch type {
    case .leftMouseDown: web.mouseDown(with: event)
    case .leftMouseUp: web.mouseUp(with: event)
    default: web.mouseDragged(with: event)
    }
  }
  func draw(_ points: [(Double, Double)], pace: Int = 4) async throws {
    mouse(.leftMouseDown, points[0].0, points[0].1)
    for (x, y) in points.dropFirst() {
      try await Task.sleep(for: .milliseconds(pace))
      mouse(.leftMouseDragged, x, y)
    }
    mouse(.leftMouseUp, points.last!.0, points.last!.1)
  }
  func wave(_ x: Double, _ y: Double, _ n: Int = 40) -> [(Double, Double)] {
    (0..<n).map { (i: Int) -> (Double, Double) in
      let t = Double(i)
      return (x + t * 5.25, y + 28 * sin(t / 4))
    }
  }
  // The same view and the same pencil in every launch, since the tray is on the canvas too.
  // The texture, which is random, is not.
  func save(_ name: String) async throws {
    _ = try await js("X=211.5;Y=97.25;scale=1.37;color=blue;size=4;refresh();true")
    try await until("!dirty && !frame")
    let marks = try await js("JSON.stringify(marks.map(({points,color,size})=>({points,color,size})))") as! String
    let pixels = try await js("baseCanvas.toDataURL()") as! String
    try marks.write(to: out.appending(path: name + ".marks.json"), atomically: true, encoding: .utf8)
    try Data(base64Encoded: String(pixels.dropFirst(22)))!.write(to: out.appending(path: name + ".canvas.png"))
    let image = try await web.takeSnapshot(configuration: nil)
    try NSBitmapImageRep(data: image.tiffRepresentation!)!.representation(using: .png, properties: [:])!
      .write(to: out.appending(path: name + ".window.png"))
  }
  do {
    try await until("skai3 && skai3.frame && active")
    // A covered window gets no animation frames.
    web.window?.orderFrontRegardless()
    _ = try await js("openPaper();true")
    try await until("cover.hidden")
    let settled = "!skai3.acts.size && !skai3.live"
    switch stage {
    case "draw":
      _ = try await js("""
        window.took=[];window.gaps=[];window.last=0
        const plain=finishMark
        finishMark=()=>{const t=performance.now(),m=skai3.live;plain();m?.saved.then(()=>took.push(performance.now()-t))}
        requestAnimationFrame(function f(t){if(last && drag)gaps.push(t-last);last=t;requestAnimationFrame(f)})
        color=blue;size=4;refresh();true
        """)
      try await draw(wave(120, 200))
      _ = try await js("color=red;command('/size 9');X-=33.3;Y+=12.7;zoom(400,300,.73);true")  // panned and zoomed out
      try await draw(wave(180, 330))
      _ = try await js("color=green;command('/size 3');zoom(500,300,2.1);true")
      try await draw(wave(300, 420))
      try await draw([(620, 250)])  // a tap
      try await until("marks.length===4 && marks[3].points.length===2 && " + settled)
      // A canceled gesture leaves nothing, on the paper or in the log.
      mouse(.leftMouseDown, 500, 200)
      mouse(.leftMouseDragged, 540, 260)
      try await until("marks.length===5")
      _ = try await js("paper.dispatchEvent(new PointerEvent('pointercancel',{pointerId:1}));true")
      mouse(.leftMouseUp, 540, 260)
      try await until("marks.length===4 && " + settled)
      // Clicking the paper with the Click tool pans and draws nothing.
      _ = try await js("clickTool=true;window.panned=X;refresh();true")
      try await draw([(450, 480), (470, 490), (490, 500)])
      try await until("marks.length===4 && X!==panned")
      _ = try await js("clickTool=false;color=plum;zoom(500,300,1);true")
      for i in 0..<20 {
        let x = Double(150 + i % 5 * 30), y = Double(250 + i * 12)
        try await draw(wave(x, y, 12), pace: 1)
      }
      try await until("marks.length===24 && " + settled)
      let report = try await js("""
        (()=>{const s=a=>[...a].sort((x,y)=>x-y),q=(a,p)=>+s(a)[Math.floor((a.length-1)*p)].toFixed(1)
        return JSON.stringify({strokes:took.length,penUpToSaved:{median:q(took,.5),max:q(took,1)},
          frameWhileDrawing:{frames:gaps.length,median:q(gaps,.5),p95:q(gaps,.95),max:q(gaps,1)}})})()
        """)
      print("Milliseconds", report ?? "")
      try await save("draw")
    case "reopen":
      try await until("marks.length===24")
      try await save("reopen")
    case "undo":
      try await until("marks.length===24")
      _ = try await js("input.dispatchEvent(new KeyboardEvent('keydown',{key:'z',metaKey:true,cancelable:true}));command('/undo');true")
      try await until("marks.length===22 && " + settled)
      try await save("undo")
    default:
      try await until("marks.length===22")
      try await save("undone")
    }
    print("Passed", stage)
    NSApp.terminate(nil)
  } catch {
    print("Failed", stage, error)
    exit(1)
  }
}
