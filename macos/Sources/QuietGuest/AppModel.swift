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
    private(set) var address = UserDefaults.standard.string(forKey: "address") ?? AppModel.defaultAddress

    let room: Room
    private let store: RecordingStore
    private var server: Server?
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
        room.onReminder = { [weak self] time in
            self?.notify(News(id: "room" + time, title: "Still recording in the room", body: "For \(time) so far.", path: "/"))
        }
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

    /// Returns false if this is not an address.
    func setAddress(_ text: String) -> Bool {
        var text = text.trimmingCharacters(in: .whitespacesAndNewlines)
        while text.hasSuffix("/") { text.removeLast() }
        guard let url = URL(string: text), ["http", "https"].contains(url.scheme), url.host?.isEmpty == false else { return false }
        UserDefaults.standard.set(text, forKey: "address")
        address = text
        server = nil
        snapshot = nil
        connection = .connecting
        lastRefresh = .distantPast
        page = .menu
        return true
    }

    // MARK: Room

    func openRoom() {
        page = .room
        Task { await room.test() }
    }

    func leaveRoom() {
        if !room.isRecording { room.stop() }
        page = .menu
    }

    func finishRoom() {
        page = .menu
        guard let recording = room.stop() else { return }
        pending = store.all()
        uploads[recording.id] = nil
        send()
    }

    func discardRoom() {
        page = .menu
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
            if room.isRecording { page = .menu }
            if page == .room { Task { await room.test() } }
        } else {
            failure = nil
            // Do not listen while nobody can see it.
            if !room.isRecording { room.stop() }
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
        ["localhost", "127.0.0.1"].contains(URL(string: address)?.host)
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
        func show(_ snapshot: Snapshot?, _ connection: Connection, page: Page = .menu, pending: [Recording] = [], uploads: [String: Upload] = [:]) {
            self.snapshot = snapshot
            self.connection = connection
            self.page = page
            self.pending = pending
            self.uploads = uploads
        }
    #endif
}
