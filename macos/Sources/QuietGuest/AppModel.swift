import AppKit
import Observation
import QuietGuestCore
import ServiceManagement

@MainActor @Observable
final class AppModel {
    enum Page: Equatable { case menu, room, stop(Meeting), discard, address }
    enum Connection { case connecting, connected, lost }
    struct Upload: Equatable {
        var progress: Double?
        var error: String?
    }

    static let defaultAddress = "http://localhost:3000"

    var page = Page.menu
    private(set) var connection = Connection.connecting
    private(set) var snapshot: Snapshot?
    private(set) var pending: [Recording] = []
    private(set) var uploads: [String: Upload] = [:]
    private(set) var failure: String? // of the last thing the user asked for
    private(set) var opensAtLogin = SMAppService.mainApp.status == .enabled
    private(set) var address = UserDefaults.standard.string(forKey: "address") ?? AppModel.localAddress
    /// Nobody has said yet where the server is.
    private var isNew: Bool { UserDefaults.standard.string(forKey: "address") == nil }

    /// The installer writes down which port it used.
    static var localAddress: String {
        let settings = try? String(contentsOf: .homeDirectory.appendingPathComponent("quiet-guest/.env"), encoding: .utf8)
        let port = settings?.split(separator: "\n").last { $0.hasPrefix("PORT=") }.flatMap { Int($0.dropFirst(5)) }
        return port.map { "http://localhost:\($0)" } ?? defaultAddress
    }

    static func isLocal(_ address: String) -> Bool { ["localhost", "127.0.0.1"].contains(URL(string: address)?.host) }

    let room: Room
    private(set) var announcement: Announcement
    /// Shown while recording, with a click.
    var isSmall = UserDefaults.standard.bool(forKey: "smallGuest") {
        didSet { UserDefaults.standard.set(isSmall, forKey: "smallGuest") }
    }
    private(set) var speakerProblem: String?
    private let speaker = Speaker()
    private let store: RecordingStore
    private(set) var server: Server?
    private var sending = false
    private var refreshing = false
    private var panelOpen = false
    private var told: Set<String> = []
    private var lastRefresh = Date.distantPast
    private var lastUpload = Date.distantPast
    private var timer: Timer?
    private var triedDocker = false
    private var startingUntil = Date.distantPast
    var notify: (News) -> Void = { _ in }
    var closePanel: () -> Void = {}

    init(store: RecordingStore) {
        self.store = store
        room = Room(store: store)
        let saved = try? Data(contentsOf: Self.announcementFile(store))
        announcement = saved.flatMap { try? JSONDecoder().decode(Announcement.self, from: $0) } ?? .silent
        room.onReminder = { [weak self] time in
            self?.notify(News(id: "room" + time, title: "Still recording in the room", body: "For \(time) so far.", path: "/"))
        }
        room.onAnnounced = { [weak self] in self?.startRoom() }
    }

    private static func announcementFile(_ store: RecordingStore) -> URL {
        store.folder.deletingLastPathComponent().appendingPathComponent("announcement.json")
    }

    /// Kept, because recording also works without a server.
    private func loadAnnouncement() async {
        guard let server, let new = try? await server.announcement(), new != announcement else { return }
        announcement = new
        try? JSONEncoder().encode(new).write(to: Self.announcementFile(store), options: .atomic)
    }

    func begin() {
        pending = store.all()
        #if !DEBUG
            // Meetings are only recorded while everything runs, so this is on until the user
            // switches it off. macOS tells the user about it.
            if !UserDefaults.standard.bool(forKey: "choseLogin") { setLogin(true) }
        #endif
        let timer = Timer(timeInterval: 1, repeats: true) { [weak self] _ in
            MainActor.assumeIsolated { self?.tick() }
        }
        RunLoop.main.add(timer, forMode: .common)
        self.timer = timer
        tick()
    }

    private func tick() {
        let now = Date()
        let busy = panelOpen || snapshot?.live.isEmpty == false || connection != .connected
        if now.timeIntervalSince(lastRefresh) >= (busy ? 5 : 15) {
            lastRefresh = now
            Task { await refresh() }
        }
        if now.timeIntervalSince(lastUpload) >= 30 { send() }
    }

