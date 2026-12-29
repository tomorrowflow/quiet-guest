package calendar

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/pluja/whishper/models"
)

const teams = "https://teams.microsoft.com/l/meetup-join/19%3ameeting_a%40thread.v2/0?context=%7b%22Tid%22%3a%22t%22%2c%22Oid%22%3a%22o%22%7d"

func TestMeetingLink(t *testing.T) {
	for _, test := range []struct{ text, want string }{
		{teams, teams},
		{`<a href="https://us02web.zoom.us/j/123?pwd=a&amp;x=1">Join</a>`, "https://us02web.zoom.us/j/123?pwd=a&x=1"},
		{"help: https://zoom.us/u/abc or https://zoom.us/j/5.", "https://zoom.us/j/5"},
		{"https://eur01.safelinks.protection.outlook.com/?url=https%3A%2F%2Fmeet.google.com%2Fabc-defg-hij&amp;data=1", "https://meet.google.com/abc-defg-hij"},
		{"https://acme.webex.com/acme/j.php?MTID=m1", "https://acme.webex.com/acme/j.php?MTID=m1"},
		{"https://teams.microsoft.com/meetingOptions/?x=1", ""},
		{"https://teams.microsoft.com.evil.example/meet/1", ""},
		{"https://evil.example/?u=zoom.us/j/1", ""},
		{"Room 5", ""},
	} {
		if got := MeetingLink("", test.text); got != test.want {
			t.Errorf("%v: got %q", test.text, got)
		}
	}
}

func TestSeal(t *testing.T) {
	t.Setenv("CALENDAR_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	sealed, err := Seal("secret")
	if err != nil || strings.Contains(sealed, "secret") {
		t.Fatal(sealed, err)
	}
	if got, err := Open(sealed); got != "secret" || err != nil {
		t.Error(got, err)
	}
	t.Setenv("CALENDAR_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32))))
	if _, err := Open(sealed); err == nil {
		t.Error("opened with another key")
	}
	t.Setenv("CALENDAR_KEY", "short")
	if CheckKey() == nil {
		t.Error("accepted a short key")
	}
}

func TestEvents(t *testing.T) {
	var server *httptest.Server
	foreign := false
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access" {
			t.Error("no token")
		}
		if r.URL.Query().Get("page") == "" {
			next := server.URL + "/me/calendarView?page=2"
			if foreign {
				next = "https://evil.example/"
			}
			fmt.Fprintf(w, `{"@odata.nextLink":%q,"value":[{"id":"a","subject":" Weekly ","start":{"dateTime":"2027-01-04T09:00:00.0000000"},"end":{"dateTime":"2027-01-04T10:00:00.0000000"},"categories":["Red category"],"onlineMeeting":{"joinUrl":%q}}]}`, next, teams)
			return
		}
		fmt.Fprint(w, `{"value":[{"id":"b","start":{"dateTime":"2027-01-05T00:00:00"},"end":{"dateTime":"2027-01-06T00:00:00"},"isAllDay":true,"onlineMeeting":null,"location":null}]}`)
	}))
	defer server.Close()
	defer func(old string) { GraphURL = old }(GraphURL)
	GraphURL = server.URL
	events, err := Events(context.Background(), "access", time.Now(), time.Now())
	if err != nil || len(events) != 2 {
		t.Fatal(events, err)
	}
	if a := events[0]; a.Title != "Weekly" || a.URL != teams || !a.Start.Equal(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("got %+v", a)
	}
	foreign = true
	if _, err := Events(context.Background(), "access", time.Now(), time.Now()); err == nil {
		t.Error("followed a link to another server")
	}
}

