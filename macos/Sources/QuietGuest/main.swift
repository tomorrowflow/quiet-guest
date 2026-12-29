import AppKit
import QuietGuestCore
import SwiftUI

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate, NSPopoverDelegate {
    private var model: AppModel!
    private var notifier: Notifier?
    private let popover = NSPopover()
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
        model.closePanel = { [weak self] in self?.popover.performClose(nil) }

        let content = NSHostingController(rootView: Panel(model: model))
        content.sizingOptions = .preferredContentSize
        popover.contentViewController = content
        popover.behavior = .transient
        popover.delegate = self
        item.button?.image = markImage
        item.button?.imagePosition = .imageLeading
        item.button?.target = self
        item.button?.action = #selector(toggle)
        model.begin()
        follow()
        #if DEBUG
            if ProcessInfo.processInfo.environment["QG_OPEN"] != nil { check() }
        #endif
    }

    @objc private func toggle() {
        if popover.isShown {
            popover.performClose(nil)
        } else if let button = item.button {
            model.panel(open: true)
            NSApp.activate()
            popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
            popover.contentViewController?.view.window?.makeKey()
        }
    }

    #if DEBUG
        /// Opens the menu, records in it and says what can be seen.
        private func check() {
            Task {
                let say = { [self] (step: String) in
                    print(step, "| open:", popover.isShown, "| size:", popover.contentSize, "| item:", item.button?.title ?? "", "|", item.button?.accessibilityLabel() ?? "")
                }
                try? await Task.sleep(for: .seconds(2))
                say("start")
                toggle()
                try? await Task.sleep(for: .seconds(1))
                say("menu")
                model.openRoom()
                try? await Task.sleep(for: .seconds(1))
                say("room")
                model.room.start()
                model.page = .menu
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

    func popoverDidClose(_: Notification) { model.panel(open: false) }

    /// Draws the menu bar item again whenever something in it changes.
    private func follow() {
        withObservationTracking(update) {
            Task { @MainActor in self.follow() }
        }
    }

    private func update() {
        let room = model.room
        let text: String, spoken: String, color: NSColor
        if room.isRecording {
            (text, color) = (" ● " + clock(room.seconds), room.phase == .paused || room.problem != nil ? .hex(0xD98A1C) : .hex(0xE0452A))
            spoken = room.phase == .paused ? "recording paused" : "recording in the room"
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

    func applicationWillTerminate(_: Notification) { model?.room.stop() }
}

let app = NSApplication.shared
let delegate = MainActor.assumeIsolated { AppDelegate() }
app.delegate = delegate
app.setActivationPolicy(.accessory)
app.run()
