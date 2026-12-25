import Foundation

// Compiled with studio/Sources/Studio/Recovery.swift by tests/recovery.sh. Appends to runs.jsonl.
@main enum RecoveryTest {
  static func main() throws {
    let out = CommandLine.arguments[1], folder = URL(fileURLWithPath: CommandLine.arguments[2])
    let log = String(repeating: "a", count: 32), other = String(repeating: "b", count: 32)
    let runs = open(out, O_WRONLY | O_APPEND | O_CREAT, 0o600)
    var failed = 0
    var cases = 0

    func run(
      _ name: String, _ spec: String, before: [String: String], entries: [[String]], readOnly: Bool = false,
      expect: (Recovery.Found, [String: String], [String?]) -> Bool
    ) throws {
      cases += 1
      let place = folder.appending(path: "case\(cases)")
      try FileManager.default.createDirectory(at: place, withIntermediateDirectories: true)
      for (file, text) in before { try text.write(to: place.appending(path: file), atomically: false, encoding: .utf8) }
      if readOnly { chmod(place.path, 0o500) }
      let recovery = Recovery(path: place.appending(path: "recovery.json").path)
      let found = recovery.open(log: log, actor: "human")
      let errors: [String?] = entries.map { list in
        do {
          try recovery.replace(list)
          return nil
        } catch { return error.localizedDescription }
      }
      chmod(place.path, 0o700)
      var after: [String: String] = [:]
      for file in try FileManager.default.contentsOfDirectory(atPath: place.path) {
        after[file] = try String(contentsOf: place.appending(path: file), encoding: .utf8)
      }
      let ok = expect(found, after, errors)
      if !ok { failed += 1 }
      print(ok ? "ok    " : "FAILED", name)
      let line: [String: Any] = [
        "case": "recovery file: " + name, "function": "Recovery.open, then replace for each of entries", "spec": spec,
        "input": ["log": log, "actor": "human", "files": before, "entries": entries, "folderIsReadOnly": readOnly] as [String: Any],
        "output": [
          "text": found.text as Any? ?? NSNull(), "ids": found.ids,
          "leftAlone": found.leftAlone.map { [$0.file.lastPathComponent, $0.why] },
          "errors": errors.map { $0 as Any? ?? NSNull() }, "files": after,
        ] as [String: Any],
      ]
      let data = try JSONSerialization.data(withJSONObject: line, options: [.sortedKeys, .withoutEscapingSlashes])
      try FileHandle(fileDescriptor: runs).write(contentsOf: data + Data([10]))
    }
    func file(_ log: String, _ entries: String = "", actor: String = "human", version: Int = 1) -> String {
      "{\"version\":\(version),\"log\":\"\(log)\",\"actor\":\"\(actor)\",\"requests\":[\(entries)]}"
    }
    let entry = #"{"undoes":"r41","request":{"id":"r42","op":"act","scene":{"x":0.1}}}"#
    let left = "A file with another `log` or `actor`, or that cannot be read, is left alone, and a new file gets another name"
    func requests(_ text: String?) -> Int? {
      let whole = try? JSONSerialization.jsonObject(with: Data((text ?? "").utf8)) as? [String: Any]
      return (whole?["requests"] as? [Any])?.count
    }

    try run("none, then two, then one, then none", "The file is replaced as its requests are finished, and removed with the last",
      before: [:], entries: [[entry, entry], [entry]]) { found, after, errors in
      found.text == nil && requests(after["recovery.json"]) == 1 && after.count == 1 && errors == [nil, nil]
        && after["recovery.json"]!.contains(entry)
    }
    try run("the last is finished", "removed with the last", before: ["recovery.json": file(log, entry)],
      entries: [[]]) { found, after, _ in found.ids == ["r42"] && after.isEmpty }
    try run("ours", "requests in the file are sent exactly as they are", before: ["recovery.json": file(log, entry)],
      entries: []) { found, after, _ in found.text == file(log, entry) && after["recovery.json"] == found.text }
    for (name, text) in [
      ("another log", file(other, entry)), ("another actor", file(log, entry, actor: "ai")),
      ("another version", file(log, entry, version: 2)), ("not JSON", "{\"version\":1,"), ("empty", ""),
      ("an entry without an id", file(log, #"{"request":{}}"#)),
    ] {
      try run(name, left, before: ["recovery.json": text], entries: [[entry]]) { found, after, errors in
        found.text == nil && found.leftAlone.count == 1 && after["recovery.json"] == text
          && requests(after["recovery-2.json"]) == 1 && errors == [nil]
      }
    }
    try run("ours has the second name", left,
      before: ["recovery.json": file(other), "recovery-2.json": file(log, entry)], entries: [[entry, entry]]) { found, after, _ in
      found.ids == ["r42"] && after["recovery.json"] == file(other) && requests(after["recovery-2.json"]) == 2 && after.count == 2
    }
    try run("two of others", left, before: ["recovery.json": file(other), "recovery-2.json": "?"], entries: [[entry]]) { found, after, _ in
      found.leftAlone.count == 2 && requests(after["recovery-3.json"]) == 1
    }
    try run("a gap", left, before: ["recovery-2.json": file(log, entry)], entries: []) { found, _, _ in found.ids == ["r42"] }
    try run("cannot be written", "If that cannot be written the person is told", before: ["recovery.json": file(log, entry)],
      entries: [[entry, entry]], readOnly: true) { _, after, errors in
      errors[0] != nil && after["recovery.json"] == file(log, entry) && after.count == 1
    }
    print(failed == 0 ? "nothing failed" : "\(failed) failed")
    exit(failed == 0 ? 0 : 1)
  }
}
