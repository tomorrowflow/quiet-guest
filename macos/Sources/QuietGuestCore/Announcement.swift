import Foundation

/// What is said and shown before a recording starts, as chosen in the settings.
public struct Announcement: Codable, Equatable, Sendable {
    public var text: String
    public var sound: Data? // an MP3, nil if it is only shown

    public init(text: String, sound: Data? = nil) {
        self.text = text
        self.sound = sound
    }

    /// Until a server was asked, and if the announcement is switched off there.
    public static let silent = Announcement(
        text: "Hello, this is Quiet Guest. This conversation is now being recorded and transcribed. If you do not agree, please say so now."
    )
}

extension Server {
    public func announcement() async throws -> Announcement {
        struct Answer: Decodable {
            struct Settings: Decodable { let announcement: String }
            struct Text: Decodable { let language, text: String }
            let settings: Settings
            let announcements: [Text]
        }
        let answer = try await get("api/meetings/settings", as: Answer.self)
        guard let chosen = answer.announcements.first(where: { $0.language == answer.settings.announcement }) else { return .silent }
        return try await Announcement(text: chosen.text, sound: send("GET", "api/announcements/\(chosen.language)"))
    }
}
