import Foundation

public struct Meeting: Decodable, Identifiable, Equatable, Sendable {
    public let id: String
    public let title: String
    public var joinAt: Date?
    public var phase: String
    public var error: String?
    public var calendar: String?
    public var notice: String?

    public var isLive: Bool { ["joining", "waiting", "recording", "finishing"].contains(phase) }
}

/// A meeting in the calendar that is not recorded.
public struct CalendarEntry: Decodable, Identifiable, Equatable, Sendable {
    public let id: String
    public let title: String
    public let start: Date
}

public struct Meetings: Decodable, Equatable, Sendable {
    public var enabled = false
    public var meetings: [Meeting] = []
    public var unlinked: [CalendarEntry] = []
    public var skipped: [CalendarEntry] = []
}

public struct CalendarState: Decodable, Equatable, Sendable {
    public struct Settings: Decodable, Equatable, Sendable {
        public var category: String
        public var language: String
        public var modelSize: String
        public var device: String
        public var paused: Bool
    }

    public var available: Bool
    public var connected: Bool?
    public var error: String?
    public var settings: Settings
}

public struct Transcript: Decodable, Identifiable, Equatable, Sendable {
    public let id: String
    public var status: Int
    public var fileName: String
    public var sourceUrl: String?
    public var progress: Double?
    public var needsNames: Bool
    public var overview: String
    public var recordedAt: Date?

    /// As in the web app, see recordings.js.
    public var title: String {
        guard let range = fileName.range(of: "_WHSHPR_") else { return fileName.isEmpty ? sourceUrl ?? id : fileName }
        return (String(fileName[range.upperBound...]) as NSString).deletingPathExtension
    }

    /// An ID starts with the time at which it was made.
    public var date: Date {
        recordedAt ?? Date(timeIntervalSince1970: Double(UInt32(id.prefix(8), radix: 16) ?? 0))
    }

    public var isDone: Bool { status == 2 }
    public var path: String { isDone ? "/read/\(id)" + (needsNames && overview.isEmpty ? "?names" : "") : "/recordings" }

    /// What is still going on with it, and otherwise when it was recorded. Many have the
    /// same title.
    public func label(at now: Date = Date()) -> String {
        switch status {
        case ..<0: "Failed"
        case 0: "Waiting"
        case 1: (progress ?? 0) > 0 && progress! < 1 ? "\(Int(progress! * 100)) %" : "Transcribing"
        case 3: "Translating"
        default: "\(day(at: now)), \(date.formatted(date: .omitted, time: .shortened))"
        }
    }

    private func day(at now: Date) -> String {
        let calendar = Calendar.current
        let days = calendar.dateComponents([.day], from: calendar.startOfDay(for: date), to: calendar.startOfDay(for: now)).day ?? 0
        if days == 0 { return "Today" }
        if days == 1 { return "Yesterday" }
        let sameYear = calendar.isDate(date, equalTo: now, toGranularity: .year)
        return date.formatted(sameYear ? .dateTime.day().month(.abbreviated) : .dateTime.day().month(.abbreviated).year())
    }
}

/// What the server said at one moment.
public struct Snapshot: Equatable, Sendable {
    public var meetings: Meetings
    public var calendar: CalendarState
    public var transcripts: [Transcript] // newest first

    public init(meetings: Meetings, calendar: CalendarState, transcripts: [Transcript]) {
        self.meetings = meetings
        self.calendar = calendar
        self.transcripts = transcripts.sorted { $0.date > $1.date }
    }

    public var live: [Meeting] { meetings.meetings.filter(\.isLive) }
    public var failed: [Meeting] { meetings.meetings.filter { $0.phase == "failed" } }

    /// The next one today that will be recorded.
    public func next(after now: Date) -> Meeting? {
        meetings.meetings
            .filter { $0.phase == "scheduled" && $0.joinAt.map { Calendar.current.isDate($0, inSameDayAs: now) } == true }
            .min { $0.joinAt! < $1.joinAt! }
    }

    /// Marked meetings today that cannot be recorded, because nobody gave a link.
    public func withoutLink(after now: Date) -> [CalendarEntry] {
        meetings.unlinked.filter { entry in
            Calendar.current.isDate(entry.start, inSameDayAs: now) && !meetings.meetings.contains {
                $0.title == entry.title && ($0.joinAt.map { abs($0.timeIntervalSince(entry.start)) < 60 } ?? true)
            }
        }
    }
}

public struct ServerError: LocalizedError, Equatable {
    public let message: String
    public init(message: String) { self.message = message }
    public var errorDescription: String? { message }
}

/// The API of the backend.
public struct Server: Sendable {
    public let api: URL
    /// An older server would store a recording again each time it is sent.
    public let takesRecordings: Bool
    /// What suits this server, until something else was chosen in the settings.
    let device: String
    let model: String
    let session: URLSession

