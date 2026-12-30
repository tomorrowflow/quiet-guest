package api

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/goccy/go-json"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/attendee"
	"codeberg.org/pluja/whishper/models"
)

func TestPicture(t *testing.T) {
	type botImage struct{ Type, Data string }
	sent := map[string]botImage{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Image botImage `json:"bot_image"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		sent[r.Method+" "+r.URL.Path] = body.Image
		if r.URL.Path == "/api/v1/bots/late" {
			w.WriteHeader(http.StatusBadRequest) // it joined a moment ago
			return
		}
		io.WriteString(w, `{"id":"new","state":"joining"}`)
	}))
	defer server.Close()
	t.Setenv("ATTENDEE_URL", server.URL)
	t.Setenv("ATTENDEE_API_KEY", "key")

	db := &calendarDb{meetings: map[primitive.ObjectID]models.Meeting{}}
	for bot, phase := range map[string]string{"planned": models.MeetingScheduled, "late": models.MeetingScheduled, "running": models.MeetingRecording} {
		id := primitive.NewObjectID()
		db.meetings[id] = models.Meeting{ID: id, BotID: bot, Phase: phase}
	}
	s := NewServer("", db)
	s.RegisterRoutes()
	call := func(method, path string, body []byte, status int) []byte {
		t.Helper()
		response, err := s.Router.Test(httptest.NewRequest(method, path, bytes.NewReader(body)))
		if err != nil {
			t.Fatal(err)
		}
		answer, _ := io.ReadAll(response.Body)
		if response.StatusCode != status {
			t.Fatalf("%v %v: got %v (%s), want %v", method, path, response.StatusCode, answer, status)
		}
		return answer
	}
	draw := func(width, height int) []byte {
		var data bytes.Buffer
		jpeg.Encode(&data, image.NewGray(image.Rect(0, 0, width, height)), nil)
		return data.Bytes()
	}
	const path = "/api/meeting-picture"

	if !bytes.Equal(call("GET", path, nil, 200), attendee.StandardPicture) {
		t.Error("the standard picture is not the first one")
	}
	if size, err := png.DecodeConfig(bytes.NewReader(attendee.StandardPicture)); err != nil || size.Width != attendee.PictureWidth || size.Height != attendee.PictureHeight {
		t.Error("the standard picture has the wrong size", size, err)
	}
	own := draw(attendee.PictureWidth, attendee.PictureHeight)
	call("PUT", path, []byte("<svg></svg>"), 400)
	call("PUT", path, draw(640, 640), 400)
	call("PUT", path, own[:len(own)/2], 400)
	call("PUT", path, make([]byte, maxPicture+1), 413)
	if db.picture != nil || len(sent) > 0 {
		t.Fatal("a wrong picture was used")
	}

	call("PUT", path, own, 204)
	if !bytes.Equal(call("GET", path, nil, 200), own) {
		t.Error("the picture was not saved")
	}
	want := botImage{"image/jpeg", base64.StdEncoding.EncodeToString(own)}
	if len(sent) != 2 || sent["PATCH /api/v1/bots/planned"] != want {
		t.Errorf("the scheduled bots did not get it: %v requests", len(sent))
	}
	if !bytes.Contains(call("GET", "/api/meetings/settings", nil, 200), []byte(`"ownPicture":true`)) {
		t.Error("the settings do not mention it")
	}
	if _, err := attendee.CreateBot("https://meet.google.com/a", "Bot", s.botPicture(), nil, ""); err != nil || sent["POST /api/v1/bots"] != want {
		t.Error("a new bot does not get it", err)
	}

	call("DELETE", path, nil, 204)
	if sent["PATCH /api/v1/bots/planned"].Type != "image/png" || !bytes.Equal(call("GET", path, nil, 200), attendee.StandardPicture) {
		t.Error("the standard picture did not come back")
	}
}