    // MARK: Server

    func refresh() async {
        guard !refreshing else { return }
        refreshing = true
        defer { refreshing = false }
        // The server may have been installed in the meantime.
        if isNew, server == nil { address = Self.localAddress }
        let asked = address
        do {
            if server == nil, let web = URL(string: asked) { server = await Server.find(for: web) }
            guard let server else { throw ServerError(message: "") }
            let new = try await server.snapshot()
            guard asked == address else { return }
            if let snapshot {
                for item in news(from: snapshot, to: new, at: Date()) where told.insert(item.id).inserted { notify(item) }
            }
            if snapshot != new { snapshot = new }
            if connection != .connected {
                connection = .connected
                startingUntil = .distantPast
                triedDocker = true
                send()
                Task { await loadAnnouncement() }
            }
        } catch {
            guard asked == address else { return }
            server = nil
            #if !DEBUG
                // Once, so that Docker stays closed if the user quits it later.
                if !triedDocker, canStartDocker { startDocker() }
                triedDocker = true
            #endif
            connection = isStarting ? .connecting : .lost
        }
    }

    private func ask(_ action: @escaping (Server) async throws -> Void) {
        failure = nil
        guard let server else { return }
        Task {
            do { try await action(server) } catch { failure = error.localizedDescription }
            await refresh()
        }
    }

    func stop(_ meeting: Meeting) {
        page = .menu
        ask { try await $0.stop(meeting: meeting.id) }
    }

    func togglePaused() {
        guard let paused = snapshot?.calendar.settings.paused else { return }
        ask { try await $0.setPaused(!paused) }
    }

    func use(_ url: URL) {
        address = url.absoluteString
        UserDefaults.standard.set(address, forKey: "address")
        server = nil
        snapshot = nil
        connection = .connecting
        lastRefresh = .distantPast
        page = .menu
    }

    // MARK: Room

    func openRoom() {
        page = .room
        speakerProblem = announcement.sound == nil ? nil : Speaker.problem
        Task { await room.test() }
        Task {
            await loadAnnouncement()
            speakerProblem = announcement.sound == nil ? nil : Speaker.problem
        }
    }

    /// Before a recording, and again for those who come later.
    func announce() {
        guard room.phase == .testing || room.isRecording, room.announcement == nil else { return }
        speakerProblem = announcement.sound == nil ? nil : Speaker.problem
        let spoken = announcement.sound.flatMap { speaker.say($0) }
        // Long enough to read it if nobody says it.
        room.announce(for: spoken.map { $0 + 0.5 } ?? 6)
        page = .menu
        closePanel()
    }

    /// Nobody waits for the end of the announcement.
    func skipAnnouncement() {
        speaker.stop()
        room.endAnnouncement()
    }

    private func startRoom() {
        guard let problem = room.start() else { return }
        room.stop()
        failure = problem
        notify(News(id: "room" + UUID().uuidString, title: "Not recording", body: problem, path: "/"))
    }

    func leaveRoom() {
        if !room.isPresent { room.stop() }
        page = .menu
    }

    func finishRoom() {
        page = .menu
        speaker.stop()
        guard let recording = room.stop() else { return }
        pending = store.all()
        uploads[recording.id] = nil
        send()
    }

    func discardRoom() {
        page = .menu
        speaker.stop()
        guard let recording = room.stop() else { return }
        store.delete(recording.id)
    }

    /// Sends what the server does not have yet, one after the other.
    func send() {
        lastUpload = Date()
        guard !sending else { return }
        let waiting = pending.filter { $0.id != room.recording?.id }
        guard !waiting.isEmpty else { return }
        sending = true
        Task {
            defer { sending = false }
            for recording in waiting { await send(recording) }
        }
    }

