package api

import (
	"encoding/base64"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-json"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/announcement"
	"codeberg.org/pluja/whishper/attendee"
	"codeberg.org/pluja/whishper/models"
)

func TestAnnouncement(t *testing.T) {
	state, muted, asked := "joining", false, []string{}
	text, mp3, _ := announcement.Get("de")
	events, stuck := "", false
	file := filepath.Join(t.TempDir(), "recording.mp3")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/bots/bot":
			fmt.Fprintf(w, `{"id":"bot","state":%q,"events":[%s]}`, state, events)
			return
		case "POST /api/v1/bots/bot/pause_recording":
			asked = append(asked, "pause")
			if !stuck {
				state = "joined_recording_paused"
			}
			return
		case "POST /api/v1/bots/bot/resume_recording":
			asked = append(asked, "resume")
			if stuck {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			state = "joined_recording"
			return
		case "GET /api/v1/bots/bot/recording":
			fmt.Fprintf(w, `{"url":"http://%s/file","start_timestamp_ms":1798624800000}`, r.Host)
			return
		case "GET /file":
			exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "sine=duration=20", "-b:a", "192k", "-ac", "1", file).Run()
			http.ServeFile(w, r, file)
			return
		case "GET /api/v1/bots/bot/participant_events":
			io.WriteString(w, `{"results":[]}`)
			return
		case "POST /api/v1/bots/bot/delete_data":
			asked = append(asked, "delete")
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
	poll("pause say write")
	poll("pause say write") // still speaking
	m := db.meetings[id]
	if wait := time.Until(*m.RecordFrom); wait < 9*time.Second || wait > 16*time.Second || !isStarting(&m) {
		t.Errorf("records after %v", wait)
	}
	over := time.Now().Add(-time.Second)
	m.RecordFrom = &over
	db.meetings[id] = m
	stuck = true
	poll("pause say write resume")
	stuck = false
	poll("pause say write resume resume") // until it works
	poll("pause say write resume resume") // only once
	if m := db.meetings[id]; m.Notice != "" || m.Phase != models.MeetingRecording {
		t.Errorf("got %+v", m)
	}

	reset()
	muted = true
	poll("pause say write")
	poll("pause say write resume") // nothing to wait for
	if m := db.meetings[id]; m.Notice != models.NoticeNotAnnounced || m.Error != "" {
		t.Errorf("a failure must be shown: got %+v", m)
	}

	// The meeting ended during the announcement: nothing was recorded that may be kept.
	muted = false
	reset()
	poll("pause say write")
	state, events = "ended", `{"type":"recording_paused","created_at":"2026-12-30T10:00:05.5Z"}`
	poll("pause say write delete")
	if m := db.meetings[id]; m.Phase != models.MeetingFailed {
		t.Errorf("got %+v", m)
	}

	for name, want := range map[string]float64{"cut": 7.5, "whole": 0} {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			break
		}
		reset()
		t.Setenv("UPLOAD_DIR", t.TempDir())
		m := db.meetings[id]
		m.Title = name
		events = `{"type":"recording_paused","created_at":"2026-12-30T10:00:01Z"},{"type":"recording_resumed","created_at":"2026-12-30T10:00:09.5Z"}`
		if want > 0 {
			m.RecordFrom = &over
		} // otherwise the pause was not ours
		bot, err := attendee.GetBot("bot")
		if err != nil {
			t.Fatal(err)
		}
		saved := &recordingDb{}
		importer := NewServer("", saved)
		go func() { <-importer.NewTranscriptionCh }()
		if err := importer.importMeeting(&m, bot); err != nil {
			t.Fatal(err)
		}
		start := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC).Add(time.Duration(want * float64(time.Second)))
		if got := saved.saved; !got.RecordedAt.Equal(start) {
			t.Errorf("%v: starts at %v", name, got.RecordedAt)
		}
		files, _ := filepath.Glob(filepath.Join(os.Getenv("UPLOAD_DIR"), "*"))
		if len(files) != 1 {
			t.Fatal(files)
		}
		// 20 seconds with 192 kbit/s
		if info, _ := os.Stat(files[0]); math.Abs(float64(info.Size())/24000-(20-want)) > 0.3 {
			t.Errorf("%v: %v bytes are left", name, info.Size())
		}
	}

	for _, a := range announcement.All {
		_, mp3, _ := announcement.Get(a.Language)
		if mp3[0] != 'I' || announcement.Length(mp3) < 7*time.Second || announcement.Length(mp3) > 11*time.Second {
			t.Errorf("%v: takes %v", a.Language, announcement.Length(mp3))
		}
		if got := call("GET", "/api/announcements/"+a.Language, "", 200); len(got) < 10000 {
			t.Errorf("%v: got %v bytes", a.Language, len(got))
		}
	}
	call("GET", "/api/announcements/xx", "", 404)
}

func TestCutRecording(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	path := filepath.Join(t.TempDir(), "2026 – Über: uns #1.mp3")
	// Attendee's format. The first 6 seconds are loud, the other 4 are quiet.
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=440:duration=10",
		"-af", "volume=enable='gte(t,6)':volume=0", "-b:a", "192k", "-ac", "1", "file:"+path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	before, _ := os.Stat(path)
	if err := cutRecording(path, 6.5); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(path)
	if share := float64(after.Size()) / float64(before.Size()); share < 0.33 || share > 0.38 {
		t.Errorf("%v of the recording is left", share)
	}
	out, _ := exec.Command("ffmpeg", "-i", "file:"+path, "-af", "volumedetect", "-f", "null", "-").CombinedOutput()
	if !strings.Contains(string(out), "max_volume: -91.0 dB") {
		t.Errorf("the beginning is still there: %s", out)
	}
	if cutRecording(filepath.Join(t.TempDir(), "missing.mp3"), 1) == nil {
		t.Error("a failure must be reported")
	}
}
