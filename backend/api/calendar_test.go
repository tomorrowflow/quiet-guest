package api

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-json"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/calendar"
	"codeberg.org/pluja/whishper/database"
	"codeberg.org/pluja/whishper/models"
)

type calendarDb struct {
	database.Db
	general  models.MeetingSettings
	picture  []byte
	login    string
	settings models.CalendarSettings
	bookings map[string]models.CalendarBooking
	meetings map[primitive.ObjectID]models.Meeting
}

func (d *calendarDb) GetMeetingSettings() (models.MeetingSettings, error) { return d.general, nil }
func (d *calendarDb) SaveMeetingSettings(s models.MeetingSettings) error  { d.general = s; return nil }
func (d *calendarDb) GetBotPicture() ([]byte, error)                      { return d.picture, nil }
func (d *calendarDb) SaveBotPicture(data []byte) error                    { d.picture = data; return nil }
func (d *calendarDb) UpdateMeetingPhase(m *models.Meeting) error          { d.meetings[m.ID] = *m; return nil }
func (d *calendarDb) GetCalendarLogin() (string, error)                   { return d.login, nil }
func (d *calendarDb) SaveCalendarLogin(token string) error                { d.login = token; return nil }
func (d *calendarDb) DeleteCalendarLogin() error                          { d.login = ""; return nil }
func (d *calendarDb) ReplaceCalendarLogin(old, token string) error {
	if d.login == old {
		d.login = token
	}
	return nil
}
func (d *calendarDb) GetCalendarSettings() (models.CalendarSettings, error) { return d.settings, nil }
func (d *calendarDb) SaveCalendarSettings(s models.CalendarSettings) error {
	d.settings = s
	return nil
}
func (d *calendarDb) GetCalendarBookings() ([]models.CalendarBooking, error) {
	list := []models.CalendarBooking{}
	for _, b := range d.bookings {
		list = append(list, b)
	}
	return list, nil
}
func (d *calendarDb) SaveCalendarBooking(b models.CalendarBooking) error {
	d.bookings[b.EventID] = b
	return nil
}
func (d *calendarDb) DeleteCalendarBooking(id string) error { delete(d.bookings, id); return nil }
func (d *calendarDb) SkipCalendarBooking(id primitive.ObjectID) error {
	for key, b := range d.bookings {
		if b.MeetingID == id {
			b.Skipped = true
			d.bookings[key] = b
		}
	}
	return nil
}
func (d *calendarDb) NewMeeting(m *models.Meeting) error { d.meetings[m.ID] = *m; return nil }
func (d *calendarDb) GetMeetings() ([]*models.Meeting, error) {
	list := []*models.Meeting{}
	for _, m := range d.meetings {
		list = append(list, &m)
	}
	return list, nil
}
func (d *calendarDb) GetMeeting(id string) (*models.Meeting, error) {
	oid, _ := primitive.ObjectIDFromHex(id)
	m, found := d.meetings[oid]
	if !found {
		return nil, fmt.Errorf("not found")
	}
	return &m, nil
}
func (d *calendarDb) UpdateMeetingPlan(m *models.Meeting) error { d.meetings[m.ID] = *m; return nil }
func (d *calendarDb) DeleteMeeting(id primitive.ObjectID) error { delete(d.meetings, id); return nil }