    private func send(_ recording: Recording) async {
        let id = recording.id, store = store
        do {
            let sound = try await Task.detached { try store.prepare(id) }.value
            guard let server else {
                uploads[id] = Upload(error: "Waiting for Quiet Guest")
                return
            }
            uploads[id] = Upload(progress: 0)
            try await server.upload(recording, sound: sound, settings: snapshot?.calendar.settings) { part in
                Task { @MainActor in
                    if self.uploads[id]?.progress != nil { self.uploads[id]?.progress = part }
                }
            }
            store.delete(id)
            uploads[id] = nil
            pending.removeAll { $0.id == id }
            await refresh()
        } catch SoundError.empty {
            store.delete(id)
            pending.removeAll { $0.id == id }
            failure = "“\(recording.title)” has no sound, so it was not kept."
        } catch {
            uploads[id] = Upload(error: error.localizedDescription)
        }
    }

    // MARK: The rest

    func panel(open: Bool) {
        panelOpen = open
        if open {
            opensAtLogin = SMAppService.mainApp.status == .enabled
            lastRefresh = .distantPast
            tick()
            if room.isPresent { page = .menu }
            if page == .room { Task { await room.test() } }
            if page == .menu, isNew, connection == .lost, !room.isPresent { page = .address }
        } else {
            failure = nil
            // Do not listen while nobody can see it.
            if !room.isPresent { room.stop() }
            if page != .room { page = .menu }
        }
    }

    func open(_ path: String) {
        if let url = URL(string: address + path) { NSWorkspace.shared.open(url) }
        closePanel()
    }

    func toggleLogin() {
        setLogin(!opensAtLogin)
        if SMAppService.mainApp.status == .requiresApproval { SMAppService.openSystemSettingsLoginItems() }
    }

    private func setLogin(_ on: Bool) {
        UserDefaults.standard.set(true, forKey: "choseLogin")
        do {
            if on { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
        } catch {
            failure = error.localizedDescription
        }
        opensAtLogin = SMAppService.mainApp.status == .enabled
    }

    private static let docker = URL(fileURLWithPath: "/Applications/Docker.app")

    /// The server may run in Docker on this Mac, which does not start by itself.
    var canStartDocker: Bool {
        Self.isLocal(address)
            && FileManager.default.fileExists(atPath: Self.docker.path)
            && NSRunningApplication.runningApplications(withBundleIdentifier: "com.docker.docker").isEmpty
    }

    func startDocker() {
        let options = NSWorkspace.OpenConfiguration()
        options.activates = false
        options.hides = true
        NSWorkspace.shared.openApplication(at: Self.docker, configuration: options)
        startingUntil = Date().addingTimeInterval(Self.dockerTime)
        connection = .connecting
    }

    /// The installer asks its questions in the Terminal. It is opened from a copy, because
    /// macOS blocks scripts inside an app that was downloaded.
    func installServer() {
        do {
            guard let script = Bundle.main.url(forResource: "install", withExtension: "sh") else { throw CocoaError(.fileNoSuchFile) }
            let copy = URL.applicationSupportDirectory.appendingPathComponent("Quiet Guest/Install Quiet Guest.command")
            try Data(contentsOf: script).write(to: copy)
            try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: copy.path)
            NSWorkspace.shared.open([copy], withApplicationAt: URL(fileURLWithPath: "/System/Applications/Utilities/Terminal.app"), configuration: NSWorkspace.OpenConfiguration())
            page = .menu
            closePanel()
        } catch {
            page = .menu
            failure = error.localizedDescription
        }
    }

    /// Docker was started and the server needs a moment.
    var isStarting: Bool { Date() < startingUntil }
    private static let dockerTime: TimeInterval = 180

    var needsAttention: Bool {
        guard connection != .lost else { return true }
        guard let snapshot else { return false }
        return snapshot.calendar.error?.isEmpty == false || !snapshot.failed.isEmpty
            || snapshot.live.contains { $0.phase == "waiting" || $0.notice != nil }
            || !snapshot.withoutLink(after: Date()).isEmpty
    }

    #if DEBUG
        func preview(address: String) { self.address = address }
        func preview(_ announcement: Announcement, problem: String? = nil) { (self.announcement, speakerProblem) = (announcement, problem) }

        func show(_ snapshot: Snapshot?, _ connection: Connection, page: Page = .menu, pending: [Recording] = [], uploads: [String: Upload] = [:]) {
            self.snapshot = snapshot
            self.connection = connection
            self.page = page
            self.pending = pending
            self.uploads = uploads
        }
    #endif
}
