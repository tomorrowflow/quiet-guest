package api

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/goccy/go-json"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/announcement"
	"codeberg.org/pluja/whishper/models"
)

func TestAnnouncement(t *testing.T) {
	state, muted, asked := "joining", false, []string{}
	text, mp3, _ := announcement.Get("de")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/bots/bot":
			fmt.Fprintf(w, `{"id":"bot","state":%q}`, state)
			return
		case "POST /api/v1/bots/bot/output_audio":
			if body["type"] != "audio/mp3" || body["data"] != base64.StdEncoding.EncodeToString(mp3) {
				t.Error("wrong audio")
			}
			asked = append(asked, "say")
		case "POST /api/v1/bots/bot/send_chat_message":
			if body["to"] != "everyone" || body["message"] != text {
				t.Errorf("wrong message %v", body)
			}
			asked = append(asked, "write")
		default:
			t.Errorf("unexpected %v %v", r.Method, r.URL)
		}
		if muted {
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	t.Setenv("ATTENDEE_URL", server.URL)
	t.Setenv("ATTENDEE_API_KEY", "key")

	db := &calendarDb{meetings: map[primitive.ObjectID]models.Meeting{}}
	s := NewServer("", db)
	s.RegisterRoutes()
	call := func(method, path, body string, status int) string {
		t.Helper()
		response, err := s.Router.Test(httptest.NewRequest(method, path, strings.NewReader(body)))
		if err != nil {
			t.Fatal(err)
		}
		answer, _ := io.ReadAll(response.Body)
		if response.StatusCode != status {
			t.Fatalf("%v %v: got %v (%s), want %v", method, path, response.StatusCode, answer, status)
		}
		return string(answer)
	}
	id := primitive.NewObjectID()
	poll := func(want string) {
		t.Helper()
		m := db.meetings[id]
		s.updateMeeting(&m)
		if got := strings.Join(asked, " "); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	reset := func() { db.meetings[id], asked = models.Meeting{ID: id, BotID: "bot"}, nil }

	reset()
	state = "joined_recording"
	poll("") // off unless chosen

	call("PUT", "/api/meetings/settings", `{"announcement":"xx"}`, 400)
	call("PUT", "/api/meetings/settings", `{"announcement":"de"}`, 200)
	if got := call("GET", "/api/meetings/settings", "", 200); !strings.Contains(got, `"settings":{"announcement":"de"}`) {
		t.Error(got)
	}
	reset()
	state = "joining"
	poll("")
	state = "joined_not_recording"
	poll("")
	state = "joined_recording"
	poll("say write")
	poll("say write") // only once
	if m := db.meetings[id]; m.Notice != "" || m.Phase != models.MeetingRecording {
		t.Errorf("got %+v", m)
	}

	reset()
	muted = true
	poll("say write")
	poll("say write")
	if m := db.meetings[id]; m.Notice != models.NoticeNotAnnounced || m.Error != "" {
		t.Errorf("a failure must be shown: got %+v", m)
	}

	for _, a := range announcement.All {
		if got := call("GET", "/api/announcements/"+a.Language, "", 200); len(got) < 10000 {
			t.Errorf("%v: got %v bytes", a.Language, len(got))
		}
	}
	call("GET", "/api/announcements/xx", "", 404)
}
