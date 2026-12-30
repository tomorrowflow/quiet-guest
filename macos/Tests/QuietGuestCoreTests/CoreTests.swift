import CoreAudio
import AVFoundation
@testable import QuietGuestCore
import XCTest

final class CoreTests: XCTestCase {
    private var folder: URL!

    override func setUp() {
        folder = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    }

    override func tearDown() { try? FileManager.default.removeItem(at: folder) }

    private func tone(seconds: Double, volume: Double) -> Data {
        let samples = (0 ..< Int(seconds * SoundFormat.rate)).map { Int16(sin(Double($0) * 0.1) * volume * 32767).littleEndian }
        return samples.withUnsafeBytes { Data($0) }
    }

    func testRecordingID() {
        let date = Date(timeIntervalSince1970: 0x6B33_7438)
        let one = Recording(title: "A", startedAt: date), two = Recording(title: "A", startedAt: date)
        XCTAssertNotNil(one.id.range(of: "^6b337438[0-9a-f]{16}$", options: .regularExpression))
        XCTAssertNotEqual(one.id, two.id)
    }

    /// The samples of a recording that was cut off are found and sent later.
    func testStoreKeepsWhatWasRecorded() throws {
        let store = try RecordingStore(folder: folder)
        let recording = Recording(title: "Workshop")
        try store.save(recording)
        let writer = SoundWriter()
        try writer.open(store.samples(of: recording.id))
        writer.write(tone(seconds: 1, volume: 0.1))
        writer.setPaused(true)
        writer.write(tone(seconds: 5, volume: 0.1))
        writer.setPaused(false)
        writer.write(tone(seconds: 1, volume: 0.1))
        XCTAssertEqual(writer.current.seconds, 2, accuracy: 0.01)
        // Not closed: the app was killed.

        let again = try RecordingStore(folder: folder)
        XCTAssertEqual(again.all().map(\.id), [recording.id])
        XCTAssertEqual(again.all().first?.title, "Workshop")
        let sound = try again.prepare(recording.id)
        XCTAssertEqual(try again.prepare(recording.id), sound, "the second try uses the same file")
        XCTAssertFalse(FileManager.default.fileExists(atPath: again.samples(of: recording.id).path))

        let file = try AVAudioFile(forReading: sound)
        XCTAssertEqual(Double(file.length) / file.fileFormat.sampleRate, 2, accuracy: 0.2)
        let buffer = try XCTUnwrap(AVAudioPCMBuffer(pcmFormat: file.processingFormat, frameCapacity: AVAudioFrameCount(file.length)))
        try file.read(into: buffer)
        let peak = (0 ..< Int(buffer.frameLength)).map { abs(buffer.floatChannelData![0][$0]) }.max()!
        XCTAssertEqual(peak, 0.7, accuracy: 0.1, "quiet sound is made louder")

        again.delete(recording.id)
        XCTAssertEqual(try FileManager.default.contentsOfDirectory(atPath: folder.path), [])
    }

    func testEmptyRecording() throws {
        let store = try RecordingStore(folder: folder)
        let recording = Recording(title: "Nothing")
        try store.save(recording)
        XCTAssertThrowsError(try store.prepare(recording.id)) { XCTAssertTrue($0 is SoundError) }
        FileManager.default.createFile(atPath: store.samples(of: recording.id).path, contents: nil)
        XCTAssertThrowsError(try store.prepare(recording.id)) { XCTAssertTrue($0 is SoundError) }
    }

    func testLevelAndGain() {
        XCTAssertEqual(SoundWriter.level(peak: 0), 0)
        XCTAssertEqual(SoundWriter.level(peak: 32768), 1)
        XCTAssertEqual(SoundWriter.level(peak: 1036), 0.5, accuracy: 0.01)
        XCTAssertEqual(SoundFile.gain(peak: 32768), 1, "loud sound is not changed")
        XCTAssertEqual(SoundFile.gain(peak: 5), 10, "noise is not blown up")
        XCTAssertEqual(SoundFile.gain(peak: 0), 1)
    }

    func testSilence() {
        let writer = SoundWriter()
        let now = Date()
        writer.write(Data(count: 4800), at: now)
        XCTAssertEqual(writer.current.lastBlock, now)
        XCTAssertNil(writer.current.lastSound)
        writer.write(tone(seconds: 0.1, volume: 0.1), at: now)
        XCTAssertEqual(writer.current.lastSound, now)
    }

