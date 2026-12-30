import AVFoundation
import CoreAudio

/// Says the announcement so that the room can hear it, not only whoever wears headphones.
@MainActor
final class Speaker {
    private struct Output {
        let id: AudioDeviceID

        init(id: AudioDeviceID) { self.id = id }

        private func address(_ selector: AudioObjectPropertySelector, _ scope: AudioObjectPropertyScope) -> AudioObjectPropertyAddress {
            AudioObjectPropertyAddress(mSelector: selector, mScope: scope, mElement: kAudioObjectPropertyElementMain)
        }

        private func value<T: Numeric>(_ selector: AudioObjectPropertySelector, _ scope: AudioObjectPropertyScope = kAudioObjectPropertyScopeOutput, _ start: T) -> T? {
            var address = address(selector, scope), value = start, size = UInt32(MemoryLayout<T>.size)
            guard AudioObjectHasProperty(id, &address), withUnsafeMutableBytes(of: &value, { AudioObjectGetPropertyData(id, &address, 0, nil, &size, $0.baseAddress!) }) == noErr else { return nil }
            return value
        }

        private func text(_ selector: AudioObjectPropertySelector) -> String? {
            var address = address(selector, kAudioObjectPropertyScopeGlobal), size = UInt32(MemoryLayout<Unmanaged<CFString>?>.size)
            var text: Unmanaged<CFString>?
            guard AudioObjectGetPropertyData(id, &address, 0, nil, &size, &text) == noErr else { return nil }
            return text?.takeRetainedValue() as String?
        }

        var uid: String? { text(kAudioDevicePropertyDeviceUID) }
        var name: String { text(kAudioObjectPropertyName) ?? "" }
        private var isBuiltIn: Bool {
            value(kAudioDevicePropertyTransportType, kAudioObjectPropertyScopeGlobal, UInt32(0)) == kAudioDeviceTransportTypeBuiltIn
        }

        private var source: UInt32? { value(kAudioDevicePropertyDataSource, kAudioObjectPropertyScopeOutput, UInt32(0)) }
        var isSpeakerOfMac: Bool { isBuiltIn && source == 0x6973_706B } // ispk

        /// Bluetooth can also be a loudspeaker, but nobody can tell.
        var maybeHeadphones: Bool {
            let transport = value(kAudioDevicePropertyTransportType, kAudioObjectPropertyScopeGlobal, UInt32(0))
            return transport == kAudioDeviceTransportTypeBluetooth || transport == kAudioDeviceTransportTypeBluetoothLE
                || isBuiltIn && source != nil && !isSpeakerOfMac
        }

        /// nil if it cannot be told, as with many screens.
        var isSilent: Bool {
            value(kAudioDevicePropertyMute, kAudioObjectPropertyScopeOutput, UInt32(0)) == 1
                || (value(kAudioHardwareServiceDeviceProperty_VirtualMainVolume, kAudioObjectPropertyScopeOutput, Float32(0)) ?? 1) < 0.1
        }

        static var standard: Output? {
            Output(id: AudioObjectID(kAudioObjectSystemObject))
                .value(kAudioHardwarePropertyDefaultOutputDevice, kAudioObjectPropertyScopeGlobal, AudioDeviceID(0))
                .flatMap { $0 == 0 ? nil : Output(id: $0) }
        }

        static var all: [Output] {
            let system = AudioObjectID(kAudioObjectSystemObject)
            var address = AudioObjectPropertyAddress(mSelector: kAudioHardwarePropertyDevices, mScope: kAudioObjectPropertyScopeGlobal, mElement: kAudioObjectPropertyElementMain)
            var size: UInt32 = 0
            guard AudioObjectGetPropertyDataSize(system, &address, 0, nil, &size) == noErr else { return [] }
            var ids = [AudioDeviceID](repeating: 0, count: Int(size) / MemoryLayout<AudioDeviceID>.size)
            guard AudioObjectGetPropertyData(system, &address, 0, nil, &size, &ids) == noErr else { return [] }
            return ids.map(Output.init)
        }
    }

    private var player: AVAudioPlayer?

    /// The loudspeakers of the Mac instead of headphones, otherwise the output of the system.
    private static var output: Output? {
        guard let standard = Output.standard else { return Output.all.first(where: \.isSpeakerOfMac) }
        return standard.maybeHeadphones ? Output.all.first(where: \.isSpeakerOfMac) ?? standard : standard
    }

    /// Why the room may not hear the announcement.
    static var problem: String? {
        guard let output else { return "This Mac has no loudspeaker, so read the announcement aloud." }
        if output.isSilent { return "“\(output.name)” is muted or very quiet, so the room may not hear the announcement." }
        if output.maybeHeadphones { return "The announcement is played on “\(output.name)”. If those are headphones, read it aloud." }
        return nil
    }

    /// Returns how long it takes, or nil if it cannot be played.
    func say(_ sound: Data) -> TimeInterval? {
        stop()
        guard let player = try? AVAudioPlayer(data: sound) else { return nil }
        player.currentDevice = Self.output?.uid
        #if DEBUG
            if ProcessInfo.processInfo.environment["QG_SOUND"] != nil { player.volume = 0 }
        #endif
        guard player.play() else { return nil }
        self.player = player
        return player.duration
    }

    func stop() {
        player?.stop()
        player = nil
    }

    #if DEBUG
        static var description: String {
            "standard: \(Output.standard?.name ?? "-"), used: \(output?.name ?? "-"), problem: \(problem ?? "-")"
        }
    #endif
}
