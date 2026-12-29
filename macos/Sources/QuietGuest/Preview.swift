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
                    // Records once, sends it and quits.
                    model.begin()
                    await model.room.test()
                    model.room.title = "Test: in the room"
                    model.room.start()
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
            print("not sent:", model.pending.map(\.title), model.uploads.values.compactMap(\.error))
            NSApp.terminate(nil)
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
            let shots: [(String, () async -> Void)] = [
                ("idle", { model.show(idle, .connected) }),
                ("busy", { model.show(busy, .connected) }),
                ("lost", { model.show(nil, .lost, pending: pending, uploads: [pending[0].id: .init(error: "x"), pending[1].id: .init(progress: 0.4)]) }),
                ("address", { model.show(nil, .lost, page: .address) }),
                ("stop", { model.show(busy, .connected, page: .stop(busy.live[0])) }),
                ("room", { model.show(idle, .connected, page: .room); await model.room.test() }),
                ("recording", { model.room.start(); model.show(idle, .connected); try? await Task.sleep(for: .seconds(2)) }),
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
