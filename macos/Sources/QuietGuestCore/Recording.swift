import Foundation

/// A recording made with this Mac that the server does not have yet.
public struct Recording: Codable, Identifiable, Equatable, Sendable {
    /// Becomes the ID of the transcription, so the server never stores a recording twice.
    public let id: String
    public var title: String
    public let startedAt: Date

    public init(title: String, startedAt: Date = Date()) {
        id = Self.newID(at: startedAt)
        self.title = title
        self.startedAt = startedAt
    }

    /// A MongoDB ObjectID: the time in seconds, then random bytes.
    static func newID(at date: Date) -> String {
        let time = UInt32(clamping: Int(date.timeIntervalSince1970))
        let random = (0 ..< 8).map { _ in String(format: "%02x", UInt8.random(in: .min ... .max)) }
        return String(format: "%08x", time) + random.joined()
    }
}

/// Keeps recordings on disk until the server has them. The sound is written as plain
/// samples, which need no closing: after a crash everything up to that moment is there.
public struct RecordingStore: Sendable {
    public let folder: URL

    public init(folder: URL) throws {
        self.folder = folder
        try FileManager.default.createDirectory(
            at: folder, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700]
        )
    }

    public func samples(of id: String) -> URL { folder.appendingPathComponent(id + ".pcm") }
    public func sound(of id: String) -> URL { folder.appendingPathComponent(id + ".m4a") }
    private func info(of id: String) -> URL { folder.appendingPathComponent(id + ".json") }

    public func save(_ recording: Recording) throws {
        try JSONEncoder().encode(recording).write(to: info(of: recording.id), options: .atomic)
    }

    /// Oldest first. Files that cannot be read are left alone.
    public func all() -> [Recording] {
        let files = (try? FileManager.default.contentsOfDirectory(at: folder, includingPropertiesForKeys: nil)) ?? []
        return files.filter { $0.pathExtension == "json" }
            .compactMap { try? JSONDecoder().decode(Recording.self, from: Data(contentsOf: $0)) }
            .sorted { $0.startedAt < $1.startedAt }
    }

    public func delete(_ id: String) {
        for file in [samples(of: id), sound(of: id), info(of: id)] {
            try? FileManager.default.removeItem(at: file)
        }
    }

    /// The compressed file to send. It replaces the samples.
    public func prepare(_ id: String) throws -> URL {
        let sound = sound(of: id), samples = samples(of: id)
        guard FileManager.default.fileExists(atPath: samples.path) else {
            if FileManager.default.fileExists(atPath: sound.path) { return sound }
            throw SoundError.empty
        }
        let draft = folder.appendingPathComponent(id + ".draft.m4a")
        try? FileManager.default.removeItem(at: draft)
        try SoundFile.compress(samples, to: draft)
        try? FileManager.default.removeItem(at: sound)
        try FileManager.default.moveItem(at: draft, to: sound)
        try FileManager.default.removeItem(at: samples)
        return sound
    }
}
