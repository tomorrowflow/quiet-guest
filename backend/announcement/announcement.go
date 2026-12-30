// Package announcement holds what the bot says and writes before it starts recording.
//
// The voices were made with Piper (https://github.com/OHF-Voice/piper1-gpl) from
// de_DE-thorsten-high (CC0) and en_US-ljspeech-high (public domain). After changing a
// text, its recording has to be made again, as an MP3 with a constant bitrate of 96 kbit/s.
// The German voice needs the name in phonemes: [[ kvˈaɪət ɡˈɛst. ]].
package announcement

import (
	"embed"
	"time"
)

const bytesPerSecond = 96000 / 8

//go:embed *.mp3
var recordings embed.FS

type Announcement struct {
	Language string `json:"language"`
	Text     string `json:"text"`
}

// All lists the languages that can be chosen.
var All = []Announcement{
	{"de", "Hallo, hier ist Quiet Guest. Dieses Meeting wird ab jetzt aufgezeichnet und transkribiert. Wer das nicht möchte, sagt jetzt bitte Bescheid."},
	{"en", "Hello, this is Quiet Guest joining. This meeting is now being recorded and transcribed. If you do not agree, please say so now."},
}

// Length is how long it takes to play an MP3 of this package.
func Length(mp3 []byte) time.Duration {
	return time.Duration(len(mp3)) * time.Second / bytesPerSecond
}

// Get returns the text and the MP3 of a language, and whether there is one.
func Get(language string) (text string, mp3 []byte, found bool) {
	for _, a := range All {
		if a.Language == language {
			mp3, err := recordings.ReadFile(language + ".mp3")
			return a.Text, mp3, err == nil
		}
	}
	return "", nil, false
}
