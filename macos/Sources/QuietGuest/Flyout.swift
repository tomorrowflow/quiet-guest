import AppKit
import SwiftUI

/// The menu under the menu bar item. A popover would be attached to the item, but there is
/// one item for the menu bars of all screens, and macOS moves it between them: the popover
/// then opens on another screen, or travels. This one stays where it was opened. Its upper
/// edge does not move when the content changes.
@MainActor
final class Flyout: NSPanel {
    var onClose: () -> Void = {}
    /// The click that closes the menu can also be one on the menu bar item, which must not
    /// open it again.
    private(set) var closed = Date.distantPast
    private var top = NSPoint.zero // the middle of the upper edge
    private var area = NSRect.zero
    private var size = CGSize.zero // of the content
    private var clicks: Any?

    init(_ panel: Panel) {
        super.init(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: true)
        level = .popUpMenu
        collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .ignoresCycle]
        animationBehavior = .none
        isReleasedWhenClosed = false
        isOpaque = false
        backgroundColor = .clear
        hasShadow = true
        setAccessibilityLabel("Quiet Guest")

        let background = NSVisualEffectView()
        background.material = .popover
        background.state = .active
        background.maskImage = Self.corners(12)
        contentView = background
        // The content fills the window from the top and only reports the size it needs. With a
        // position of its own it kept the old one when a click changed the page.
        let content = NSHostingView(rootView: panel.fixedSize()
            .onGeometryChange(for: CGSize.self) { $0.size } action: { [weak self] in
                self?.size = $0
                self?.fit()
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top))
        content.sizingOptions = []
        content.safeAreaRegions = []
        content.frame = background.bounds
        content.autoresizingMask = [.width, .height]
        background.addSubview(content)
    }

    override var canBecomeKey: Bool { true }

    /// Opens under `point`, which is in the menu bar of the screen that was clicked.
    func open(at point: NSPoint) {
        guard let screen = NSScreen.screens.first(where: { NSMouseInRect(point, $0.frame, false) }) ?? .main else { return }
        area = screen.visibleFrame.insetBy(dx: 8, dy: 0)
        // The visible frame includes the menu bar if that hides itself.
        let bar = max(NSStatusBar.system.thickness, screen.safeAreaInsets.top)
        top = NSPoint(x: point.x, y: min(area.maxY, screen.frame.maxY - bar) - 5)
        contentView?.layoutSubtreeIfNeeded()
        fit()
        makeKeyAndOrderFront(nil)
        clicks = NSEvent.addGlobalMonitorForEvents(matching: [.leftMouseDown, .rightMouseDown, .otherMouseDown]) { [weak self] _ in
            MainActor.assumeIsolated { self?.close() }
        }
    }

    private func fit() {
        let x = max(area.minX, min(top.x - size.width / 2, area.maxX - size.width))
        setFrame(NSRect(x: x.rounded(), y: top.y - size.height, width: size.width, height: size.height), display: isVisible)
        invalidateShadow()
    }

    override func resignKey() {
        super.resignKey()
        close()
    }

    override func cancelOperation(_: Any?) { close() } // Escape

    override func close() {
        guard isVisible else { return }
        if let clicks { NSEvent.removeMonitor(clicks) }
        clicks = nil
        closed = Date()
        orderOut(nil)
        onClose()
    }

    private static func corners(_ radius: CGFloat) -> NSImage {
        let side = radius * 2 + 1
        let image = NSImage(size: NSSize(width: side, height: side), flipped: false) { rect in
            NSColor.black.setFill()
            NSBezierPath(roundedRect: rect, xRadius: radius, yRadius: radius).fill()
            return true
        }
        image.capInsets = NSEdgeInsets(top: radius, left: radius, bottom: radius, right: radius)
        image.resizingMode = .stretch
        return image
    }
}
