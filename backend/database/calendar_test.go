package database

import (
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

// Needs an empty MongoDB: TEST_DB_ENDPOINT=localhost:27017 with DB_USER and DB_PASS.
func TestCalendar(t *testing.T) {
	if os.Getenv("TEST_DB_ENDPOINT") == "" {
		t.Skip("TEST_DB_ENDPOINT is not set")
	}
	t.Setenv("DB_ENDPOINT", os.Getenv("TEST_DB_ENDPOINT"))
	db := NewMongoDb()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	login := func(want string) {
		t.Helper()
		if got, err := db.GetCalendarLogin(); got != want || err != nil {
			t.Fatalf("got %q, %v, want %q", got, err, want)
		}
	}
	login("")
	ok(db.ReplaceCalendarLogin("a", "b")) // must not bring back a removed login
	login("")
	ok(db.SaveCalendarLogin("a"))
	ok(db.ReplaceCalendarLogin("a", "b"))
	login("b")
	ok(db.DeleteCalendarLogin())
	login("")

	settings, err := db.GetCalendarSettings()
	ok(err)
	if settings != (models.CalendarSettings{}) {
		t.Errorf("got %+v", settings)
	}
	settings = models.CalendarSettings{Category: "Red", BotName: "Bot", Language: "de", ModelSize: "small", Device: "cpu"}
	ok(db.SaveCalendarSettings(settings))
	if got, err := db.GetCalendarSettings(); got != settings || err != nil {
		t.Errorf("got %+v, %v", got, err)
	}

	if got, err := db.GetMeetingSettings(); got.Announcement != "" || err != nil {
		t.Errorf("got %+v, %v", got, err)
	}
	ok(db.SaveMeetingSettings(models.MeetingSettings{Announcement: "de"}))
	for _, want := range []string{"", "one", "two", ""} {
		ok(db.SaveBotPicture([]byte(want)))
		if got, err := db.GetBotPicture(); string(got) != want || err != nil {
			t.Fatalf("got picture %q, %v, want %q", got, err, want)
		}
	}
	if got, err := db.GetMeetingSettings(); got.Announcement != "de" || err != nil {
		t.Errorf("got %+v, %v", got, err)
	}

	start := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	meeting := &models.Meeting{ID: primitive.NewObjectID(), BotID: "bot", Title: "Old", Phase: models.MeetingScheduled}
	ok(db.NewMeeting(meeting))
	booking := models.CalendarBooking{EventID: "event", MeetingID: meeting.ID, Start: start, Settings: settings}
	ok(db.SaveCalendarBooking(booking))
	booking.Title = "New"
	ok(db.SaveCalendarBooking(booking))
	ok(db.SkipCalendarBooking(primitive.NewObjectID()))
	bookings, err := db.GetCalendarBookings()
	ok(err)
	if len(bookings) != 1 || bookings[0].Title != "New" || bookings[0].Skipped || !bookings[0].Start.Equal(start) || bookings[0].Settings != settings {
		t.Fatalf("got %+v", bookings)
	}
	ok(db.SkipCalendarBooking(meeting.ID))
	if bookings, _ = db.GetCalendarBookings(); !bookings[0].Skipped {
		t.Error("not skipped")
	}
	ok(db.DeleteCalendarBooking("event"))

	// The plan and the phase are saved by different loops, neither may undo the other.
	plan, phase := *meeting, *meeting
	plan.Title, plan.JoinAt, plan.Calendar = "New", &start, models.CalendarKept
	phase.Phase, phase.Announced, phase.Notice = models.MeetingJoining, true, models.NoticeNotAnnounced
	ok(db.UpdateMeetingPlan(&plan))
	ok(db.UpdateMeetingPhase(&phase))
	got, err := db.GetMeeting(meeting.ID.Hex())
	ok(err)
	if got.Title != "New" || !got.JoinAt.Equal(start) || got.Calendar != models.CalendarKept || got.Phase != models.MeetingJoining || got.BotID != "bot" || !got.Announced || got.Notice == "" {
		t.Errorf("got %+v", got)
	}
	ok(db.DeleteMeeting(meeting.ID))
}