    init(api: URL, takesRecordings: Bool = false, device: String? = nil, model: String? = nil, session: URLSession = .shared) {
        self.api = api
        self.takesRecordings = takesRecordings
        self.device = device == "cuda" ? "cuda" : "cpu"
        self.model = model.flatMap { $0.isEmpty ? nil : $0 } ?? "large-v3"
        self.session = session
    }

    /// The backend is behind the address of the web app, or beside it: on port 8080, or on
    /// 8081 if the web app is on 3001 (docker-compose.local.yml).
    public static func candidates(for web: URL) -> [URL] {
        var parts = URLComponents(url: web, resolvingAgainstBaseURL: false)
        parts?.path = ""
        let beside = (web.port == 3001 ? [8081, 8080] : [8080]).compactMap { port in
            parts?.port = port
            return parts?.url
        }
        return [web] + beside.filter { $0 != web }
    }

    /// What somebody can mean who types an address, the best first. Empty if it is none.
    public static func addresses(for text: String) -> [URL] {
        var text = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if text.hasSuffix("://") { return [] }
        while text.hasSuffix("/") { text.removeLast() }
        let typed = text.contains("://")
        guard let first = URLComponents(string: typed ? text : "http://" + text), ["http", "https"].contains(first.scheme),
              let host = first.host, !host.isEmpty else { return [] }
        func with(_ scheme: String, _ port: Int?) -> URL? {
            var parts = first
            parts.scheme = scheme
            parts.port = port
            return parts.url
        }
        if first.port != nil { return (typed ? [first.url] : [with("https", first.port), first.url]).compactMap { $0 } }
        if first.scheme == "https" { return [first.url].compactMap { $0 } }
        return ((typed ? [] : [with("https", nil)]) + [first.url, with("http", 3000), with("http", 3001)]).compactMap { $0 }
    }

    /// Finds the server somebody means.
    public static func locate(_ text: String, session: URLSession = .shared) async -> URL? {
        let addresses = addresses(for: text)
        return await withTaskGroup(of: (Int, Bool).self) { group in
            for (number, address) in addresses.enumerated() {
                group.addTask { (number, await find(for: address, timeout: 5, session: session) != nil) }
            }
            var found: [Int] = []
            for await (number, works) in group where works { found.append(number) }
            return found.min().map { addresses[$0] }
        }
    }

    /// Whether the way to this address leaves the computer and the local network without
    /// encryption, as far as the name tells.
    public static func isExposed(_ address: URL) -> Bool {
        guard address.scheme != "https", let host = address.host else { return false }
        if !host.contains(".") || host.contains(":") { return false } // a name without a domain, or IPv6
        if [".local", ".lan", ".home.arpa", ".internal", ".ts.net"].contains(where: host.lowercased().hasSuffix) { return false }
        let numbers = host.split(separator: ".").map { Int($0) }
        guard numbers.count == 4, let a = numbers[0], let b = numbers[1], numbers[2] != nil, numbers[3] != nil else { return true }
        return !(a == 10 || a == 127 || a == 192 && b == 168 || a == 172 && (16 ... 31).contains(b)
            || a == 169 && b == 254 || a == 100 && (64 ... 127).contains(b))
    }

    public static func find(for web: URL, timeout: TimeInterval = 10, session: URLSession = .shared) async -> Server? {
        struct System: Decodable {
            let bytes: Int
            let recordings: Bool?
            let device: String?
            let model: String?
        }
        // If there is no web page at the address, what runs on port 8080 does not belong to it.
        guard let (_, page) = try? await session.data(for: URLRequest(url: web, timeoutInterval: timeout)), page.mimeType == "text/html" else { return nil }
        for url in candidates(for: web) {
            if let system = try? await Server(api: url, session: session).get("api/system", as: System.self) {
                return Server(api: url, takesRecordings: system.recordings == true, device: system.device, model: system.model, session: session)
            }
        }
        return nil
    }

