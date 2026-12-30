import AVFoundation
import QuietGuestCore
import SwiftUI

struct Panel: View {
    let model: AppModel

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            switch model.page {
            case .menu: MenuPage(model: model, room: model.room)
            case .room: RoomPage(model: model, room: model.room)
            case let .stop(meeting):
                Question(
                    title: "Stop the recording?",
                    text: "The guest leaves “\(meeting.title)”. What was recorded so far is kept and transcribed.",
                    no: "Keep recording", yes: "Stop recording",
                    cancel: { model.page = .menu }, confirm: { model.stop(meeting) }
                )
            case .discard:
                Question(
                    title: "Delete this recording?",
                    text: "Everything recorded so far (\(clock(model.room.seconds))) is deleted. This cannot be undone.",
                    no: "Keep recording", yes: "Delete",
                    cancel: { model.page = .menu }, confirm: model.discardRoom
                )
            case .address: AddressPage(model: model)
            }
        }
        .padding(8)
        .frame(width: 340)
        .font(.system(size: 14))
    }
}

private struct MenuPage: View {
    let model: AppModel
    let room: Room

    var body: some View {
        if room.isRecording {
            RoomStatus(model: model, room: room)
            Line()
        } else if room.phase == .announcing {
            Note(text: "Recording starts after the announcement", color: .live, strong: true)
            Row(title: "Start now") { model.skipAnnouncement() }
            Row(title: "Do not record") { model.discardRoom() }
            Line()
        }
        switch model.connection {
        case .connected: if let snapshot = model.snapshot { Status(model: model, snapshot: snapshot) }
        case .connecting: Note(text: model.isStarting ? "Starting Quiet Guest…" : "Connecting to Quiet Guest…", color: .secondary)
        case .lost:
            Note(text: "Quiet Guest is not running", color: .warn, strong: true)
            if model.canStartDocker { Row(title: "Start Docker") { model.startDocker() } }
            Row(title: "Connect to a server…") { model.page = .address }
        }
        if let failure = model.failure { Note(text: failure, color: .warn, strong: true) }
        Line()

        if !room.isPresent { Row(title: "Record in the room…") { model.openRoom() } }
        Group {
            if model.snapshot?.meetings.enabled != false {
                Row(title: "Record a meeting link…") { model.open("/?new=meeting") }
            }
            Row(title: "Transcribe a file…") { model.open("/?new=file") }
        }
        .disabled(model.connection != .connected)
        Line()

        ForEach(model.pending.filter { $0.id != room.recording?.id }) { recording in
            Waiting(recording: recording, upload: model.uploads[recording.id])
        }
        if model.snapshot?.transcripts.isEmpty == false {
            Text("Latest recordings")
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(.secondary)
                .padding(.horizontal, 10)
                .padding(.vertical, 3)
        }
        ForEach(model.snapshot?.transcripts.prefix(3) ?? []) { item in
            Row(title: item.title, detail: item.label(), detailColor: item.status < 0 ? .warn : .secondary) { model.open(item.path) }
                .disabled(model.connection != .connected)
        }
        Row(title: "Open Quiet Guest") { model.open("/") }
            .disabled(model.connection != .connected)
        Line()

        if let calendar = model.snapshot?.calendar, calendar.connected == true {
            Row(title: "Record from Outlook", detail: calendar.settings.paused ? "Paused" : "On") { model.togglePaused() }
                .disabled(model.connection != .connected)
        }
        Row(title: "Open at login", detail: model.opensAtLogin ? "On" : "Off") { model.toggleLogin() }
        Row(title: "Settings…") { model.open("/settings") }
            .disabled(model.connection != .connected)
        Row(title: "Server…", detail: AppModel.isLocal(model.address) ? "This Mac" : URL(string: model.address)?.host ?? "") { model.page = .address }
        Row(title: "Quit Quiet Guest") { NSApp.terminate(nil) }
    }
}

/// The meetings the guest is in, and what comes next.
private struct Status: View {
    let model: AppModel
    let snapshot: Snapshot

