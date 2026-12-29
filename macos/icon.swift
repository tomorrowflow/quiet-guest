// Draws the app icon in all sizes: swift icon.swift <folder.iconset>
import AppKit

let folder = URL(fileURLWithPath: CommandLine.arguments[1])
let ink = NSColor(srgbRed: 0x14 / 255, green: 0x18 / 255, blue: 0x1F / 255, alpha: 1)
let red = NSColor(srgbRed: 0xB3 / 255, green: 0x30 / 255, blue: 0x1A / 255, alpha: 1)

func draw(_ pixels: Int) -> Data {
    let image = NSBitmapImageRep(
        bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels, bitsPerSample: 8, samplesPerPixel: 4,
        hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0
    )!
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: image)
    let size = CGFloat(pixels), tile = size * 824 / 1024, edge = (size - tile) / 2
    NSColor.white.setFill()
    NSBezierPath(roundedRect: NSRect(x: edge, y: edge, width: tile, height: tile), xRadius: tile * 0.225, yRadius: tile * 0.225).fill()
    let mark = tile * 0.55, start = (size - mark) / 2, unit = mark / 100
    func seat(_ x: CGFloat, _ y: CGFloat, _ width: CGFloat, _ height: CGFloat) {
        let frame = NSRect(x: start + x * unit, y: start + y * unit, width: width * unit, height: height * unit)
        NSBezierPath(roundedRect: frame, xRadius: 6.2 * unit, yRadius: 6.2 * unit).fill()
    }
    ink.setFill()
    NSBezierPath(ovalIn: NSRect(x: start + 23.5 * unit, y: start + 23.5 * unit, width: 53 * unit, height: 53 * unit)).fill()
    seat(33.5, 0, 33, 15.5)
    seat(0, 33.5, 15.5, 33)
    seat(33.5, 84.5, 33, 15.5)
    red.setFill()
    seat(84.5, 33.5, 15.5, 33)
    return image.representation(using: .png, properties: [:])!
}

try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
for size in [16, 32, 128, 256, 512] {
    try draw(size).write(to: folder.appendingPathComponent("icon_\(size)x\(size).png"))
    try draw(size * 2).write(to: folder.appendingPathComponent("icon_\(size)x\(size)@2x.png"))
}
