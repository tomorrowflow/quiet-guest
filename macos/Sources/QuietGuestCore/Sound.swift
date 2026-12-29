import AVFoundation

/// The samples as they are recorded: one channel, 16 bits.
public enum SoundFormat {
    /// More than speech recognition needs, so that it is also pleasant to listen to.
    public static let rate = 24000.0
    public static let bytesPerSecond = Int(rate) * 2
}

public enum SoundError: LocalizedError {
    case empty

    public var errorDescription: String? { "Nothing was recorded." }
}

public enum SoundFile {
    static let maxGain: Float = 10 // 20 dB
    static let targetPeak: Float = 0.7

    /// People far from the microphone are quiet, so the whole recording is made louder.
    static func gain(peak: Int) -> Float {
        guard peak > 0 else { return 1 }
        return min(max(targetPeak * 32768 / Float(peak), 1), maxGain)
    }

    public static func compress(_ source: URL, to target: URL) throws {
        var peak = 0
        var count = 0
        try eachBlock(of: source) { samples in
            count += samples.count
            for sample in samples { peak = max(peak, abs(Int(Int16(littleEndian: sample)))) }
        }
        guard count > 0 else { throw SoundError.empty }
        let scale = gain(peak: peak) / 32768

        // The file is complete once `file` is released, at the end of this function.
        let file = try AVAudioFile(forWriting: target, settings: [
            AVFormatIDKey: kAudioFormatMPEG4AAC, AVSampleRateKey: SoundFormat.rate,
            AVNumberOfChannelsKey: 1, AVEncoderBitRateKey: 48000,
        ])
        try eachBlock(of: source) { samples in
            guard let buffer = AVAudioPCMBuffer(pcmFormat: file.processingFormat, frameCapacity: AVAudioFrameCount(samples.count)),
                  let channel = buffer.floatChannelData?[0] else { throw CocoaError(.fileWriteUnknown) }
            buffer.frameLength = AVAudioFrameCount(samples.count)
            for (index, sample) in samples.enumerated() { channel[index] = Float(Int16(littleEndian: sample)) * scale }
            try file.write(from: buffer)
        }
    }

    private static func eachBlock(of source: URL, _ body: (UnsafeBufferPointer<Int16>) throws -> Void) throws {
        let handle = try FileHandle(forReadingFrom: source)
        defer { try? handle.close() }
        while true {
            let more = try autoreleasepool {
                guard let data = try handle.read(upToCount: 10 * SoundFormat.bytesPerSecond), data.count >= 2 else { return false }
                try data.withUnsafeBytes { try body($0.bindMemory(to: Int16.self)) }
                return true
            }
            if !more { return }
        }
    }
}

/// Takes the samples from the microphone and writes them to a file. The microphone
/// calls it on its own queue, everybody else on the main one.
public final class SoundWriter: @unchecked Sendable {
    public struct State: Sendable {
        public var level = 0.0 // 0 ... 1, of the last block
        public var seconds = 0.0 // written so far
        public var lastBlock: Date?
        public var lastSound: Date? // that was louder than a switched off microphone
        public var error: String?
    }

    static let floor = 60.0 // decibels shown by the level
    static let silence = 8 // of 32768, about -72 dB

    private let lock = NSLock()
    private var state = State()
    private var file: FileHandle?
    private var paused = false

    public init() {}

    public var current: State { lock.withLock { state } }

    public func open(_ url: URL) throws {
        guard FileManager.default.createFile(atPath: url.path, contents: nil, attributes: [.posixPermissions: 0o600]) else {
            throw CocoaError(.fileWriteUnknown)
        }
        let handle = try FileHandle(forWritingTo: url)
        lock.withLock {
            file = handle
            paused = false
            state.seconds = 0
            state.error = nil
        }
    }

    public func setPaused(_ value: Bool) { lock.withLock { paused = value } }

    public func close() {
        lock.withLock {
            try? file?.synchronize()
            try? file?.close()
            file = nil
        }
    }

    public func write(_ data: Data, at now: Date = Date()) {
        let peak = data.withUnsafeBytes { raw in
            raw.bindMemory(to: Int16.self).reduce(0) { max($0, abs(Int(Int16(littleEndian: $1)))) }
        }
        lock.withLock {
            state.level = Self.level(peak: peak)
            state.lastBlock = now
            if peak > Self.silence { state.lastSound = now }
            guard let file, !paused, state.error == nil else { return }
            do {
                try file.write(contentsOf: data)
                state.seconds += Double(data.count) / Double(SoundFormat.bytesPerSecond)
            } catch {
                state.error = error.localizedDescription
            }
        }
    }

    static func level(peak: Int) -> Double {
        guard peak > 0 else { return 0 }
        return min(max(1 + 20 * log10(Double(peak) / 32768) / floor, 0), 1)
    }
}
