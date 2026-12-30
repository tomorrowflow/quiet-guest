import AppKit
import QuietGuestCore
import SwiftUI

/// The guest on the screen, so that everybody in the room can see that it is there. It looks
/// like the one in online meetings: light, whatever the rest of the Mac looks like.
struct Guest: View {
    enum Size { case card, tile, label }

    static func size(_ model: AppModel) -> Size? {
        let room = model.room
        guard room.isPresent else { return nil }
        // An announcement that nobody says has to be read.
        if room.phase == .announcing || room.announcement != nil && model.announcement.sound == nil { return .card }
        return model.isSmall ? .label : .tile
    }

    let model: AppModel
    var drag: (_ goesOn: Bool) -> Void = { _ in }

    var body: some View {
        Group {
            switch Self.size(model) {
            case .card: Card(model: model, room: model.room)
            case .tile: Tile(model: model, room: model.room, drag: drag)
            case .label: SmallLabel(model: model, room: model.room, drag: drag)
            case nil: EmptyView()
            }
        }
        .buttonStyle(GuestButton())
        .foregroundStyle(Color.ink)
        .environment(\.colorScheme, .light)
    }
}

private extension Color {
    static let ink = Color(nsColor: .hex(0x14181F))
    static let grey = Color(nsColor: .hex(0x48515F))
    static let picture = Color(nsColor: .hex(0xDDE0E5)) // as in the picture for meetings
    static let guest = Color(nsColor: .hex(0xB3301A))
    static let amber = Color(nsColor: .hex(0x8A5200))
}

/// The round table with its four seats.
private struct Mark: View {
    let size: CGFloat
    var seat = Color.guest

    var body: some View {
        Canvas { context, space in
            let unit = space.width / 100
            let box = { (x: Double, y: Double, width: Double, height: Double) in
                Path(roundedRect: CGRect(x: x * unit, y: y * unit, width: width * unit, height: height * unit), cornerRadius: 6.2 * unit, style: .circular)
            }
            context.fill(Path(ellipseIn: CGRect(x: 23.5 * unit, y: 23.5 * unit, width: 53 * unit, height: 53 * unit)), with: .color(.ink))
            for path in [box(33.5, 0, 33, 15.5), box(0, 33.5, 15.5, 33), box(33.5, 84.5, 33, 15.5)] { context.fill(path, with: .color(.ink)) }
            context.fill(box(84.5, 33.5, 15.5, 33), with: .color(seat))
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }
}

private struct GuestButton: ButtonStyle {
    @Environment(\.isEnabled) private var enabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: 13, weight: .semibold))
            .lineLimit(1)
            .padding(.horizontal, 10)
            .frame(maxWidth: .infinity, minHeight: 34)
            .background(RoundedRectangle(cornerRadius: 8).fill(configuration.isPressed ? Color(nsColor: .hex(0xE6EAEF)) : .white))
            .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(Color(nsColor: .hex(0x8B95A3))))
            .contentShape(Rectangle())
            .opacity(enabled ? 1 : 0.45)
    }
}

private struct Card: View {
    let model: AppModel
    let room: Room

    var body: some View {
        let first = room.phase == .announcing
        VStack(spacing: 24) {
            Mark(size: 150)
            Text(model.announcement.text)
                .font(.system(size: 26, weight: .semibold))
                .lineSpacing(5)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            if let problem = model.speakerProblem ?? room.problem {
                Text(problem)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Color.amber)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: 10) {
                if first {
                    Button("Do not record", action: model.discardRoom).keyboardShortcut(.cancelAction)
                    Button("Start now", action: model.skipAnnouncement)
                } else {
                    Button("Close", action: model.skipAnnouncement).keyboardShortcut(.cancelAction)
                }
            }
            .fixedSize()
            Text("Recording \(first ? "starts" : "goes on") in \(Int((room.announcement ?? 0).rounded(.up))) s")
                .font(.system(size: 16, weight: .medium))
                .monospacedDigit()
                .foregroundStyle(Color.grey)
        }
        .padding(EdgeInsets(top: 42, leading: 54, bottom: 34, trailing: 54))
        .frame(width: 700)
        .background(Color.picture)
        .clipShape(RoundedRectangle(cornerRadius: 24))
    }
}

