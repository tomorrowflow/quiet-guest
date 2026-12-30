#if DEBUG
    import AppKit
    import QuietGuestCore
    import SwiftUI

    /// Reads samples from a file as if they came from a microphone.
    final class FileSource: SoundSource {
        let name = "Test sound"
        private let data: Data
        private var timer: DispatchSourceTimer?

        init(_ url: URL) throws { data = try Data(contentsOf: url) }

        func start(into writer: SoundWriter) {
            let block = SoundFormat.bytesPerSecond / 10
            var position = 0
            let timer = DispatchSource.makeTimerSource(queue: DispatchQueue(label: "test sound"))
            timer.schedule(deadline: .now(), repeating: 0.1)
            timer.setEventHandler { [data] in
                if position + block > data.count { position = 0 }
                writer.write(data.subdata(in: position ..< position + block))
                position += block
            }
            timer.resume()
            self.timer = timer
        }

        func stop() { timer?.cancel() }
    }

    /// For looking at the app without a server, a microphone or a click.
    @MainActor
    enum Preview {
        private static func value(_ name: String) -> String? { ProcessInfo.processInfo.environment[name] }

        /// True if it only draws pictures.
        static func run(_ model: AppModel) -> Bool {
            setvbuf(stdout, nil, _IONBF, 0)
            if let path = value("QG_SOUND") {
                // Test sounds must never reach the real server.
                precondition(model.address != AppModel.defaultAddress, "Give a test server with -address")
                model.room.needsPermission = false
                model.room.makeSource = { _ in try! FileSource(URL(fileURLWithPath: path)) }
            }
            if let folder = value("QG_PICTURES") {
                Task { await draw(model, to: URL(fileURLWithPath: folder)) }
                return true
            }
            if let seconds = value("QG_RECORD").flatMap(Double.init) {
                Task {
                    // Records once, sends it and quits. Never to the server that is really used.
                    model.begin()
                    for _ in 0 ..< 50 where model.server == nil { try? await Task.sleep(for: .milliseconds(100)) }
                    guard let port = model.server?.api.port, port != 8080 else {
                        print("no test server:", model.server?.api.absoluteString ?? "none")
                        exit(1)
                    }
                    await model.room.test()
                    model.room.title = "Test: in the room"
                    model.announce()
                    print("announced for", model.room.announcement ?? 0, "|", Speaker.description)
                    while model.room.phase == .announcing { try? await Task.sleep(for: .milliseconds(50)) }
                    try? await Task.sleep(for: .seconds(seconds))
                    if value("QG_CRASH") != nil { kill(getpid(), SIGKILL) }
                    print("recorded", model.room.seconds, model.room.problem ?? "no problem")
                    model.finishRoom()
                    await finish(model)
                }
                return true
            }
            if value("QG_SEND") != nil {
                model.begin()
                Task { await finish(model) }
                return true
            }
            return false
        }

        private static func finish(_ model: AppModel) async {
            for _ in 0 ..< 100 where !model.pending.isEmpty { try? await Task.sleep(for: .milliseconds(200)) }
            print("not sent:", model.pending.map(\.title), model.uploads.values.compactMap(\.error), "|", model.failure ?? "no failure", "| on the server:", model.snapshot?.transcripts.map(\.title) ?? [])
            NSApp.terminate(nil)
        }

        /// Goes through the pages in the real menu window and draws what is visible in it.
        private static func walk(_ model: AppModel, _ idle: Snapshot, to folder: URL) async {
            let flyout = Flyout(Panel(model: model))
            let screen = NSScreen.screens[0].frame
            let steps: [(String, () async -> Void)] = [
                ("1-lost", { model.show(nil, .lost) }),
                ("2-idle", { model.show(idle, .connected) }),
                ("3-room", { model.page = .room; await model.room.test() }),
                ("4-recording", { _ = model.room.start(); model.page = .menu }),
                ("5-reopened", { flyout.close(); try? await Task.sleep(for: .seconds(1)); flyout.open(at: NSPoint(x: screen.midX, y: screen.maxY - 10)) }),
                ("6-discard", { model.page = .discard }),
                ("7-back", { model.page = .menu }),
                ("8-changed-while-closed", { flyout.close(); model.page = .discard; try? await Task.sleep(for: .milliseconds(300)); model.page = .menu; flyout.open(at: NSPoint(x: screen.midX, y: screen.maxY - 10)) }),
            ]
            flyout.open(at: NSPoint(x: screen.midX, y: screen.maxY - 10))
            for (name, prepare) in steps {
                await prepare()
                try? await Task.sleep(for: .milliseconds(700))
                guard let view = flyout.contentView, let image = view.bitmapImageRepForCachingDisplay(in: view.bounds) else { continue }
                view.cacheDisplay(in: view.bounds, to: image)
                try? image.representation(using: .png, properties: [:])?.write(to: folder.appendingPathComponent(name + ".png"))
                print(name, "| window:", view.bounds.size, "| content:", view.subviews.map(\.frame))
            }
            // The page also has to fit after a click, which lays the window out differently.
            func click(_ x: CGFloat, _ y: CGFloat) async {
                for type in [NSEvent.EventType.leftMouseDown, .leftMouseUp] {
                    let event = NSEvent.mouseEvent(with: type, location: NSPoint(x: x, y: y), modifierFlags: [], timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: flyout.windowNumber, context: nil, eventNumber: 0, clickCount: 1, pressure: 1)!
                    NSApp.postEvent(event, atStart: false)
                    try? await Task.sleep(for: .milliseconds(80))
                }
                try? await Task.sleep(for: .milliseconds(500))
            }
            func look(_ step: String, _ done: Bool) {
                guard let view = flyout.contentView, let content = view.subviews.first else { return }
                let shown = content.layer?.presentation()?.frame ?? content.frame
                print(done && content.frame == view.bounds && shown == view.bounds ? "ok" : "WRONG", step, view.bounds.size, content.frame, shown)
                if let image = view.bitmapImageRepForCachingDisplay(in: view.bounds) {
                    view.cacheDisplay(in: view.bounds, to: image)
                    try? image.representation(using: .png, properties: [:])?.write(to: folder.appendingPathComponent("click-\(step).png"))
                }
            }
            model.closePanel = { flyout.close() }
            flyout.onClose = { model.panel(open: false) }
            for (number, screen) in NSScreen.screens.map(\.frame).enumerated() {
                model.discardRoom()
                flyout.close()
                flyout.open(at: NSPoint(x: screen.midX, y: screen.maxY - 10))
                try? await Task.sleep(for: .milliseconds(300))
                await click(100, flyout.frame.height - 84) // Record in the room…
                try? await Task.sleep(for: .milliseconds(500))
                look("\(number)-room", model.page == .room)
                await click(265, 33) // Start recording
                print(model.room.phase == .announcing && !flyout.isVisible ? "ok" : "WRONG", "\(number)-announcing")
                model.skipAnnouncement()
                flyout.open(at: NSPoint(x: screen.midX, y: screen.maxY - 10))
                try? await Task.sleep(for: .milliseconds(500))
                look("\(number)-recording", model.room.isRecording && model.page == .menu)
                if number == 0 {
                    // Another microphone in the middle: the recording goes on.
                    let before = model.room.seconds, id = model.room.recording?.id
                    model.room.microphoneID = "another"
                    try? await Task.sleep(for: .seconds(1))
                    look("other-microphone", model.room.recording?.id == id && model.room.seconds - before > 0.7 && model.room.problem == nil)
                    model.room.microphoneID = nil
                }
                await click(100, flyout.frame.height - 205) // Delete this recording…
                look("\(number)-discard", model.page == .discard)
                await click(265, 33) // Delete
                look("\(number)-deleted", !model.room.isRecording && model.page == .menu)
            }
            flyout.close()
            model.discardRoom()
            await guest(model, to: folder)
            NSApp.terminate(nil)
        }

        /// Clicks through the guest on the screen.
        private static func guest(_ model: AppModel, to folder: URL) async {
            for key in ["guestPlace", "smallGuest"] { UserDefaults.standard.removeObject(forKey: key) }
            model.isSmall = false
            let room = model.room, window = GuestWindow(model)
            let following = Task { while !Task.isCancelled { window.follow(); try? await Task.sleep(for: .milliseconds(30)) } }
            defer { following.cancel() }
            func look(_ step: String, _ done: Bool, _ size: Guest.Size?) {
                let screen = NSScreen.screens.first { $0.visibleFrame.contains(window.frame) }
                let right = done && window.shown == size && window.isVisible == (size != nil) && (size == nil || screen != nil)
                print(right ? "ok" : "WRONG", "guest", step, "|", room.phase, window.frame, "key:", window.isKeyWindow)
                guard size != nil, let view = window.contentView, let image = view.bitmapImageRepForCachingDisplay(in: view.bounds) else { return }
                view.cacheDisplay(in: view.bounds, to: image)
                try? image.representation(using: .png, properties: [:])?.write(to: folder.appendingPathComponent("guest-\(step).png"))
            }
            func click(_ x: CGFloat, _ y: CGFloat) async {
                for type in [NSEvent.EventType.leftMouseDown, .leftMouseUp] {
                    let event = NSEvent.mouseEvent(with: type, location: NSPoint(x: x, y: y), modifierFlags: [], timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber, context: nil, eventNumber: 0, clickCount: 1, pressure: 1)!
                    NSApp.postEvent(event, atStart: false)
                    try? await Task.sleep(for: .milliseconds(80))
                }
                try? await Task.sleep(for: .milliseconds(400))
            }
            func begin() async {
                await room.test()
                model.announce()
                try? await Task.sleep(for: .milliseconds(500))
            }
            model.preview(.silent)
            await begin()
            look("card", room.phase == .announcing, .card)
            model.preview(.silent, problem: "“MacBook Pro Speakers” is muted or very quiet, so the room may not hear the announcement.")
            try? await Task.sleep(for: .milliseconds(300))
            look("card-problem", window.frame.height > 470, .card)
            await click(280, 92) // Do not record
            look("declined", room.phase == .off && model.pending.isEmpty, nil)
            await begin()
            await click(410, 92) // Start now
            look("tile", room.phase == .recording && !window.isKeyWindow, .tile)
            let corner = NSPoint(x: window.frame.maxX, y: window.frame.minY)
            await click(60, 67) // Pause
            look("paused", room.phase == .paused, .tile)
            let still = room.seconds
            await click(140, 26) // Announce again, while it is paused
            look("again", room.phase == .paused && room.announcement != nil, .card)
            await click(350, 92) // Close
            look("closed", room.phase == .paused && room.seconds == still, .tile)
            await click(60, 67) // Continue
            look("continued", room.phase == .recording && room.seconds > still, .tile)
            await click(252, 67) // smaller
            look("small", room.phase == .recording && window.frame.maxX == corner.x && window.frame.minY == corner.y, .label)
            await click(60, 20)
            look("large", window.frame.maxX == corner.x && window.frame.minY == corner.y, .tile)
            // Somewhere else, it stays there and grows into the screen.
            let area = NSScreen.screens[0].visibleFrame, start = window.frame.origin
            window.drag(true, to: NSPoint(x: start.x + 100, y: start.y + 200))
            window.drag(true, to: NSPoint(x: area.minX + 140, y: area.maxY - window.frame.height + 170))
            window.drag(false, to: .zero)
            let top = NSPoint(x: window.frame.minX, y: window.frame.maxY)
            model.isSmall = true
            try? await Task.sleep(for: .milliseconds(300))
            look("moved", window.frame.minX == top.x && window.frame.maxY == top.y, .label)
            model.isSmall = false
            // Spoken: the sound of the file, without volume.
            if let path = value("QG_VOICE"), let sound = try? Data(contentsOf: URL(fileURLWithPath: path)) {
                model.preview(Announcement(text: "Spoken", sound: sound))
                model.announce()
                try? await Task.sleep(for: .milliseconds(600))
                let before = room.seconds, length = room.announcement ?? 0
                look("spoken", length > 7 && length < 12, .tile)
                model.preview(model.announcement, problem: "“MacBook Pro Speakers” is muted or very quiet, so the room may not hear the announcement.")
                try? await Task.sleep(for: .milliseconds(300))
                look("problem", window.frame.height > 270, .tile)
                try? await Task.sleep(for: .seconds(length - 0.8))
                let held = room.seconds == before
                try? await Task.sleep(for: .seconds(1.5))
                look("afterwards", held && room.announcement == nil && room.seconds > before, .tile)
            }
            await click(170, 67) // Stop
            look("stopped", room.phase == .off && model.pending.count == 1, nil)
        }

        private static func draw(_ model: AppModel, to folder: URL) async {
            let now = Date()
            let time = { ISO8601DateFormatter().string(from: now.addingTimeInterval($0 * 60)) }
            func snapshot(_ meetings: String, unlinked: String = "") -> Snapshot {
                let decoder = JSONDecoder()
                decoder.dateDecodingStrategy = .iso8601
                let read = { (text: String) in Data(text.utf8) }
                return try! Snapshot(
                    meetings: decoder.decode(Meetings.self, from: read(#"{"enabled":true,"meetings":[\#(meetings)],"unlinked":[\#(unlinked)],"skipped":[]}"#)),
                    calendar: decoder.decode(CalendarState.self, from: read(#"{"available":true,"connected":true,"error":"","settings":{"category":"Red","language":"auto","modelSize":"","device":"cpu","paused":false}}"#)),
                    transcripts: decoder.decode([Transcript].self, from: read("""
                    [{"id":"6b3374380000000000000001","status":2,"fileName":"1_WHSHPR_Website relaunch weekly.mp3","needsNames":false,"overview":"x","openTasks":3},
                     {"id":"6b3374370000000000000002","status":2,"fileName":"1_WHSHPR_Supplier call about the new packaging.mp3","needsNames":true,"overview":"","openTasks":0},
                     {"id":"6b3374360000000000000003","status":1,"progress":0.42,"fileName":"1_WHSHPR_Onboarding.mp3","needsNames":false,"overview":"","openTasks":0}]
                    """))
                )
            }
            let next = #"{"id":"n","title":"Budget review Q1","phase":"scheduled","joinAt":"\#(time(1))"}"#
            let idle = snapshot(next)
            let busy = snapshot(
                #"{"id":"a","title":"Supplier call: packaging","phase":"recording","notice":"not_announced"},{"id":"b","title":"Customer demo","phase":"waiting"},"# + next,
                unlinked: #"{"id":"u","title":"Interview: Dana Keller","start":"\#(time(2))"}"#
            )
            let pending = [Recording(title: "Workshop day 1"), Recording(title: "Workshop day 2")]
            if value("QG_FLYOUT") != nil {
                await walk(model, idle, to: folder)
                return
            }
            let shots: [(String, () async -> Void)] = [
                ("idle", { model.show(idle, .connected) }),
                ("busy", { model.show(busy, .connected) }),
                ("lost", { model.show(nil, .lost, pending: pending, uploads: [pending[0].id: .init(error: "x"), pending[1].id: .init(progress: 0.4)]) }),
                ("address", { model.show(nil, .lost, page: .address) }),
                ("remote", { model.preview(address: "http://server:3000"); model.show(nil, .lost, page: .address) }),
                ("stop", { model.show(busy, .connected, page: .stop(busy.live[0])) }),
                ("room", { model.show(idle, .connected, page: .room); await model.room.test() }),
                ("recording", { _ = model.room.start(); model.show(idle, .connected); try? await Task.sleep(for: .seconds(2)) }),
                ("discard", { model.page = .discard }),
            ]
            for (name, prepare) in shots {
                await prepare()
                for (mode, look) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
                    let view = NSHostingView(rootView: Panel(model: model).background(Color(nsColor: .windowBackgroundColor)))
                    let window = NSWindow(contentRect: NSRect(x: -5000, y: -5000, width: 340, height: 100), styleMask: .borderless, backing: .buffered, defer: false)
                    window.isReleasedWhenClosed = false
                    window.appearance = NSAppearance(named: look)
                    window.contentView = view
                    window.setContentSize(view.fittingSize)
                    window.orderBack(nil)
                    try? await Task.sleep(for: .milliseconds(300))
                    guard let image = view.bitmapImageRepForCachingDisplay(in: view.bounds) else { continue }
                    view.cacheDisplay(in: view.bounds, to: image)
                    try? image.representation(using: .png, properties: [:])?.write(to: folder.appendingPathComponent("\(name)-\(mode).png"))
                    window.close()
                }
            }
            model.discardRoom()
            NSApp.terminate(nil)
        }
    }
#endif
