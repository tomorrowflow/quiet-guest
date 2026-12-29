package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// CalendarSettings says which meetings of the calendar are recorded, and how.
type CalendarSettings struct {
	Category  string `bson:"category" json:"category"` // of the meetings to record, none if empty
	BotName   string `bson:"bot_name" json:"botName"`
	Language  string `bson:"language" json:"language"`
	ModelSize string `bson:"model_size" json:"modelSize"`
	Device    string `bson:"device" json:"device"`
	Paused    bool   `bson:"paused" json:"paused"` // no new bots are sent, and scheduled ones are cancelled
}

// CalendarBooking remembers that a bot was sent to a calendar event. It outlives the
// Meeting, so that a finished or cancelled recording is not started again.
type CalendarBooking struct {
	EventID   string             `bson:"_id"`
	MeetingID primitive.ObjectID `bson:"meeting_id"`
	Title     string             `bson:"title"`
	URL       string             `bson:"url"`
	Start     time.Time          `bson:"start"`
	End       time.Time          `bson:"end"`
	Settings  CalendarSettings   `bson:"settings"`
	// Kept is set when the category vanished together with a change of the meeting. That
	// was probably not the user, so the bot stays.
	Kept bool `bson:"kept"`
	// Skipped is set when the user cancelled this recording in Whishper.
	Skipped bool `bson:"skipped"`
}

// Values of Meeting.Calendar.
const (
	CalendarMarked = "marked"
	CalendarKept   = "kept" // see CalendarBooking.Kept
)
