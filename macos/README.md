# Quiet Guest for the Mac

A menu bar app for [Quiet Guest](../README.md). It shows what is being recorded, sends
notifications, and records meetings in the room with the microphone. Everything else opens in
the browser. It needs macOS 14 and a running Quiet Guest server.

## Build

With Xcode installed:

```bash
./build.sh
```

This writes `build/release/Quiet Guest.app`; move it to your Applications folder. The app is
signed with your Apple Development certificate if you have one, or with `SIGN_IDENTITY`.
Without a certificate, macOS asks for the microphone again after every build.

The app expects the web pages at `http://localhost:3000` and the backend at the same address or
beside it on port 8080. If nothing answers there, the menu offers to change the address.

The app opens at login until you switch that off in its menu. If the server runs in Docker on
the same Mac, the app also starts Docker when it is opened.

## Recording in the room

- The sound is first saved on the Mac, in `~/Library/Application Support/Quiet Guest`. It is
  deleted there once the server has it. If the server cannot be reached, the app tries again
  every 30 seconds.
- A recording survives a crash. It is sent when the app is opened the next time.
- The Mac does not fall asleep by itself while it records. Closing the lid still interrupts it.
- Language and speech model are those in the settings of Quiet Guest.
- Nobody else can see that you are recording, so tell everyone in the room.

## Test

`swift test` runs the tests. Debug builds (`./build.sh debug`) can also run without a microphone
and a click, see `Sources/QuietGuest/Preview.swift`. Always give them a test server with
`-address`.