    var body: some View {
        let now = Date()
        ForEach(snapshot.live) { meeting in
            Note(text: text(meeting), color: color(meeting), strong: true)
            if meeting.notice == "not_announced" { Note(text: "Not announced. Please tell the participants.", color: .warn) }
            if let error = meeting.error, !error.isEmpty { Note(text: error, color: .warn) }
            if meeting.phase == "recording" {
                Row(title: "Stop recording…") { model.page = .stop(meeting) }
            } else if meeting.phase != "finishing" {
                Row(title: "Cancel joining") { model.stop(meeting) }
            }
        }
        ForEach(snapshot.failed) { meeting in
            Row(title: meeting.title, detail: "Not recorded", detailColor: .warn) { model.open("/") }
        }
        if snapshot.live.isEmpty, !model.room.isPresent { Note(text: "Nothing is being recorded", color: .secondary) }
        if let next = snapshot.next(after: now), let time = next.joinAt {
            Note(text: "Next: \(next.title), \(time.formatted(date: .omitted, time: .shortened))", color: .secondary)
        }
        ForEach(snapshot.withoutLink(after: now)) { entry in
            Row(title: "\(entry.title), \(entry.start.formatted(date: .omitted, time: .shortened))", detail: "No link", detailColor: .warn) {
                model.open("/")
            }
        }
        if let error = snapshot.calendar.error, !error.isEmpty {
            Row(title: "Outlook cannot be read", detail: "Settings", detailColor: .warn) { model.open("/settings") }
        }
    }

    private func text(_ meeting: Meeting) -> String {
        switch meeting.phase {
        case "waiting": "Waiting to be let into \(meeting.title)"
        case "joining": "Joining \(meeting.title)"
        case "finishing": "Fetching \(meeting.title)"
        default: "Recording \(meeting.title)"
        }
    }

    private func color(_ meeting: Meeting) -> Color {
        meeting.phase == "recording" ? .live : meeting.phase == "waiting" ? .warn : .primary
    }
}

private struct Waiting: View {
    let recording: Recording
    let upload: AppModel.Upload?

    var body: some View {
        HStack(spacing: 16) {
            Text(recording.title).lineLimit(1).layoutPriority(1)
            Spacer(minLength: 0)
            Text(state).foregroundStyle(upload?.error == nil ? Color.secondary : .warn).lineLimit(1)
        }
        .padding(.horizontal, 10)
        .frame(minHeight: 28)
        .help(upload?.error.map { "\($0) The recording is safe on this Mac and is sent again by itself." } ?? "")
    }

    private var state: String {
        if upload?.error != nil { return "Saved, not sent yet" }
        return upload?.progress.map { "Sending \(Int($0 * 100)) %" } ?? "Preparing"
    }
}

private struct RoomStatus: View {
    let model: AppModel
    let room: Room

    var body: some View {
        HStack {
            Text(room.announcement != nil ? "Announcing" : room.phase == .paused ? "Paused" : "Recording in the room")
                .fontWeight(.semibold)
                .foregroundStyle(room.phase == .paused ? Color.warn : .live)
            Spacer()
            Text(clock(room.seconds)).monospacedDigit()
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 4)
        Note(text: room.recording?.title ?? "", color: .secondary)
        MicrophonePicker(room: room).padding(.horizontal, 10).padding(.top, 6)
        Level(value: room.level).padding(.horizontal, 10).padding(.vertical, 8)
        if let problem = room.problem { Note(text: problem, color: .warn, strong: true) }
        Row(title: "Stop and transcribe") { model.finishRoom() }
        Row(title: room.phase == .paused ? "Continue" : "Pause") { room.togglePause() }
        Row(title: "Announce again") { model.announce() }.disabled(room.announcement != nil)
        Row(title: "Delete this recording…") { model.page = .discard }
    }
}

/// Can also be changed while recording.
private struct MicrophonePicker: View {
    @Bindable var room: Room
    @State private var microphones: [(id: String, name: String)] = []
    @State private var standard = ""

    var body: some View {
        Picker("Microphone", selection: $room.microphoneID) {
            Text(standard.isEmpty ? "Same as the system" : "System: \(standard)").tag(String?.none)
            Divider()
            ForEach(microphones, id: \.id) { Text($0.name).tag(Optional($0.id)) }
            // Until it is back, the one of the system is used.
            if let id = room.microphoneID, !microphones.contains(where: { $0.id == id }) {
                Text("Not connected, using \(standard)").tag(Optional(id))
            }
        }
        .labelsHidden()
        .onAppear(perform: load)
        .onReceive(NotificationCenter.default.publisher(for: AVCaptureDevice.wasConnectedNotification)) { _ in load() }
        .onReceive(NotificationCenter.default.publisher(for: AVCaptureDevice.wasDisconnectedNotification)) { _ in load() }
    }

    private func load() {
        (microphones, standard) = Microphone.choices
    }
}

