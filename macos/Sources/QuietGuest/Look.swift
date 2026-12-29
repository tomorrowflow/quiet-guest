import AppKit
import SwiftUI

extension Color {
    static let live = pair(0xB3301A, 0xFF8B73)
    static let warn = pair(0x8A5200, 0xF0B45C)

    private static func pair(_ light: Int, _ dark: Int) -> Color {
        Color(nsColor: NSColor(name: nil) { $0.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? .hex(dark) : .hex(light) })
    }
}

extension NSColor {
    static func hex(_ value: Int) -> NSColor {
        NSColor(srgbRed: CGFloat(value >> 16 & 255) / 255, green: CGFloat(value >> 8 & 255) / 255, blue: CGFloat(value & 255) / 255, alpha: 1)
    }
}

/// The round table with its four seats. In one colour, the seat of the guest is smaller.
let markImage: NSImage = {
    let image = NSImage(size: NSSize(width: 18, height: 18), flipped: false) { rect in
        let unit = (rect.width - 2) / 100
        NSColor.black.setFill()
        NSBezierPath(ovalIn: NSRect(x: 1 + 23.5 * unit, y: 1 + 23.5 * unit, width: 53 * unit, height: 53 * unit)).fill()
        for seat in [(33.5, 0, 33, 15.5), (0, 33.5, 15.5, 33), (33.5, 84.5, 33, 15.5), (84.5, 42, 15.5, 16)] as [(CGFloat, CGFloat, CGFloat, CGFloat)] {
            let frame = NSRect(x: 1 + seat.0 * unit, y: 1 + seat.1 * unit, width: seat.2 * unit, height: seat.3 * unit)
            NSBezierPath(roundedRect: frame, xRadius: 5 * unit, yRadius: 5 * unit).fill()
        }
        return true
    }
    image.isTemplate = true
    return image
}()

/// A line of the menu.
struct Row: View {
    let title: String
    var detail = ""
    var detailColor = Color.secondary
    let action: () -> Void
    @State private var hover = false
    @Environment(\.isEnabled) private var enabled

    var body: some View {
        Button(action: action) {
            HStack(spacing: 16) {
                Text(title).lineLimit(1).layoutPriority(1)
                Spacer(minLength: 0)
                Text(detail).foregroundStyle(detailColor).lineLimit(1).fixedSize()
            }
            .padding(.horizontal, 10)
            .frame(minHeight: 28)
            .contentShape(Rectangle())
            .background(RoundedRectangle(cornerRadius: 6).fill(Color.primary.opacity(hover && enabled ? 0.1 : 0)))
            .opacity(enabled ? 1 : 0.45)
        }
        .buttonStyle(.plain)
        .onHover { hover = $0 }
    }
}

struct Note: View {
    let text: String
    var color = Color.primary
    var strong = false

    var body: some View {
        Text(text)
            .fontWeight(strong ? .semibold : .regular)
            .foregroundStyle(color)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 10)
            .padding(.vertical, 4)
    }
}

struct Line: View {
    var body: some View { Divider().padding(.horizontal, 10).padding(.vertical, 5) }
}

struct Level: View {
    let value: Double

    var body: some View {
        GeometryReader { space in
            ZStack(alignment: .leading) {
                Capsule().fill(Color.primary.opacity(0.12))
                Capsule().fill(Color.primary).frame(width: max(space.size.width * value, 6))
            }
        }
        .frame(height: 6)
        .accessibilityElement()
        .accessibilityLabel("Input level")
        .accessibilityValue("\(Int(value * 100)) percent")
    }
}