    static let decoder: JSONDecoder = {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .custom { decoder in
            let text = try decoder.singleValueContainer().decode(String.self)
            // Go writes as many decimals as it has, which the formatter does not accept.
            let whole = text.replacingOccurrences(of: #"\.\d+"#, with: "", options: .regularExpression)
            guard let date = ISO8601DateFormatter().date(from: whole) else {
                throw DecodingError.dataCorrupted(.init(codingPath: decoder.codingPath, debugDescription: text))
            }
            return date
        }
        return decoder
    }()

    @discardableResult
    func send(_ method: String, _ path: String, body: Data? = nil) async throws -> Data {
        var request = URLRequest(url: api.appendingPathComponent(path), timeoutInterval: 10)
        request.httpMethod = method
        request.cachePolicy = .reloadIgnoringLocalCacheData
        if let body {
            request.httpBody = body
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        let (data, response) = try await session.data(for: request)
        try Self.check(response, data)
        return data
    }

    static func check(_ response: URLResponse, _ data: Data) throws {
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        guard (200 ..< 300).contains(status) else {
            let text = String(decoding: data.prefix(200), as: UTF8.self)
            throw ServerError(message: text.isEmpty || text.hasPrefix("<") ? "The server answered with an error (\(status))." : text)
        }
    }

    func get<T: Decodable>(_ path: String, as type: T.Type) async throws -> T {
        try Self.decoder.decode(type, from: await send("GET", path))
    }

    public func snapshot() async throws -> Snapshot {
        async let meetings = get("api/meetings", as: Meetings.self)
        async let calendar = get("api/calendar", as: CalendarState.self)
        async let transcripts = get("api/list-transcriptions", as: [Transcript]?.self)
        return try await Snapshot(meetings: meetings, calendar: calendar, transcripts: transcripts ?? [])
    }

    /// Cancels a planned guest, makes one leave, or clears a failed meeting.
    public func stop(meeting id: String) async throws { try await send("DELETE", "api/meetings/\(id)") }

    public func setPaused(_ paused: Bool) async throws {
        // Everything else has to stay as it is, also what this app does not know.
        let state = try JSONSerialization.jsonObject(with: await send("GET", "api/calendar")) as? [String: Any]
        guard var settings = state?["settings"] as? [String: Any] else { throw ServerError(message: "The settings could not be read.") }
        settings["paused"] = paused
        try await send("PUT", "api/calendar/settings", body: JSONSerialization.data(withJSONObject: settings))
    }

    /// Sends a recording. It is safe to repeat this: the server recognizes the ID.
    public func upload(
        _ recording: Recording, sound: URL, settings: CalendarState.Settings?, progress: @escaping @Sendable (Double) -> Void
    ) async throws {
        guard takesRecordings else {
            throw ServerError(message: "The server of Quiet Guest needs an update before it can take recordings.")
        }
        let form = Form()
        let body = sound.deletingLastPathComponent().appendingPathComponent(recording.id + ".upload")
        defer { try? FileManager.default.removeItem(at: body) }
        // The same settings the form of the web app starts with.
        try form.write([
            ("id", recording.id), ("title", recording.title),
            ("recordedAt", ISO8601DateFormatter().string(from: recording.startedAt)),
            ("language", settings.flatMap { $0.language.isEmpty ? nil : $0.language } ?? "auto"),
            ("modelSize", settings.flatMap { $0.modelSize.isEmpty ? nil : $0.modelSize } ?? model),
            ("device", settings.flatMap { $0.modelSize.isEmpty ? nil : $0.device } ?? device),
            ("beam_size", "5"), ("vad_filter", "true"), ("vad_threshold", "0.2"), ("diarize", "true"),
        ], file: sound, to: body)

        var request = URLRequest(url: api.appendingPathComponent("api/transcriptions"), timeoutInterval: 300)
        request.httpMethod = "POST"
        request.setValue(form.contentType, forHTTPHeaderField: "Content-Type")
        let (data, response) = try await session.upload(for: request, fromFile: body, delegate: UploadProgress(progress))
        try Self.check(response, data)
        struct Saved: Decodable { let id: String }
        guard (try? Self.decoder.decode(Saved.self, from: data))?.id == recording.id else {
            throw ServerError(message: "The server did not confirm the recording.")
        }
    }
}

private final class UploadProgress: NSObject, URLSessionTaskDelegate {
    let report: @Sendable (Double) -> Void
    init(_ report: @escaping @Sendable (Double) -> Void) { self.report = report }

    func urlSession(_: URLSession, task _: URLSessionTask, didSendBodyData _: Int64, totalBytesSent sent: Int64, totalBytesExpectedToSend total: Int64) {
        if total > 0 { report(Double(sent) / Double(total)) }
    }
}

/// A multipart form, written to a file because recordings can be long.
struct Form {
    let boundary = "quiet-guest-" + UUID().uuidString
    var contentType: String { "multipart/form-data; boundary=\(boundary)" }

    func write(_ fields: [(String, String)], file: URL, to target: URL) throws {
        FileManager.default.createFile(atPath: target.path, contents: nil, attributes: [.posixPermissions: 0o600])
        let output = try FileHandle(forWritingTo: target)
        defer { try? output.close() }
        for (name, value) in fields {
            try output.write(contentsOf: Data("--\(boundary)\r\nContent-Disposition: form-data; name=\"\(name)\"\r\n\r\n\(value)\r\n".utf8))
        }
        try output.write(contentsOf: Data("--\(boundary)\r\nContent-Disposition: form-data; name=\"file\"; filename=\"recording.m4a\"\r\nContent-Type: audio/mp4\r\n\r\n".utf8))
        let input = try FileHandle(forReadingFrom: file)
        defer { try? input.close() }
        while let block = try input.read(upToCount: 1 << 20), !block.isEmpty { try output.write(contentsOf: block) }
        try output.write(contentsOf: Data("\r\n--\(boundary)--\r\n".utf8))
    }
}
