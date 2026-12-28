package attendee

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"codeberg.org/pluja/whishper/models"
)

const start = int64(1_700_000_000_000)

func serve(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("ATTENDEE_URL", server.URL+"/")
	t.Setenv("ATTENDEE_API_KEY", "secret")
	return server
}

func TestSpeechIntervals(t *testing.T) {
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token secret" || r.URL.Path != "/api/v1/bots/bot_1/participant_events" {
			t.Errorf("unexpected request %v", r.URL)
		}
		e := func(name, kind string, at int64) string {
			return fmt.Sprintf(`{"participant_name":%q,"participant_uuid":%q,"event_type":%q,"timestamp_ms":%d}`, name, name, kind, start+at)
		}
		if r.URL.Query().Get("cursor") == "" {
			fmt.Fprintf(w, `{"next":"http://elsewhere.example/api?cursor=2","results":[%s,%s,%s]}`,
				e("Anna", "join", -5000), e("Anna", "speech_start", 1000), e("Ben", "speech_start", 3000))
			return
		}
		fmt.Fprintf(w, `{"next":null,"results":[%s,%s,%s,%s]}`,
			e("Anna", "speech_stop", 4000), e("Anna", "speech_start", 6000), e("Ben", "leave", 5000), e("Cleo", "leave", 9000))
	})
	got, err := SpeechIntervals("bot_1", start)
	if err != nil {
		t.Fatal(err)
	}
	want := []models.SpeechInterval{{Name: "Anna", Start: 1, End: 4}, {Name: "Ben", Start: 3, End: 5}, {Name: "Anna", Start: 6, End: 9}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v", got)
	}
}

func TestDownload(t *testing.T) {
	var server *httptest.Server
	server = serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/bots/ok/recording":
			fmt.Fprintf(w, `{"url":"%s/file","start_timestamp_ms":%d}`, server.URL, start)
		case "/file":
			if r.Header.Get("Authorization") != "" {
				t.Error("the API key must not be sent to the storage")
			}
			w.Write([]byte("sound"))
		default:
			http.Error(w, `{"error":"No recording found for bot"}`, http.StatusNotFound)
		}
	})
	path := filepath.Join(t.TempDir(), "a.mp3")
	at, err := Download("ok", path)
	data, _ := os.ReadFile(path)
	if err != nil || at != start || string(data) != "sound" {
		t.Errorf("got %v %v %q", at, err, data)
	}
	if _, err := Download("none", path); err != ErrNotFound {
		t.Errorf("got %v", err)
	}
}

func TestSuggestSpeakerNames(t *testing.T) {
	tr := models.Transcription{SpeechIntervals: []models.SpeechInterval{
		{Name: "Anna", Start: 0, End: 10}, {Name: "Ben", Start: 9, End: 20}, {Name: "Anna", Start: 30, End: 35}, {Name: "Ben", Start: 30, End: 35},
	}}
	tr.Result.Segments = []models.Segment{
		{Start: 0, End: 10, Speaker: "SPEAKER_00"}, {Start: 10, End: 20, Speaker: "SPEAKER_01"},
		{Start: 30, End: 35, Speaker: "SPEAKER_02"}, // both at once
		{Start: 19, End: 20, Speaker: "SPEAKER_03"}, // too short
		{Start: 50, End: 60, Speaker: "SPEAKER_04"}, // nobody reported
		{Start: 5, End: 9},
	}
	if got := fmt.Sprint(tr.SuggestSpeakerNames()); got != "map[SPEAKER_00:Anna SPEAKER_01:Ben]" {
		t.Error(got)
	}
}
