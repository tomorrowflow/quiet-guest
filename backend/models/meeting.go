package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Phases of a meeting that is recorded by a bot. A finished meeting has no phase: it
// is replaced by its transcription.
const (
	MeetingScheduled = "scheduled"
	MeetingJoining   = "joining"
	MeetingWaiting   = "waiting" // in the lobby, somebody has to let the bot in
	MeetingRecording = "recording"
	MeetingFinishing = "finishing"
	MeetingFailed    = "failed"
)

// Meeting is a recording in progress. Its transcription will get the same ID, so a
// recording can never be imported twice.
type Meeting struct {
	ID        primitive.ObjectID `bson:"_id" json:"id"`
	BotID     string             `bson:"bot_id" json:"-"`
	Title     string             `bson:"title" json:"title"`
	JoinAt    *time.Time         `bson:"join_at,omitempty" json:"joinAt,omitempty"`
	Phase     string             `bson:"phase" json:"phase"`
	Error     string             `bson:"error" json:"error"`
	Language  string             `bson:"language" json:"language"`
	ModelSize string             `bson:"model_size" json:"modelSize"`
	Device    string             `bson:"device" json:"device"`
	// Calendar is empty for meetings that were not found in the calendar.
	Calendar string `bson:"calendar,omitempty" json:"calendar,omitempty"`
	// Announced is set once the bot was told to announce the recording.
	Announced bool   `bson:"announced,omitempty" json:"-"`
	Notice    string `bson:"notice,omitempty" json:"notice,omitempty"`
	// RecordFrom is when the announcement is over. Nothing before it is kept.
	RecordFrom *time.Time `bson:"record_from,omitempty" json:"-"`
}

// NoticeNotAnnounced is a Meeting.Notice: the participants may not know of the recording.
const NoticeNotAnnounced = "not_announced"

// MeetingSettings apply to all recorded meetings.
type MeetingSettings struct {
	// Announcement is the language in which the bot announces the recording. It says
	// nothing if this is empty.
	Announcement string `bson:"announcement" json:"announcement"`
}

// SpeechInterval is a time, in seconds from the start of the recording, at which the
// meeting platform reported a participant as speaking.
type SpeechInterval struct {
	Name  string  `bson:"name"`
	Start float64 `bson:"start"`
	End   float64 `bson:"end"`
}

const (
	minSuggestionSeconds = 2.0 // less overlap than this says nothing
	minSuggestionShare   = 0.6 // of the overlap with all participants
)

// SuggestSpeakerNames matches the voices found by diarization with the participants
// the meeting platform saw speaking. A label is left out when no participant clearly
// stands out. People sharing one device all get the name of that participant.
func (t *Transcription) SuggestSpeakerNames() map[string]string {
	if len(t.SpeechIntervals) == 0 {
		return nil
	}
	overlaps := map[string]map[string]float64{}
	for _, segment := range t.Result.Segments {
		if segment.Speaker == "" {
			continue
		}
		for _, interval := range t.SpeechIntervals {
			from, to := segment.Start, segment.End
			if interval.Start > from {
				from = interval.Start
			}
			if interval.End < to {
				to = interval.End
			}
			if to > from {
				if overlaps[segment.Speaker] == nil {
					overlaps[segment.Speaker] = map[string]float64{}
				}
				overlaps[segment.Speaker][interval.Name] += to - from
			}
		}
	}
	names := map[string]string{}
	for label, byName := range overlaps {
		best, total := "", 0.0
		for name, seconds := range byName {
			total += seconds
			if best == "" || seconds > byName[best] {
				best = name
			}
		}
		if byName[best] >= minSuggestionSeconds && byName[best] >= minSuggestionShare*total {
			names[label] = best
		}
	}
	return names
}