private struct RoomPage: View {
    let model: AppModel
    @Bindable var room: Room

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Record in the room").font(.system(size: 18, weight: .bold))
            if room.denied {
                Text("Quiet Guest may not use the microphone. Allow it in the System Settings, then try again.")
                    .foregroundStyle(Color.warn)
                    .fixedSize(horizontal: false, vertical: true)
                Button("Open System Settings") {
                    NSWorkspace.shared.open(URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone")!)
                }
            } else {
                VStack(alignment: .leading, spacing: 5) {
                    Text("Title").font(.system(size: 13, weight: .semibold))
                    TextField(Room.defaultTitle, text: $room.title).textFieldStyle(.roundedBorder).controlSize(.large)
                }
                VStack(alignment: .leading, spacing: 5) {
                    Text("Microphone").font(.system(size: 13, weight: .semibold))
                    MicrophonePicker(room: room)
                    Level(value: room.level).padding(.vertical, 4)
                    if let problem = room.problem {
                        Text(problem).foregroundStyle(Color.warn).fixedSize(horizontal: false, vertical: true)
                    }
                }
                if let problem = model.speakerProblem {
                    Text(problem).foregroundStyle(Color.warn).fixedSize(horizontal: false, vertical: true)
                }
                Text((model.announcement.sound == nil ? "The announcement is shown on your screen, not spoken." : "The recording is announced first.")
                    + " A sign on the screen then shows that you are recording. Make sure everyone in the room agrees.")
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack {
                Spacer()
                Button("Cancel", action: model.leaveRoom).keyboardShortcut(.cancelAction)
                Button("Start recording", action: model.announce)
                .keyboardShortcut(.defaultAction)
                .disabled(room.phase != .testing)
            }
            .controlSize(.large)
        }
        .padding(10)
    }
}

private struct Question: View {
    let title: String
    let text: String
    let no: String
    let yes: String
    let cancel: () -> Void
    let confirm: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(title).font(.system(size: 18, weight: .bold))
            Text(text).fixedSize(horizontal: false, vertical: true)
            HStack {
                Spacer()
                Button(no, action: cancel).keyboardShortcut(.cancelAction)
                Button(yes, role: .destructive, action: confirm).buttonStyle(.borderedProminent).tint(Color(nsColor: .hex(0xB3301A)))
            }
            .controlSize(.large)
        }
        .padding(10)
    }
}

private struct AddressPage: View {
    let model: AppModel
    @State private var here = true
    @State private var text = ""
    @State private var searching: Task<Void, Never>?
    @State private var problem: String?
    @State private var missing = false // on this Mac
    @State private var exposed: URL?

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Where does the server run?").font(.system(size: 18, weight: .bold))
            Picker("Where does the server run?", selection: $here) {
                Text("On this Mac").tag(true)
                Text("On another computer").tag(false)
            }
            .pickerStyle(.radioGroup)
            .labelsHidden()
            if !here {
                VStack(alignment: .leading, spacing: 5) {
                    Text("Address").font(.system(size: 13, weight: .semibold))
                    TextField("Address", text: $text, prompt: Text("http://server:3000"))
                        .textFieldStyle(.roundedBorder)
                        .controlSize(.large)
                    Text("The address you open in the browser.").foregroundStyle(.secondary)
                }
            }
            if let problem { Text(problem).foregroundStyle(Color.warn).fixedSize(horizontal: false, vertical: true) }
            if missing {
                HStack {
                    Button("Install the server…") { model.installServer() }
                    if model.canStartDocker { Button("Start Docker") { model.startDocker(); model.page = .menu } }
                }
            }
            HStack {
                if searching != nil { ProgressView().controlSize(.small) }
                Spacer()
                Button("Cancel") { model.page = .menu }.keyboardShortcut(.cancelAction)
                Button(exposed == nil ? "Connect" : "Connect anyway", action: connect)
                    .keyboardShortcut(.defaultAction)
                    .disabled(searching != nil)
            }
            .controlSize(.large)
        }
        .padding(10)
        .onAppear {
            here = AppModel.isLocal(model.address)
            if !here { text = model.address }
        }
        .onChange(of: here) { reset() }
        .onChange(of: text) { reset() }
        .onDisappear { searching?.cancel() }
    }

    private func reset() {
        searching?.cancel()
        searching = nil
        (problem, missing, exposed) = (nil, false, nil)
    }

    private func connect() {
        if let exposed { return model.use(exposed) }
        let wanted = !here ? text : AppModel.isLocal(model.address) ? model.address : AppModel.localAddress
        reset()
        guard !Server.addresses(for: wanted).isEmpty else {
            problem = "This is not an address. It looks like http://server:3000"
            return
        }
        searching = Task {
            let found = await Server.locate(wanted)
            guard !Task.isCancelled else { return }
            searching = nil
            if let found, Server.isExposed(found) {
                exposed = found
                problem = "This connection is not encrypted. Outside your own network, others could listen to the recordings."
            } else if let found {
                model.use(found)
            } else if here {
                missing = true
                problem = "The server does not answer on this Mac. Install it, or start it if it is installed already."
            } else {
                problem = "No Quiet Guest answers there. Check the address, and that the server can be reached from this network."
            }
        }
    }
}
