import AppKit
import AVFoundation
import Observation
import QuietGuestCore

/// Records what is said in the room.
@MainActor @Observable
final class Room {
    enum Phase { case off, testing, announcing, recording, paused }

    private(set) var phase = Phase.off
    private(set) var level = 0.0
    private(set) var seconds = 0.0
    private(set) var microphone = ""
    private(set) var problem: String?
    private(set) var denied = false
    private(set) var recording: Recording?
    var title = ""
    /// Seconds until the recording starts or goes on after the announcement.
    private(set) var announcement: Double?
    private var announcedAt = Date()
    var onAnnounced: () -> Void = {}

    /// nil if nobody chose one.
    var microphoneID: String? = UserDefaults.standard.string(forKey: "microphone") {
        didSet {
            UserDefaults.standard.set(microphoneID, forKey: "microphone")
            if phase != .off { listen() }
        }
    }

    var isRecording: Bool { phase == .recording || phase == .paused }
    /// Whether the guest is to be seen on the screen.
    var isPresent: Bool { isRecording || phase == .announcing }
    static let defaultTitle = "Meeting in the room"
    private static let noSound: TimeInterval = 3 // until the microphone is started again
    private static let starting: TimeInterval = 10 // Bluetooth takes some seconds
    private static let quiet: TimeInterval = 20
    private static let neededBytes = 1_000_000_000 // several hours
    private static let reminder: TimeInterval = 2 * 3600

    private let store: RecordingStore
    private let writer = SoundWriter()
    private var source: SoundSource?
    private var sourceStarted = Date()
    private var timer: Timer?
    private var activity: NSObjectProtocol?
    private var nextReminder: TimeInterval = 0
    var onReminder: (String) -> Void = { _ in }
    /// Replaced when the app is tested without a microphone.
    var makeSource: (String?) -> SoundSource = { Microphone(id: $0) }
    var needsPermission = true

    init(store: RecordingStore) { self.store = store }

    /// Listens without keeping anything, so that the level can be checked.
    func test() async {
        guard phase == .off else { return }
        if needsPermission, await !AVCaptureDevice.requestAccess(for: .audio) {
            denied = true
            return
        }
        guard phase == .off else { return }
        denied = false
        phase = .testing
        listen()
        let timer = Timer(timeInterval: 0.1, repeats: true) { [weak self] _ in
            MainActor.assumeIsolated { self?.tick() }
        }
        RunLoop.main.add(timer, forMode: .common)
        self.timer = timer
    }

    /// Nothing is recorded meanwhile. Before the first time, `onAnnounced` has to start it.
    func announce(for seconds: TimeInterval) {
        guard phase == .testing || isRecording else { return }
        if phase == .testing { phase = .announcing }
        announcedAt = Date().addingTimeInterval(seconds)
        announcement = seconds
        writer.setPaused(true)
    }

    func endAnnouncement() {
        guard announcement != nil else { return }
        announcement = nil
        writer.setPaused(phase == .paused)
        if phase == .announcing { onAnnounced() }
    }

    /// Returns why it cannot start.
    func start() -> String? {
        guard phase == .testing || phase == .announcing else { return nil }
        let name = title.trimmingCharacters(in: .whitespacesAndNewlines)
        let new = Recording(title: name.isEmpty ? Self.defaultTitle : name)
        do {
            let free = try store.folder.resourceValues(forKeys: [.volumeAvailableCapacityForImportantUsageKey])
                .volumeAvailableCapacityForImportantUsage ?? .max
            guard free > Self.neededBytes else {
                return "Less than 1 GB is free on this Mac."
            }
            try store.save(new)
            try writer.open(store.samples(of: new.id))
        } catch {
            store.delete(new.id)
            return error.localizedDescription
        }
        recording = new
        seconds = 0
        nextReminder = Self.reminder
        phase = .recording
        // The Mac must not fall asleep in the middle of a meeting.
        activity = ProcessInfo.processInfo.beginActivity(
            options: [.userInitiated, .idleSystemSleepDisabled], reason: "Recording in the room"
        )
        return nil
    }

    func togglePause() {
        guard isRecording else { return }
        phase = phase == .paused ? .recording : .paused
        writer.setPaused(phase == .paused || announcement != nil)
    }

    /// Stops the microphone. Returns the recording, if there was one.
    @discardableResult
    func stop() -> Recording? {
        timer?.invalidate()
        timer = nil
        source?.stop()
        source = nil
        writer.close()
        if let activity { ProcessInfo.processInfo.endActivity(activity) }
        activity = nil
        defer {
            phase = .off
            recording = nil
            problem = nil
            title = ""
            announcement = nil
            level = 0
        }
        return recording
    }

    private func listen() {
        source?.stop()
        let source = makeSource(microphoneID)
        self.source = source
        sourceStarted = Date()
        microphone = source.name
        do { try source.start(into: writer) } catch { problem = error.localizedDescription }
    }

    private func tick() {
        let state = writer.current
        let now = Date()
        seconds = state.seconds
        level = phase == .paused ? 0 : state.level
        if announcement != nil {
            announcement = max(announcedAt.timeIntervalSince(now), 0)
            if now >= announcedAt { endAnnouncement() }
        }
        let lastBlock = max(state.lastBlock ?? .distantPast, sourceStarted)
        let lastSound = max(state.lastSound ?? .distantPast, sourceStarted)
        if let error = state.error {
            problem = "The recording cannot be saved: \(error)"
        } else if now.timeIntervalSince(lastBlock) > (lastBlock == sourceStarted ? Self.starting : Self.noSound) {
            // It was unplugged, or the Mac was asleep.
            listen()
            problem = "The microphone does not answer. Trying again…"
        } else if state.lastBlock ?? .distantPast < sourceStarted {
            // Starting
        } else if now.timeIntervalSince(lastSound) > Self.quiet {
            problem = "The microphone is silent. Is it switched off?"
        } else {
            problem = nil
        }
        if phase == .recording, seconds > nextReminder {
            nextReminder += Self.reminder
            onReminder(clock(seconds))
        }
    }
}
