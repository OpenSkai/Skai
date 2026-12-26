import Foundation

// The recovery file: requests that nobody has answered, from one end of Studio to the next
// start. STUDIO.md, "Ending". A file that belongs to another log or actor, or that cannot
// be read, is left alone, and ours then has another name beside it: recovery-2.json, and
// so on. Entries are JSON that the page wrote, and are kept as text.
final class Recovery {
  private struct Contents: Decodable {
    struct Entry: Decodable {
      struct Request: Decodable { let id: String }
      let undoes: String?
      let request: Request
    }
    let version: Int
    let log, actor: String
    let requests: [Entry]
  }
  struct Found {
    var text: String?  // the file that is ours, if there is one
    var ids: [String] = []
    var leftAlone: [(file: URL, why: String)] = []
  }
  struct Failure: LocalizedError {
    let errorDescription: String?
  }

  let path: URL?
  private(set) var file: URL?
  private var log = "", actor = ""
  init(path: String?) { self.path = path.map { URL(fileURLWithPath: $0) } }

  private func named(_ n: Int) -> URL? {
    guard let path, n > 1 else { return path }
    let kind = path.pathExtension
    let stem = path.deletingPathExtension().lastPathComponent + "-\(n)"
    return path.deletingLastPathComponent().appending(path: kind.isEmpty ? stem : stem + "." + kind)
  }

  func open(log: String, actor: String) -> Found {
    (self.log, self.actor) = (log, actor)
    var found = Found(), free: URL?
    for candidate in (1...99).compactMap(named) {
      guard FileManager.default.fileExists(atPath: candidate.path) else {
        free = free ?? candidate
        continue
      }
      do {
        let data = try Data(contentsOf: candidate)
        let contents = try JSONDecoder().decode(Contents.self, from: data)
        if contents.version != 1 {
          found.leftAlone.append((candidate, "it has another version"))
        } else if contents.log != log {
          found.leftAlone.append((candidate, "it belongs to another log"))
        } else if contents.actor != actor {
          found.leftAlone.append((candidate, "it belongs to \(contents.actor)"))
        } else if found.text == nil {
          file = candidate
          found.text = String(decoding: data, as: UTF8.self)
          found.ids = contents.requests.map(\.request.id)
        }
      } catch {
        found.leftAlone.append((candidate, "it cannot be read"))
      }
    }
    file = file ?? free
    return found
  }

  // The file holds exactly these entries afterwards, or what it held before. Without any
  // it is gone.
  func replace(_ entries: [String]) throws {
    guard let file else { throw Failure(errorDescription: "Studio was not given a recovery file.") }
    if entries.isEmpty {
      if unlink(file.path) != 0 && errno != ENOENT { throw failure("remove", file) }
    } else {
      let head = "{\"version\":1,\"log\":\(try quoted(log)),\"actor\":\(try quoted(actor)),\"requests\":[\n"
      let new = URL(fileURLWithPath: file.path + ".new")
      let descriptor = Darwin.open(new.path, O_WRONLY | O_CREAT | O_TRUNC | O_CLOEXEC, 0o600)
      guard descriptor >= 0 else { throw failure("write", new) }
      defer { close(descriptor) }
      try FileHandle(fileDescriptor: descriptor)
        .write(contentsOf: Data((head + entries.joined(separator: ",\n") + "\n]}\n").utf8))
      try sync(descriptor, new)
      guard rename(new.path, file.path) == 0 else { throw failure("replace", file) }
    }
    let folder = file.deletingLastPathComponent()
    let descriptor = Darwin.open(folder.path, O_RDONLY | O_CLOEXEC)
    guard descriptor >= 0 else { throw failure("open", folder) }
    defer { close(descriptor) }
    try sync(descriptor, folder)
  }

  private func quoted(_ text: String) throws -> String {
    String(decoding: try JSONEncoder().encode(text), as: UTF8.self)
  }
  // Not every disk knows F_FULLFSYNC.
  private func sync(_ descriptor: Int32, _ what: URL) throws {
    guard fcntl(descriptor, F_FULLFSYNC) == 0 || fsync(descriptor) == 0 else { throw failure("sync", what) }
  }
  private func failure(_ what: String, _ file: URL) -> Failure {
    Failure(errorDescription: "Cannot \(what) \(file.path): \(String(cString: strerror(errno)))")
  }
}
