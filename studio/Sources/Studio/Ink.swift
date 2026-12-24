@preconcurrency import WebKit

// One worker for this paper, independent of the active conversation.
// The serial queue owns both pipes, so a long projection never blocks input.
final class Ink: NSObject, WKScriptMessageHandlerWithReply {
  static let path = ProcessInfo.processInfo.environment["SKAI_FIRST_JOURNAL"]
  static let queue = DispatchQueue(label: "studio.ink")
  static var checking: Bool {
    CommandLine.arguments.contains { $0.hasPrefix("--first-") }
  }

  private let process = Process()
  private let input = Pipe(), output = Pipe()
  private var seq: Int?
  private var stopped = false

  func userContentController(
    _ controller: WKUserContentController, didReceive message: WKScriptMessage,
    replyHandler: @escaping (Any?, String?) -> Void
  ) {
    guard message.frameInfo.isMainFrame, let line = message.body as? String,
      !line.contains("\n"), !line.contains("\r") else {
      replyHandler(nil, "Invalid request")
      return
    }
    Self.queue.async {
      do {
        let reply = try self.exchange(line)
        DispatchQueue.main.async { replyHandler(reply, nil) }
      } catch {
        self.stop()
        DispatchQueue.main.async { replyHandler(nil, error.localizedDescription) }
      }
    }
  }

  private func exchange(_ line: String) throws -> String {
    guard let path = Self.path, path.hasPrefix("/"), !stopped else { throw CocoaError(.fileReadInvalidFileName) }
    if process.executableURL == nil {
      process.executableURL = Bundle.main.executableURL!.deletingLastPathComponent().appendingPathComponent("skai-first")
      process.arguments = ["-journal", path]
      process.standardInput = input
      process.standardOutput = output
      _ = fcntl(input.fileHandleForWriting.fileDescriptor, F_SETNOSIGPIPE, 1)
      try process.run()
    }
    var request = Data(line.utf8)
    guard var fields = try JSONSerialization.jsonObject(with: request) as? [String: Any] else {
      throw CocoaError(.fileReadCorruptFile)
    }
    if fields["op"] as? String == "undo", let seq {
      fields["frame"] = seq
      request = try JSONSerialization.data(withJSONObject: fields)
    }
    try input.fileHandleForWriting.write(contentsOf: request + Data([10]))
    var reply = Data()
    repeat {
      // Replies are newline framed. The child keeps stdout open between requests.
      let chunk = output.fileHandleForReading.availableData
      guard !chunk.isEmpty else {
        throw CocoaError(.fileReadUnknown)
      }
      reply.append(chunk)
    } while reply.last != 10
    guard let result = try JSONSerialization.jsonObject(with: reply) as? [String: Any],
      let frame = result["seq"] as? Int, result["marks"] is [Any],
      let text = String(data: reply, encoding: .utf8)
    else { throw CocoaError(.fileReadCorruptFile) }
    seq = frame
    return text
  }

  func close() { Self.queue.async { self.stop() } }
  private func stop() {
    if stopped { return }
    stopped = true
    try? input.fileHandleForWriting.close()
    if process.isRunning { process.waitUntilExit() }
  }
}