private struct GuestState {
    let word: String
    let color: Color
    let seat: Color

    @MainActor init(_ room: Room) {
        let grey = Color(nsColor: .hex(0x8B95A3))
        if room.announcement != nil {
            (word, color, seat) = ("Announcing", .amber, grey)
        } else if room.phase == .paused {
            (word, color, seat) = ("Paused", .grey, grey)
        } else {
            (word, color, seat) = ("Recording", .guest, .guest)
        }
    }
}

private struct Tile: View {
    let model: AppModel
    let room: Room
    let drag: (Bool) -> Void

    var body: some View {
        let state = GuestState(room)
        VStack(spacing: 0) {
            VStack(spacing: 14) {
                Mark(size: 84, seat: state.seat)
                HStack(spacing: 8) {
                    Circle().fill(state.color).frame(width: 14, height: 14)
                    Text(state.word).fontWeight(.bold)
                    Text(clock(room.seconds)).monospacedDigit()
                }
                .font(.system(size: 21))
                .accessibilityElement(children: .combine)
            }
            .padding(.vertical, 18)
            .frame(maxWidth: .infinity)
            .background(Color.picture)
            .contentShape(Rectangle())
            .gesture(DragGesture(minimumDistance: 2).onChanged { _ in drag(true) }.onEnded { _ in drag(false) })

            VStack(spacing: 7) {
                if let problem = room.problem ?? (room.announcement == nil ? nil : model.speakerProblem) {
                    Text(problem)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Color.amber)
                        .fixedSize(horizontal: false, vertical: true)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                HStack(spacing: 7) {
                    Button(room.phase == .paused ? "Continue" : "Pause", action: room.togglePause)
                    Button("Stop", action: model.finishRoom).help("Stop and transcribe")
                    Button { model.isSmall = true } label: { Image(systemName: "minus") }
                        .frame(width: 38)
                        .help("Make it smaller")
                        .accessibilityLabel("Make it smaller")
                }
                if room.announcement == nil {
                    Button("Announce again", action: model.announce)
                } else {
                    Button("Skip the announcement", action: model.skipAnnouncement)
                }
            }
            .padding(9)
        }
        .frame(width: 280)
        .background(Color.white)
        .clipShape(RoundedRectangle(cornerRadius: 16))
    }
}

private struct SmallLabel: View {
    let model: AppModel
    let room: Room
    let drag: (Bool) -> Void

    var body: some View {
        let state = GuestState(room)
        HStack(spacing: 9) {
            Mark(size: 24, seat: state.seat)
            Text(state.word).fontWeight(.bold)
            Text(clock(room.seconds)).monospacedDigit()
            if room.problem != nil {
                Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(Color.amber).accessibilityLabel(room.problem ?? "")
            }
        }
        .font(.system(size: 15))
        .padding(.leading, 13)
        .padding(.trailing, 17)
        .frame(height: 42)
        .background(Capsule().fill(Color.white))
        .contentShape(Capsule())
        .onTapGesture { model.isSmall = false }
        .gesture(DragGesture(minimumDistance: 2).onChanged { _ in drag(true) }.onEnded { _ in drag(false) })
        .help("Make it larger")
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityAction { model.isSmall = false }
    }
}

/// Stays above all windows, also those that fill the screen, and does not take the keyboard
/// away from the app that is used meanwhile.
@MainActor
final class GuestWindow: NSPanel {
    private final class Content: NSHostingView<AnyView> {
        override func acceptsFirstMouse(for _: NSEvent?) -> Bool { true }
    }

