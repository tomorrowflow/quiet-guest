import CoreAudio

/// A microphone, as far as it matters for choosing one.
public struct AudioInput: Equatable, Sendable {
    public var id: String
    public var transport: UInt32

    public init(id: String, transport: UInt32) {
        self.id = id
        self.transport = transport
    }

    /// The one to record a room with if nobody chose one. It is that of the system, but not one
    /// of Bluetooth headphones: it hears mostly whoever wears them, and opening it interrupts
    /// their sound for some seconds. The Mac cannot hear anything with its lid closed.
    public static func forRoom(system: AudioInput?, all: [AudioInput], lidClosed: Bool) -> AudioInput? {
        guard let system, [kAudioDeviceTransportTypeBluetooth, kAudioDeviceTransportTypeBluetoothLE].contains(system.transport), !lidClosed else { return system }
        return all.first { $0.transport == kAudioDeviceTransportTypeBuiltIn } ?? system
    }
}
