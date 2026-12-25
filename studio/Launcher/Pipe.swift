import Foundation

typealias Object = [String: Any]
enum PageError: Error { case invalid, disconnected, full }

func integer(_ value: Any?) -> Int? {
  guard let n = value as? NSNumber, CFGetTypeID(n) != CFBooleanGetTypeID(),
    !["d", "f"].contains(String(cString: n.objCType))
  else { return nil }
  return n as? Int
}

func frame(_ kind: String, _ body: Object) throws -> Data {
  let payload = try JSONSerialization.data(withJSONObject: body, options: [.sortedKeys])
  guard payload.count + 5 <= (kind == "A" ? 1 << 20 : 1024) else { throw PageError.full }
  var length = UInt32(payload.count).bigEndian
  var data = Data(kind.utf8)
  withUnsafeBytes(of: &length) { data.append(contentsOf: $0) }
  data.append(payload)
  return data
}

// All queue changes happen on the UI thread. Only one write may block in the kernel.
final class PipeLink {
  private let requests = FileHandle(fileDescriptor: 3)
  private let replies = FileHandle(fileDescriptor: 4)
  private var controls: [String: Data] = [:]
  private var acts: [Data] = []
  private var writing = false
  var onLoss: () -> Void = {}
  var onClose: () -> Void = {}

  func send(_ kind: String, _ body: Object = [:]) {
    do { controls[kind] = try frame(kind, body) } catch {
      onLoss()
      return
    }
    flush()
  }

  func submit(_ data: Data) {
    acts.append(data)
    flush()
  }

  private func flush() {
    guard !writing else { return }
    let kind: String
    let data: Data
    if let key = ["I", "Q", "F", "H", "R"].first(where: { controls[$0] != nil }) {
      kind = key
      data = controls.removeValue(forKey: key)!
    } else if !acts.isEmpty {
      kind = "A"
      data = acts.removeFirst()
    } else {
      return
    }
    writing = true
    DispatchQueue.global().async { [self] in
      do { try requests.write(contentsOf: data) } catch {
        DispatchQueue.main.async { self.onLoss() }
        return
      }
      DispatchQueue.main.async {
        self.writing = false
        if kind == "Q" { self.onClose() } else { self.flush() }
      }
    }
  }

  private func read(_ count: Int) throws -> Data {
    var result = Data()
    while result.count < count {
      guard let more = try replies.read(upToCount: count - result.count), !more.isEmpty
      else { throw PageError.disconnected }
      result.append(more)
    }
    return result
  }

  func listen(_ receive: @escaping (String, Object) -> Void) {
    DispatchQueue.global().async { [self] in
      do {
        while true {
          try autoreleasepool {
            let header = try read(5)
            let kind = String(decoding: header.prefix(1), as: UTF8.self)
            let length = header.dropFirst().reduce(0) { $0 * 256 + Int($1) }
            let limits = ["V": 32 << 20, "A": 64 << 10, "H": 1024, "S": 1024]
            guard let limit = limits[kind], length + 5 <= limit else { throw PageError.invalid }
            let data = try read(length)
            guard let object = (try? JSONSerialization.jsonObject(with: data)) as? Object else {
              if kind == "V" {
                DispatchQueue.main.sync { send("R") }
                return
              }
              throw PageError.invalid
            }
            // A hung window must also stop acknowledging heartbeats.
            DispatchQueue.main.sync { receive(kind, object) }
          }
        }
      } catch { DispatchQueue.main.async { self.onLoss() } }
    }
  }
}