func TestCalendar(t *testing.T) {
	start := time.Now().Add(3 * time.Hour).UTC().Truncate(time.Second)
	category, refreshes, loseAnswer := "Red category", 0, true
	link := "https://teams.microsoft.com/meet/1?p=2"
	bots := map[string]map[string]any{} // the scheduled bots of Attendee
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/bots/")
		switch {
		case r.URL.Path == "/tenant/oauth2/v2.0/devicecode":
			fmt.Fprint(w, `{"user_code":"ABC","verification_uri":"https://login.example","device_code":"d","interval":1,"expires_in":60}`)
		case r.URL.Path == "/tenant/oauth2/v2.0/token":
			if strings.Contains(string(body), "refresh_token=revoked") {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"invalid_grant"}`)
				return
			}
			refreshes++
			fmt.Fprintf(w, `{"access_token":"access","refresh_token":"refresh%d","expires_in":3600}`, refreshes)
		case r.URL.Path == "/me/calendarView":
			fmt.Fprintf(w, `{"value":[{"id":"event","subject":"Budget: 2027","categories":[%q],"start":{"dateTime":%q},"end":{"dateTime":%q},"onlineMeeting":{"joinUrl":%q}}]}`,
				category, start.Format("2006-01-02T15:04:05.0000000"), start.Add(time.Hour).Format("2006-01-02T15:04:05.0000000"), link)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/bots":
			var bot map[string]any
			json.Unmarshal(body, &bot)
			for _, other := range bots {
				if other["deduplication_key"] == bot["deduplication_key"] {
					http.Error(w, `{"error":"duplicate"}`, http.StatusBadRequest)
					return
				}
			}
			name := fmt.Sprintf("bot_%d", len(bots)+1)
			bot["id"], bot["state"] = name, "scheduled"
			bots[name] = bot
			if loseAnswer { // the bot exists, but the caller does not learn about it
				http.Error(w, "timeout", http.StatusGatewayTimeout)
				loseAnswer = false
				return
			}
			json.NewEncoder(w).Encode(bot)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/bots":
			found := []any{}
			for _, bot := range bots {
				if bot["deduplication_key"] == r.URL.Query().Get("deduplication_key") {
					found = append(found, bot)
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"results": found})
		case r.Method == http.MethodPatch && bots[id] != nil:
			json.Unmarshal(body, ptr(bots[id]))
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodDelete && bots[id] != nil:
			delete(bots, id)
		default:
			t.Errorf("unexpected %v %v", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fake.Close()
	defer func(login, graph string) { calendar.LoginURL, calendar.GraphURL = login, graph }(calendar.LoginURL, calendar.GraphURL)
	calendar.LoginURL, calendar.GraphURL = fake.URL, fake.URL
	t.Setenv("ATTENDEE_URL", fake.URL)
	t.Setenv("ATTENDEE_API_KEY", "key")
	t.Setenv("CALENDAR_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("OUTLOOK_TENANT_ID", "tenant")

	db := &calendarDb{bookings: map[string]models.CalendarBooking{}, meetings: map[primitive.ObjectID]models.Meeting{}}
	s := NewServer("", db)
	s.RegisterRoutes()
	call := func(method, path, body string, status int) string {
		t.Helper()
		response, err := s.Router.Test(httptest.NewRequest(method, path, strings.NewReader(body)), 5000)
		if err != nil {
			t.Fatal(err)
		}
		text, _ := io.ReadAll(response.Body)
		if response.StatusCode != status {
			t.Fatalf("%v %v: got %v (%s), want %v", method, path, response.StatusCode, text, status)
		}
		return string(text)
	}
	check := func() {
		t.Helper()
		if err := s.checkCalendar(time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	if got := call("GET", "/api/calendar", "", 200); !strings.Contains(got, `"available":false`) {
		t.Error(got)
	}
	t.Setenv("OUTLOOK_CLIENT_ID", "client")
	if got := call("POST", "/api/calendar/login", "", 202); !strings.Contains(got, "ABC") {
		t.Error(got)
	}
	select {
	case <-s.calendar.wake:
	case <-time.After(5 * time.Second):
		t.Fatal("the login did not finish")
	}
	got := call("GET", "/api/calendar", "", 200)
	if !strings.Contains(got, `"connected":true`) || strings.Contains(got, "refresh1") || strings.Contains(got, db.login) {
		t.Error(got)
	}

	check() // no category chosen
	if len(bots) != 0 {
		t.Fatal("sent a bot without being asked")
	}
	if got := call("GET", "/api/calendar", "", 200); !strings.Contains(got, `"categories":["Red category"]`) {
		t.Error(got)
	}
	call("PUT", "/api/calendar/settings", `{"category":"red category","language":"de","modelSize":"small"}`, 200)
	check()
	check()
	if len(bots) != 1 || len(db.meetings) != 1 || refreshes != 2 {
		t.Fatalf("got %v, %v, %v refreshes", bots, db.meetings, refreshes)
	}
	var id string
	for key, m := range db.meetings {
		id = key.Hex()
		if m.Title != "Budget 2027" || m.Language != "de" || m.BotID != "bot_1" || m.Phase != models.MeetingScheduled || m.Calendar != models.CalendarMarked {
			t.Errorf("got %+v", m)
		}
	}

	start = start.Add(time.Hour)
	category = "Other" // lost together with the move
	check()
	check()
	if m, _ := db.GetMeeting(id); m == nil || !m.JoinAt.Equal(start) || m.Calendar != models.CalendarKept || bots["bot_1"]["join_at"] != start.Format(time.RFC3339) {
		t.Fatalf("got %+v, %v", m, bots)
	}

	category = "Red category"
	check()
	call("DELETE", "/api/meetings/"+id, "", 204)
	check()
	if len(bots) != 0 || len(db.meetings) != 0 {
		t.Fatal("a skipped meeting came back")
	}
	if got := call("GET", "/api/meetings", "", 200); !strings.Contains(got, `"skipped":[{"id":"event","title":"Budget 2027"`) {
		t.Errorf("skipped: got %v", got)
	}
	call("POST", "/api/calendar/unskip", `{"id":"other"}`, 404)
	call("POST", "/api/calendar/unskip", `{"id":"event"}`, 204)
	check()
	if got := call("GET", "/api/meetings", "", 200); len(bots) != 1 || !strings.Contains(got, `"skipped":[]`) {
		t.Errorf("not skipped any more: got %v, %v", got, bots)
	}
	for key := range db.meetings {
		call("DELETE", "/api/meetings/"+key.Hex(), "", 204)
	}
	check()
	if len(bots) != 0 {
		t.Fatal("skipped again, but it came back")
	}
	category = "Other"
	check()
	category = "Red category"
	check()
	if len(bots) != 1 {
		t.Fatal("marking it again did not help")
	}

	// The link disappears: no bot, but a warning. It goes away when the link is back.
	const warning = `"title":"Budget 2027"`
	link = ""
	check()
	if got := call("GET", "/api/meetings", "", 200); len(bots) != 0 || !strings.Contains(got, `"meetings":[]`) || !strings.Contains(got, warning) {
		t.Errorf("without a link: got %v, %v", got, bots)
	}
	link = "https://teams.microsoft.com/meet/1?p=2"
	check()
	if got := call("GET", "/api/meetings", "", 200); len(bots) != 1 || !strings.Contains(got, `"unlinked":[]`) {
		t.Errorf("with a link again: got %v, %v", got, bots)
	}

	call("DELETE", "/api/calendar/login", "", 204)
	if len(bots) != 0 || len(db.meetings) != 0 || len(db.bookings) != 0 || db.login != "" {
		t.Error("something is left after disconnecting")
	}
	db.login, _ = calendar.Seal("revoked")
	if err := s.checkCalendar(time.Now()); err != calendar.ErrLoginExpired {
		t.Error(err)
	}
}

func ptr(m map[string]any) *map[string]any { return &m }
