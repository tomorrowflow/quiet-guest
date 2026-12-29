import Foundation

/// Something worth a notification. The same `id` is never shown twice.
public struct News: Equatable, Sendable {
    public let id: String
    public let title: String
    public let body: String
    public let path: String // to open in the web app

    public init(id: String, title: String, body: String, path: String) {
        self.id = id
        self.title = title
        self.body = body
        self.path = path
    }
}

/// Compares what the server says now with what it said before.
public func news(from before: Snapshot, to now: Snapshot, at date: Date) -> [News] {
    var news: [News] = []
    let phases = Dictionary(before.meetings.meetings.map { ($0.id, $0) }, uniquingKeysWith: { $1 })
    for meeting in now.meetings.meetings {
        let old = phases[meeting.id]
        if meeting.phase != old?.phase {
            let text: (String, String)? = switch meeting.phase {
            case "waiting": ("Let the guest in", "It waits in the lobby of “\(meeting.title)”.")
            case "recording": ("Recording", meeting.title)
            case "failed": ("Could not be recorded", meeting.title)
            default: nil
            }
            if let text { news.append(News(id: meeting.id + meeting.phase, title: text.0, body: text.1, path: "/")) }
        }
        if meeting.notice == "not_announced", old?.notice != meeting.notice {
            news.append(News(
                id: meeting.id + "notice", title: "Please tell the participants",
                body: "The recording of “\(meeting.title)” could not be announced.", path: "/"
            ))
        }
    }

    let known = Dictionary(before.transcripts.map { ($0.id, $0) }, uniquingKeysWith: { $1 })
    for item in now.transcripts {
        guard let old = known[item.id] else { continue }
        if item.isDone, !item.overview.isEmpty, old.overview.isEmpty {
            news.append(News(id: item.id + "summary", title: "The summary is ready", body: item.title, path: item.path))
        } else if item.isDone, old.status == 0 || old.status == 1 {
            let title = item.needsNames ? "The transcript is ready. Who was speaking?" : "The transcript is ready"
            news.append(News(id: item.id + "done", title: title, body: item.title, path: item.path))
        } else if item.status < 0, old.status >= 0 {
            news.append(News(id: item.id + "failed", title: "Could not be transcribed", body: item.title, path: "/recordings"))
        }
    }

    for entry in now.withoutLink(after: date) where (0 ... 15 * 60).contains(entry.start.timeIntervalSince(date)) {
        news.append(News(
            id: entry.id + "link", title: "No link, so it cannot be recorded",
            body: "“\(entry.title)” starts soon.", path: "/"
        ))
    }
    return news
}

/// 0:07, 12:34 or 1:02:03
public func clock(_ seconds: Double) -> String {
    let all = Int(seconds)
    let short = String(format: "%d:%02d", all / 60 % 60, all % 60)
    return all < 3600 ? short : String(format: "%d:%02d:%02d", all / 3600, all / 60 % 60, all % 60)
}