    private static let margin: CGFloat = 24
    private let model: AppModel
    private(set) var shown: Guest.Size?
    private var content: Content!
    /// Darkens the screen behind the card.
    private let shade = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: true)

    init(_ model: AppModel) {
        self.model = model
        super.init(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: true)
        for window in [shade, self] {
            window.level = .statusBar
            window.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary, .ignoresCycle]
            window.animationBehavior = .none
            window.isReleasedWhenClosed = false
            window.isOpaque = false
            window.backgroundColor = .clear
            window.hidesOnDeactivate = false
        }
        shade.backgroundColor = NSColor.hex(0x14181F).withAlphaComponent(0.45)
        shade.ignoresMouseEvents = true
        hasShadow = true
        setAccessibilityLabel("Quiet Guest")
        content = Content(rootView: AnyView(Guest(model: model) { [weak self] in self?.drag($0, to: NSEvent.mouseLocation) }
        .fixedSize()
        .onGeometryChange(for: CGSize.self) { $0.size } action: { [weak self] in self?.fit($0) }
        .frame(maxWidth: .infinity, maxHeight: .infinity)))
        content.sizingOptions = []
        content.safeAreaRegions = []
        contentView = content
        NotificationCenter.default.addObserver(self, selector: #selector(moved), name: NSWindow.didMoveNotification, object: self)
        NotificationCenter.default.addObserver(self, selector: #selector(screensChanged), name: NSApplication.didChangeScreenParametersNotification, object: nil)
    }

    /// Only the card, so that Escape works while it asks.
    override var canBecomeKey: Bool { shown == .card }

    /// Called whenever something in the model changes.
    func follow() {
        let size = Guest.size(model)
        guard size != shown else { return }
        shown = size
        if size != nil {
            // The content fills the window, so it cannot tell how large the window has to be.
            fit(NSHostingView(rootView: Guest(model: model).fixedSize()).fittingSize)
        }
        switch size {
        case .card:
            shade.setFrame(place.frame, display: true)
            shade.orderFrontRegardless()
            orderFrontRegardless()
            makeKey()
        case nil:
            shade.orderOut(nil)
            orderOut(nil)
        default:
            shade.orderOut(nil)
            // Gives the keyboard back.
            if isKeyWindow { orderOut(nil) }
            orderFrontRegardless()
        }
    }

    /// Where the user left it, otherwise the screen that is being used.
    private var saved: NSRect? {
        guard let text = UserDefaults.standard.string(forKey: "guestPlace") else { return nil }
        let frame = NSRectFromString(text)
        return NSScreen.screens.contains { $0.visibleFrame.intersects(frame) } ? frame : nil
    }

    private var place: NSScreen {
        let point = shown == .card ? NSEvent.mouseLocation : saved.map { NSPoint(x: $0.midX, y: $0.midY) } ?? NSEvent.mouseLocation
        return NSScreen.screens.first { NSMouseInRect(point, $0.frame, false) } ?? .main ?? NSScreen.screens[0]
    }

    private var grip: NSSize? // from the mouse to the corner of the window

    func drag(_ goesOn: Bool, to mouse: NSPoint) {
        guard goesOn else { return grip = nil }
        let grip = grip ?? NSSize(width: frame.minX - mouse.x, height: frame.minY - mouse.y)
        self.grip = grip
        setFrameOrigin(NSPoint(x: mouse.x + grip.width, y: mouse.y + grip.height))
    }

    private var fitting = false

    private func fit(_ size: CGSize) {
        guard let shown, size.width > 0 else { return }
        let area = place.visibleFrame
        var origin = NSPoint(x: area.midX - size.width / 2, y: area.midY - size.height / 2)
        if shown != .card {
            let old = saved ?? NSRect(x: area.maxX - Self.margin, y: area.minY + Self.margin, width: 0, height: 0)
            // It grows and shrinks from the corner of the screen it is next to.
            origin.x = old.midX > area.midX ? old.maxX - size.width : old.minX
            origin.y = old.midY > area.midY ? old.maxY - size.height : old.minY
            origin.x = max(area.minX, min(origin.x, area.maxX - size.width))
            origin.y = max(area.minY, min(origin.y, area.maxY - size.height))
        }
        fitting = true
        setFrame(NSRect(origin: origin, size: size), display: true)
        fitting = false
        invalidateShadow()
    }

    @objc private func moved() {
        guard !fitting, isVisible, shown != .card else { return }
        UserDefaults.standard.set(NSStringFromRect(frame), forKey: "guestPlace")
    }

    @objc private func screensChanged() {
        if shown != nil { fit(frame.size) }
        if shown == .card { shade.setFrame(place.frame, display: true) }
    }
}