    func testCandidates() {
        XCTAssertEqual(Server.candidates(for: URL(string: "http://localhost:3000")!).map(\.absoluteString), ["http://localhost:3000", "http://localhost:8080"])
        XCTAssertEqual(Server.candidates(for: URL(string: "https://guest.example.com")!).map(\.absoluteString), ["https://guest.example.com", "https://guest.example.com:8080"])
        XCTAssertEqual(Server.candidates(for: URL(string: "http://server:3001")!).map(\.absoluteString), ["http://server:3001", "http://server:8081", "http://server:8080"])
    }

    func testAddresses() {
        let addresses = { Server.addresses(for: $0).map(\.absoluteString) }
        XCTAssertEqual(addresses(" server "), ["https://server", "http://server", "http://server:3000", "http://server:3001"])
        XCTAssertEqual(addresses("server:3100/"), ["https://server:3100", "http://server:3100"])
        XCTAssertEqual(addresses("http://192.168.1.5"), ["http://192.168.1.5", "http://192.168.1.5:3000", "http://192.168.1.5:3001"])
        XCTAssertEqual(addresses("https://guest.example.com/"), ["https://guest.example.com"])
        for wrong in ["", "  ", "ftp://server", "http://", "two words"] { XCTAssertEqual(addresses(wrong), [], wrong) }
    }

    func testExposed() {
        let exposed = { Server.isExposed(URL(string: $0)!) }
        for safe in ["http://localhost:3000", "http://server:3000", "http://mac.local", "http://10.1.2.3", "http://172.20.0.1", "http://192.168.1.5:3000", "http://100.100.1.1", "http://a.b.ts.net", "https://guest.example.com", "http://[fe80::1]:3000"] {
            XCTAssertFalse(exposed(safe), safe)
        }
        for open in ["http://guest.example.com:3000", "http://8.8.8.8", "http://172.32.0.1", "http://10.example.com"] { XCTAssertTrue(exposed(open), open) }
    }

    // MARK: News

    private let now = Date(timeIntervalSince1970: 1_800_000_000)

    private func snapshot(_ meetings: [Meeting] = [], unlinked: [CalendarEntry] = [], transcripts: String = "[]") throws -> Snapshot {
        try Snapshot(
            meetings: Meetings(enabled: true, meetings: meetings, unlinked: unlinked),
            calendar: CalendarState(available: true, connected: true, settings: .init(category: "", language: "", modelSize: "", device: "", paused: false)),
            transcripts: Server.decoder.decode([Transcript].self, from: Data(transcripts.utf8))
        )
    }

    private func transcript(_ status: Int, overview: String = "", needsNames: Bool = false) -> String {
        #"[{"id":"6b3374380000000000000001","status":\#(status),"fileName":"1_WHSHPR_Plan v1.2.mp3","needsNames":\#(needsNames),"overview":"\#(overview)","openTasks":0,"recordedAt":"2026-12-29T10:00:00.123456789Z"}]"#
    }

    func testNewsOfMeetings() throws {
        let entry = CalendarEntry(id: "e", title: "Interview", start: now.addingTimeInterval(600))
        var meeting = Meeting(id: "m", title: "Weekly", joinAt: now, phase: "scheduled")
        let planned = try snapshot([meeting])
        XCTAssertEqual(news(from: planned, to: planned, at: now), [])
        meeting.phase = "waiting"
        let waiting = try snapshot([meeting])
        XCTAssertEqual(news(from: planned, to: waiting, at: now).map(\.title), ["Let the guest in"])
        meeting.phase = "recording"
        meeting.notice = "not_announced"
        XCTAssertEqual(try news(from: waiting, to: snapshot([meeting]), at: now).map(\.title), ["Recording", "Please tell the participants"])

        XCTAssertEqual(try news(from: planned, to: snapshot(unlinked: [entry]), at: now).map(\.id), ["elink"])
        XCTAssertEqual(try news(from: planned, to: snapshot(unlinked: [entry]), at: now.addingTimeInterval(-3600)), [], "too early")
        let linked = Meeting(id: "l", title: "Interview", joinAt: entry.start, phase: "scheduled")
        XCTAssertEqual(try snapshot([linked], unlinked: [entry]).withoutLink(after: now), [], "a link was added")
    }

