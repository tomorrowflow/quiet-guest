import AVFoundation
import QuietGuestCore

/// Something that sends samples in `SoundFormat` to a writer.
protocol SoundSource: AnyObject {
    var name: String { get }
    func start(into writer: SoundWriter) throws
    func stop()
}

struct MicrophoneError: LocalizedError {
    let errorDescription: String?
}

final class Microphone: NSObject, SoundSource, AVCaptureAudioDataOutputSampleBufferDelegate {
    static var all: [AVCaptureDevice] {
        AVCaptureDevice.DiscoverySession(deviceTypes: [.microphone], mediaType: .audio, position: .unspecified).devices
    }

    /// What can be chosen, and the name of the one the system uses.
    static var choices: ([(id: String, name: String)], String) {
        #if DEBUG
            // Pictures for the README do not show the devices of whoever makes them.
            if ProcessInfo.processInfo.environment["QG_PICTURES"] != nil { return ([("a", "MacBook Pro Microphone"), ("b", "Conference Speaker")], "MacBook Pro Microphone") }
        #endif
        return (all.map { ($0.uniqueID, $0.localizedName) }, AVCaptureDevice.default(for: .audio)?.localizedName ?? "")
    }

    private let device: AVCaptureDevice?
    private let session = AVCaptureSession()
    private let queue = DispatchQueue(label: "microphone", qos: .userInitiated)
    private var writer: SoundWriter?

    /// Uses the microphone of the system if there is none with this ID, or not any more.
    init(id: String?) {
        device = id.flatMap { id in Self.all.first { $0.uniqueID == id } } ?? .default(for: .audio)
    }

    var name: String { device?.localizedName ?? "No microphone" }

    func start(into writer: SoundWriter) throws {
        guard let device else { throw MicrophoneError(errorDescription: "No microphone was found.") }
        let input = try AVCaptureDeviceInput(device: device)
        let output = AVCaptureAudioDataOutput()
        output.audioSettings = [
            AVFormatIDKey: kAudioFormatLinearPCM, AVSampleRateKey: SoundFormat.rate, AVNumberOfChannelsKey: 1,
            AVLinearPCMBitDepthKey: 16, AVLinearPCMIsFloatKey: false, AVLinearPCMIsBigEndianKey: false,
            AVLinearPCMIsNonInterleaved: false,
        ]
        guard session.canAddInput(input), session.canAddOutput(output) else {
            throw MicrophoneError(errorDescription: "“\(device.localizedName)” cannot be used.")
        }
        self.writer = writer
        output.setSampleBufferDelegate(self, queue: queue)
        session.addInput(input)
        session.addOutput(output)
        queue.async { [session] in session.startRunning() } // may take a moment
    }

    /// Returns when the last samples have been written.
    func stop() {
        queue.sync {
            session.stopRunning()
            writer = nil
        }
    }

    func captureOutput(_: AVCaptureOutput, didOutput buffer: CMSampleBuffer, from _: AVCaptureConnection) {
        guard let writer, let block = CMSampleBufferGetDataBuffer(buffer) else { return }
        let length = CMBlockBufferGetDataLength(block)
        guard length > 0 else { return }
        var data = Data(count: length)
        let status = data.withUnsafeMutableBytes {
            CMBlockBufferCopyDataBytes(block, atOffset: 0, dataLength: length, destination: $0.baseAddress!)
        }
        if status == noErr { writer.write(data) }
    }
}
