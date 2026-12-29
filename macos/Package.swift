// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "QuietGuest",
    platforms: [.macOS(.v14)],
    targets: [
        // Everything that works without a window, a microphone or a server.
        .target(name: "QuietGuestCore"),
        .executableTarget(name: "QuietGuest", dependencies: ["QuietGuestCore"]),
        .testTarget(name: "QuietGuestCoreTests", dependencies: ["QuietGuestCore"]),
    ],
    swiftLanguageModes: [.v5]
)