func TestWithoutLink(t *testing.T) {
	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	event := func(id, series, url string, hours int, categories ...string) Event {
		start := now.Add(time.Duration(hours) * time.Hour)
		return Event{ID: id, Series: series, URL: url, Start: start, End: start.Add(time.Hour), Categories: categories}
	}
	allDay, cancelled := event("all day", "", "", 1, "Red"), event("cancelled", "", "", 1, "Red")
	allDay.AllDay, cancelled.Cancelled = true, true
	got := ""
	for _, e := range WithoutLink([]Event{
		event("second date", "s", "", 30, "Red"), event("first date", "s", "", 6, "Red"), event("single", "", "", 3, "red"),
		event("other single", "", "", 4, "Red"), event("linked", "", teams, 3, "Red"), event("not marked", "", "", 3, "Blue"),
		event("over", "", "", -2, "Red"), allDay, cancelled,
	}, "Red", now) {
		got += e.ID + ", "
	}
	if got != "single, other single, first date, " {
		t.Error(got)
	}
	if len(WithoutLink([]Event{event("a", "", "", 1, "")}, "", now)) != 0 {
		t.Error("warned without a category")
	}
}

func TestPlan(t *testing.T) {
	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	settings := models.CalendarSettings{Category: "Red category", BotName: "Bot"}
	event := func(change func(*Event)) Event {
		e := Event{ID: "a", Title: "Weekly", URL: teams, Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), Categories: []string{"red category"}}
		if change != nil {
			change(&e)
		}
		return e
	}
	booking := func(change func(*models.CalendarBooking)) models.CalendarBooking {
		b := models.CalendarBooking{EventID: "a", Title: "Weekly", URL: teams, Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), Settings: settings}
		if change != nil {
			change(&b)
		}
		return b
	}
	unmark := func(e *Event) { e.Categories = nil }
	later := func(e *Event) { e.Start, e.End = e.Start.Add(time.Hour), e.End.Add(time.Hour) }
	both := func(e *Event) { unmark(e); later(e) }
	begun := func(b *models.CalendarBooking) { b.Start = now.Add(-10 * time.Minute) }
	names := map[Action]string{Create: "create", Update: "update", Cancel: "cancel", Save: "save", Forget: "forget"}

	for _, test := range []struct {
		name     string
		events   []Event
		bookings []models.CalendarBooking
		bot      BotState
		want     string
	}{
		{"marked", []Event{event(nil)}, nil, BotGone, "create"},
		{"not marked", []Event{event(unmark)}, nil, BotGone, ""},
		{"no link", []Event{event(func(e *Event) { e.URL = "" })}, nil, BotGone, ""},
		{"all day", []Event{event(func(e *Event) { e.AllDay = true })}, nil, BotGone, ""},
		{"cancelled before", []Event{event(func(e *Event) { e.Cancelled = true })}, nil, BotGone, ""},
		{"already running", []Event{event(func(e *Event) { e.Start = now.Add(-time.Minute) })}, nil, BotGone, "create"},
		{"twice in the calendar", []Event{event(nil), event(func(e *Event) { e.ID = "b" })}, nil, BotGone, "create"},
		{"two dates of a series", []Event{event(nil), event(func(e *Event) { e.ID = "b"; later(e) })}, nil, BotGone, "create create"},
		{"unchanged", []Event{event(nil)}, []models.CalendarBooking{booking(nil)}, BotScheduled, ""},
		{"moved", []Event{event(later)}, []models.CalendarBooking{booking(nil)}, BotScheduled, "update"},
		{"unmarked", []Event{event(unmark)}, []models.CalendarBooking{booking(nil)}, BotScheduled, "cancel"},
		{"moved and unmarked at once", []Event{event(both)}, []models.CalendarBooking{booking(nil)}, BotScheduled, "update kept"},
		{"still kept", []Event{event(unmark)}, []models.CalendarBooking{booking(func(b *models.CalendarBooking) { b.Kept = true })}, BotScheduled, ""},
		{"marked again", []Event{event(nil)}, []models.CalendarBooking{booking(func(b *models.CalendarBooking) { b.Kept = true })}, BotScheduled, "update"},
		{"other category chosen", []Event{event(nil)}, []models.CalendarBooking{booking(func(b *models.CalendarBooking) { b.Settings.Category = "Blue" })}, BotScheduled, "update"},
		{"kept, other category chosen", []Event{event(unmark)}, []models.CalendarBooking{booking(func(b *models.CalendarBooking) { b.Settings.Category = "Blue"; b.Kept = true })}, BotScheduled, "cancel"},
		{"other bot name", []Event{event(nil)}, []models.CalendarBooking{booking(func(b *models.CalendarBooking) { b.Settings.BotName = "Old" })}, BotScheduled, "update"},
		{"deleted", nil, []models.CalendarBooking{booking(nil)}, BotScheduled, "cancel"},
		{"cancelled", []Event{event(func(e *Event) { e.Cancelled = true })}, []models.CalendarBooking{booking(nil)}, BotScheduled, "cancel"},
		{"deleted while recording", nil, []models.CalendarBooking{booking(nil)}, BotStarted, ""},
		{"unmarked while recording", []Event{event(unmark)}, []models.CalendarBooking{booking(nil)}, BotStarted, ""},
		{"slept through the start", []Event{event(func(e *Event) { e.Start = now.Add(-10 * time.Minute) })}, []models.CalendarBooking{booking(begun)}, BotScheduled, "update"},
		{"recorded", []Event{event(nil)}, []models.CalendarBooking{booking(nil)}, BotGone, ""},
		{"skipped, then moved", []Event{event(later)}, []models.CalendarBooking{booking(func(b *models.CalendarBooking) { b.Skipped = true })}, BotGone, "save"},
		{"skipped, then unmarked", []Event{event(unmark)}, []models.CalendarBooking{booking(func(b *models.CalendarBooking) { b.Skipped = true })}, BotGone, "forget"},
		{"moved after the bot was there", []Event{event(later)}, []models.CalendarBooking{booking(begun)}, BotStarted, "create"},
		{"moved to now after the bot left", []Event{event(func(e *Event) { e.Start = now.Add(-time.Minute) })}, []models.CalendarBooking{booking(nil)}, BotGone, "create"},
		{"moved to now while recording", []Event{event(func(e *Event) { e.Start = now.Add(-time.Minute) })}, []models.CalendarBooking{booking(nil)}, BotStarted, "save"},
		{"over", nil, []models.CalendarBooking{booking(func(b *models.CalendarBooking) { b.End = now })}, BotGone, "forget"},
	} {
		got := []string{}
		for _, step := range Plan(test.events, test.bookings, map[string]BotState{"a": test.bot}, settings, now) {
			text := names[step.Action]
			if step.Booking.Kept && step.Action != Cancel {
				text += " kept"
			}
			got = append(got, text)
		}
		if strings.Join(got, " ") != test.want {
			t.Errorf("%v: got %v, want %q", test.name, got, test.want)
		}
	}
	if steps := Plan([]Event{event(nil)}, nil, nil, models.CalendarSettings{}, now); len(steps) != 0 {
		t.Error("recorded without a category")
	}
}

func TestPlanPaused(t *testing.T) {
	now := time.Now()
	booking := func(id string) models.CalendarBooking {
		return models.CalendarBooking{EventID: id, Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), Skipped: id == "skipped"}
	}
	bookings := []models.CalendarBooking{booking("scheduled"), booking("started"), booking("skipped")}
	bots := map[string]BotState{"scheduled": BotScheduled, "started": BotStarted}
	events := []Event{{ID: "new", URL: "https://example.com", Categories: []string{"Red"}, Start: now.Add(time.Hour), End: now.Add(2 * time.Hour)}}
	steps := Plan(events, bookings, bots, models.CalendarSettings{Category: "Red", Paused: true}, now)
	if len(steps) != 1 || steps[0].Action != Cancel || steps[0].Booking.EventID != "scheduled" {
		t.Errorf("got %+v", steps)
	}
}
