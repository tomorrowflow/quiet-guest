import AppKit
import QuietGuestCore
import SwiftUI

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    private var model: AppModel!
    private var notifier: Notifier?
    private var flyout: Flyout!
    private var guest: GuestWindow!
    private let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    private var shown = ""

    func applicationDidFinishLaunching(_: Notification) {
        do {
            var support = URL.applicationSupportDirectory.appendingPathComponent("Quiet Guest/Recordings")
            #if DEBUG
                if let folder = ProcessInfo.processInfo.environment["QG_FOLDER"] { support = URL(fileURLWithPath: folder) }
            #endif
            model = try AppModel(store: RecordingStore(folder: support))
        } catch {
            NSAlert(error: error).runModal()
            NSApp.terminate(nil)
            return
        }
        #if DEBUG
            if Preview.run(model) { return }
        #endif
        if ProcessInfo.processInfo.environment["QG_SOUND"] == nil {
            let notifier = Notifier { [weak self] in self?.model.open($0) }
            self.notifier = notifier
            model.notify = { notifier.show($0) }
        }
        model.closePanel = { [weak self] in self?.flyout.close() }

        guest = GuestWindow(model)
        flyout = Flyout(Panel(model: model))
        flyout.onClose = { [weak self] in
            self?.item.button?.highlight(false)
            self?.model.panel(open: false)
        }
        item.button?.image = markImage
        item.button?.imagePosition = .imageLeading
        item.button?.target = self
        item.button?.action = #selector(toggle)
        item.button?.sendAction(on: .leftMouseDown)
        model.begin()
        follow()
        #if DEBUG
            if ProcessInfo.processInfo.environment["QG_OPEN"] != nil { check() }
        #endif
    }

    @objc private func toggle() {
        if flyout.isVisible {
            flyout.close()
        } else if Date().timeIntervalSince(flyout.closed) > 0.3 {
            open(at: place)
        }
    }

    private func open(at point: NSPoint) {
        model.panel(open: true)
        flyout.open(at: point)
        // The button forgets this when the mouse is released.
        DispatchQueue.main.async { [self] in item.button?.highlight(flyout.isVisible) }
    }

    /// Where the item was clicked. Its own window can be on another screen than the mouse,
    /// see Flyout. VoiceOver presses it without a mouse.
    private var place: NSPoint {
        let frame = item.button?.window?.frame ?? .zero
        let mouse = NSEvent.mouseLocation
        guard NSApp.currentEvent?.type == .leftMouseDown, !frame.contains(mouse) else { return NSPoint(x: frame.midX, y: frame.midY) }
        return mouse
    }

    #if DEBUG
        /// Opens the menu, records in it and says what can be seen.
        private func check() {
            Task {
                let say = { [self] (step: String) in
                    print(step, "| open:", flyout.isVisible, "| key:", flyout.isKeyWindow, "| frame:", flyout.frame, "| item:", item.button?.title ?? "", "|", item.button?.accessibilityLabel() ?? "")
                }
                try? await Task.sleep(for: .seconds(2))
                say("start")
                for screen in NSScreen.screens {
                    for part in [0.5, 0.99] {
                        // As if the item was clicked there. The upper edge may not move.
                        open(at: NSPoint(x: screen.frame.minX + screen.frame.width * part, y: screen.frame.maxY - 10))
                        var frames: [NSRect] = []
                        for step in 0 ..< 40 {
                            if step == 20 { model.page = .address }
                            if frames.last != flyout.frame { frames.append(flyout.frame) }
                            try? await Task.sleep(for: .milliseconds(10))
                        }
                        let inside = frames.allSatisfy { screen.visibleFrame.contains($0) }
                        print(screen.localizedName, part, "| inside:", inside, "| one upper edge:", Set(frames.map(\.maxY)).count == 1, "|", frames)
                        model.page = .menu
                        flyout.close()
                    }
                }
                open(at: place)
                try? await Task.sleep(for: .seconds(1))
                say("menu")
                model.openRoom()
                try? await Task.sleep(for: .seconds(1))
                say("room")
                model.announce()
                model.skipAnnouncement()
                open(at: place)
                try? await Task.sleep(for: .seconds(2))
                say("recording")
                model.panel(open: false)
                try? await Task.sleep(for: .seconds(1))
                say("menu closed")
                model.discardRoom()
                try? await Task.sleep(for: .seconds(1))
                say("deleted")
                NSApp.terminate(nil)
            }
        }
    #endif

    /// Draws the menu bar item again whenever something in it changes.
    private func follow() {
        withObservationTracking(update) {
            Task { @MainActor in self.follow() }
        }
    }

    private func update() {
        let room = model.room
        guest.follow()
        let text: String, spoken: String, color: NSColor
        if room.isRecording {
            (text, color) = (" ● " + clock(room.seconds), room.phase == .paused || room.problem != nil ? .hex(0xD98A1C) : .hex(0xE0452A))
            spoken = room.phase == .paused ? "recording paused" : "recording in the room"
        } else if room.phase == .announcing {
            (text, color, spoken) = (" ●", .hex(0xD98A1C), "announcing the recording")
        } else if model.needsAttention {
            (text, color, spoken) = (" ●", .hex(0xD98A1C), "needs attention")
        } else if model.snapshot?.live.contains(where: { $0.phase == "recording" }) == true {
            (text, color, spoken) = (" ●", .hex(0xE0452A), "recording a meeting")
        } else {
            (text, color, spoken) = ("", .clear, "")
        }
        guard shown != text + spoken + color.description else { return }
        shown = text + spoken + color.description
        let title = NSMutableAttributedString(string: text, attributes: [.font: NSFont.monospacedDigitSystemFont(ofSize: 13, weight: .regular)])
        if text.count > 1 { title.addAttribute(.foregroundColor, value: color, range: NSRange(location: 1, length: 1)) }
        item.button?.attributedTitle = title
        item.button?.setAccessibilityLabel(spoken.isEmpty ? "Quiet Guest" : "Quiet Guest, \(spoken)")
    }

    func applicationShouldTerminate(_: NSApplication) -> NSApplication.TerminateReply {
        guard model?.room.isRecording == true else { return .terminateNow }
        // Shutting down must not wait for an answer. The recording is sent next time.
        let reason = NSAppleEventManager.shared().currentAppleEvent?.attributeDescriptor(forKeyword: kAEQuitReason)
        guard reason == nil else { return .terminateNow }
        let alert = NSAlert()
        alert.messageText = "Stop recording and quit?"
        alert.informativeText = "What was recorded so far is kept, and sent when you open Quiet Guest again."
        alert.addButton(withTitle: "Keep recording")
        alert.addButton(withTitle: "Stop and quit")
        NSApp.activate()
        return alert.runModal() == .alertSecondButtonReturn ? .terminateNow : .terminateCancel
    }

    func applicationWillTerminate(_: Notification) { _ = model?.room.stop() }
}

let app = NSApplication.shared
let delegate = MainActor.assumeIsolated { AppDelegate() }
app.delegate = delegate
app.setActivationPolicy(.accessory)
app.run()