    func testNewsOfTranscripts() throws {
        let running = try snapshot(transcripts: transcript(1))
        let named = try news(from: running, to: snapshot(transcripts: transcript(2, needsNames: true)), at: now)
        XCTAssertEqual(named.map(\.path), ["/read/6b3374380000000000000001?names"])
        XCTAssertEqual(named.map(\.body), ["Plan v1.2"])
        let done = try snapshot(transcripts: transcript(2))
        XCTAssertEqual(try news(from: done, to: snapshot(transcripts: transcript(2, overview: "Fine")), at: now).map(\.title), ["The summary is ready"])
        XCTAssertEqual(try news(from: running, to: snapshot(transcripts: transcript(2, overview: "Fine")), at: now).count, 1)
        XCTAssertEqual(try news(from: snapshot(transcripts: transcript(3)), to: done, at: now), [], "a translation is not news")
        XCTAssertEqual(try news(from: running, to: snapshot(transcripts: transcript(-1)), at: now).map(\.title), ["Could not be transcribed"])
        XCTAssertEqual(try news(from: snapshot(), to: done, at: now), [], "a file added in the browser")
    }

    func testLabels() throws {
        let label = { [self] (status: Int, now: Date) in try snapshot(transcripts: transcript(status)).transcripts[0].label(at: now) }
        let recorded = try snapshot(transcripts: transcript(2)).transcripts[0].date
        let noon = Calendar.current.startOfDay(for: recorded).addingTimeInterval(12 * 3600)
        let time = recorded.formatted(date: .omitted, time: .shortened)
        XCTAssertEqual(try label(2, noon), "Today, \(time)")
        XCTAssertEqual(try label(2, noon.addingTimeInterval(86400)), "Yesterday, \(time)")
        for days in [2.0, 400] {
            let text = try label(2, noon.addingTimeInterval(days * 86400))
            XCTAssertTrue(text.contains("29") && text.hasSuffix(time) && text.contains("2026") == (days > 100), text)
        }
        XCTAssertEqual(try label(1, noon), "Transcribing")
        XCTAssertEqual(try label(-1, noon), "Failed")
    }

    func testClock() {
        XCTAssertEqual([7, 754, 3723].map { clock($0) }, ["0:07", "12:34", "1:02:03"])
    }

    func testMicrophoneForRoom() {
        let mac = AudioInput(id: "mac", transport: kAudioDeviceTransportTypeBuiltIn)
        let pods = AudioInput(id: "pods", transport: kAudioDeviceTransportTypeBluetooth)
        let usb = AudioInput(id: "usb", transport: kAudioDeviceTransportTypeUSB)
        XCTAssertEqual(AudioInput.forRoom(system: pods, all: [usb, pods, mac], lidClosed: false), mac)
        XCTAssertEqual(AudioInput.forRoom(system: pods, all: [usb, pods, mac], lidClosed: true), pods)
        XCTAssertEqual(AudioInput.forRoom(system: pods, all: [usb, pods], lidClosed: false), pods) // Mac mini
        XCTAssertEqual(AudioInput.forRoom(system: usb, all: [usb, pods, mac], lidClosed: false), usb)
        XCTAssertNil(AudioInput.forRoom(system: nil, all: [], lidClosed: false))
    }

    func testAnnouncement() async throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [Answers.self]
        let server = Server(api: URL(string: "http://test")!, session: URLSession(configuration: configuration))
        for (chosen, text, sound) in [("de", "Hallo", "sound of de"), ("", Announcement.silent.text, nil), ("xx", Announcement.silent.text, nil)] as [(String, String, String?)] {
            Answers.paths = [
                "/api/meetings/settings": #"{"settings":{"announcement":"\#(chosen)"},"announcements":[{"language":"en","text":"Hello"},{"language":"de","text":"Hallo"}]}"#,
                "/api/announcements/de": "sound of de",
            ]
            let got = try await server.announcement()
            XCTAssertEqual(got, Announcement(text: text, sound: sound.map { Data($0.utf8) }))
            XCTAssertEqual(try JSONDecoder().decode(Announcement.self, from: JSONEncoder().encode(got)), got)
        }
        Answers.paths = [:] // an older server
        do {
            _ = try await server.announcement()
            XCTFail("This must fail, so that the previous one is kept")
        } catch {}
    }
}

private final class Answers: URLProtocol {
    nonisolated(unsafe) static var paths: [String: String] = [:]

    override class func canInit(with _: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}
    override func startLoading() {
        let text = Self.paths[request.url!.path]
        client?.urlProtocol(self, didReceive: HTTPURLResponse(url: request.url!, statusCode: text == nil ? 404 : 200, httpVersion: nil, headerFields: nil)!, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data((text ?? "Not Found").utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
}
