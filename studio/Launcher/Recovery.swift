import CryptoKit
import Foundation

// A recovery file contains only requests. In particular, neither installation
// nor the target act number of an unanswered dependency is inferred from ink.
private struct Record: Codable, Equatable {
  let id: String
  let origin: Gesture
  let stroke: Stroke?
  let undoOf: String?
  let request: Data?
  let isRedo: Bool

  init(_ p: Pending) {
    id = p.id
    origin = p.origin
    stroke = p.stroke
    undoOf = p.undoOf
    request = p.request
    isRedo = p.isRedo
  }

  func restore(_ info: FullView.Metadata, prior: Set<String>) throws -> Pending {
    guard origin.drawing.utf8.elementsEqual(info.drawing.utf8),
      origin.by.utf8.elementsEqual(info.by.utf8), origin.core == info.core,
      origin.delivery > 0, !origin.session.isEmpty, !origin.state.isEmpty,
      UUID(uuidString: id) != nil, !origin.pending.contains(id),
      Set(origin.pending).count == origin.pending.count
    else { throw PageError.invalid }
    try stroke?.validate()
    if let request {
      // Require the exact envelope the page would have built, including its
      // frozen scene. Keep the original bytes for transmission.
      guard request.count > 5, request.count <= 1 << 20,
        let act = try JSONSerialization.jsonObject(with: request.dropFirst(5)) as? Object,
        let made = act["made"] as? Object, let value = made["value"] as? Object,
        let parts = made["parts"] as? [String],
        try origin.encode(id: id, value: stroke?.value ?? value, parts: parts, dependency: undoOf)
          == request,
        undoOf == nil || integer(value["undo"]) != nil
      else { throw PageError.invalid }
    } else {
      guard let undoOf, prior.contains(undoOf), stroke == nil, !isRedo else {
        throw PageError.invalid
      }
    }
    return Pending(
      id: id, origin: origin, stroke: stroke, undoOf: undoOf,
      request: request, isRedo: isRedo)
  }
}

private func digest(_ bytes: Data) -> String {
  SHA256.hash(data: bytes).map { String(format: "%02x", $0) }.joined()
}

private struct Snapshot: Codable {
  let items: [Record]
  let checksum: String

  static func encode(_ items: [Record]) throws -> Data {
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.sortedKeys, .withoutEscapingSlashes]
    return try encoder.encode(Snapshot(items: items, checksum: digest(try encoder.encode(items))))
  }
}

// The page owns this lock from first full view through exit. The lock lives
// beside the snapshot because rename changes the snapshot inode.
final class Recovery {
  private let file: URL
  private let lock: FileHandle
  private var previous: Data?
  private(set) var saved = Set<String>()

  init(_ info: FullView.Metadata) throws {
    let fm = FileManager.default
    let root: URL
    if let path = ProcessInfo.processInfo.environment["SKAI_RECOVERY_DIR"] {
      root = URL(fileURLWithPath: path, isDirectory: true)
    } else {
      root = try fm.url(
        for: .applicationSupportDirectory, in: .userDomainMask,
        appropriateFor: nil, create: true
      )
      .appendingPathComponent("Skai Studio/Skai3/Recovery", isDirectory: true)
    }
    try fm.createDirectory(
      at: root, withIntermediateDirectories: true,
      attributes: [.posixPermissions: 0o700])
    let key = digest(Data((info.drawing + "\0" + info.by).utf8))
    file = root.appendingPathComponent(key + ".json")
    let fd = open(
      root.appendingPathComponent(key + ".lock").path,
      O_CREAT | O_RDWR | O_NOFOLLOW | O_CLOEXEC, 0o600)
    guard fd >= 0 else { throw failure() }
    lock = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
    guard flock(fd, LOCK_EX | LOCK_NB) == 0 else { throw failure() }
  }

  private func read() throws -> Data? {
    let fd = open(file.path, O_RDONLY | O_NONBLOCK | O_NOFOLLOW)
    if fd < 0 && errno == ENOENT { return nil }
    guard fd >= 0 else { throw failure() }
    let handle = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
    defer { try? handle.close() }
    var st = stat()
    guard fstat(fd, &st) == 0, st.st_mode & S_IFMT == S_IFREG, st.st_size <= 64 << 20,
      let data = try handle.read(upToCount: Int(st.st_size)), data.count == st.st_size
    else { throw PageError.invalid }
    return data
  }

  func load(_ info: FullView.Metadata) throws -> [Pending] {
    guard let data = try read() else { return [] }
    let records = try JSONDecoder().decode(Snapshot.self, from: data).items
    guard records.count <= 64, try Snapshot.encode(records) == data else { throw PageError.invalid }
    var result: [Pending] = []
    var seen = [String: Record]()
    let ids = Set(records.map(\.id))
    for record in records {
      if let earlier = seen[record.id] {
        guard earlier == record else { throw PageError.invalid }
        continue
      }
      guard record.origin.pending.allSatisfy({ !ids.contains($0) || seen[$0] != nil })
      else { throw PageError.invalid }
      result.append(try record.restore(info, prior: Set(seen.keys)))
      seen[record.id] = record
    }
    guard result.count <= 32, result.reduce(0, { $0 + $1.bytes }) <= 8 << 20
    else { throw PageError.full }
    saved = ids
    previous = data
    return result
  }

  // Called on the main thread, with the merged queue in capture order.
  func save(_ pending: [Pending]) throws {
    let records = pending.filter { !$0.answered }.map(Record.init)
    let data = try Snapshot.encode(records)
    guard try read() == previous else { throw PageError.invalid }
    if data == previous { return }
    let dir = file.deletingLastPathComponent()
    let temp = dir.appendingPathComponent(".\(UUID().uuidString).tmp")
    let fd = open(temp.path, O_WRONLY | O_CREAT | O_EXCL, 0o600)
    guard fd >= 0 else { throw failure() }
    let out = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
    defer { unlink(temp.path) }
    try inject("write")
    try out.write(contentsOf: data)
    try inject("sync")
    try out.synchronize()
    try out.close()
    try inject("rename")
    guard rename(temp.path, file.path) == 0 else { throw failure() }
    previous = data
    saved = Set(records.map(\.id))
    let d = open(dir.path, O_RDONLY | O_DIRECTORY)
    guard d >= 0 else { throw failure() }
    defer { close(d) }
    try inject("dirsync")
    guard fsync(d) == 0 else { throw failure() }
  }

  private func inject(_ stage: String) throws {
    let env = ProcessInfo.processInfo.environment
    if env["SKAI_STUDIO_TEST"] != nil && env["SKAI_RECOVERY_FAILURE"] == stage {
      throw POSIXError(.EIO)
    }
  }
}

private func failure() -> POSIXError {
  POSIXError(POSIXErrorCode(rawValue: errno) ?? .EIO)
}
