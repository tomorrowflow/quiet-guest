package api

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/mongo"

	"codeberg.org/pluja/whishper/models"
)

// recordingDb refuses a second transcription with the same ID, like MongoDB. With
// `hidden`, the first one is only found after that: two requests at the same time.
type recordingDb struct {
	termsDb
	saved  *models.Transcription
	hidden bool
}

func (d *recordingDb) GetTranscription(id string) *models.Transcription {
	if d.hidden || d.saved == nil || d.saved.ID.Hex() != id {
		d.hidden = false
		return nil
	}
	return d.saved
}

func (d *recordingDb) NewTranscription(t *models.Transcription) (*models.Transcription, error) {
	if d.saved != nil && d.saved.ID == t.ID {
		return nil, mongo.WriteException{WriteErrors: mongo.WriteErrors{{Code: 11000}}}
	}
	d.saved = t
	return t, nil
}

func TestPostRecording(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	db := &recordingDb{}
	s := NewServer("", db)
	s.RegisterRoutes()
	go func() {
		for range s.NewTranscriptionCh {
		}
	}()

	const id = "6b3374380000000000000001"
	post := func(id, recordedAt string) (int, string) {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for name, value := range map[string]string{
			"id": id, "recordedAt": recordedAt, "title": "Plan: A/B 50%", "language": "de", "modelSize": "small", "diarize": "true",
		} {
			form.WriteField(name, value)
		}
		file, _ := form.CreateFormFile("file", "recording.m4a")
		file.Write([]byte("sound"))
		form.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/transcriptions", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		res, err := s.Router.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		answer, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(answer)
	}
	files := func() []string {
		entries, _ := os.ReadDir(dir)
		names := []string{}
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return names
	}

	for name, test := range map[string][2]string{"id": {"nonsense", ""}, "time": {id, "yesterday"}} {
		if status, _ := post(test[0], test[1]); status != 400 {
			t.Errorf("wrong %v: got status %v", name, status)
		}
	}
	if len(files()) != 0 {
		t.Errorf("a refused recording left %v", files())
	}

	status, body := post(id, "2026-12-29T10:00:00Z")
	if status != 200 || !strings.Contains(body, `"id":"`+id+`"`) || !strings.Contains(body, `"recordedAt":"2026-12-29T10:00:00Z"`) {
		t.Fatalf("got %v %v", status, body)
	}
	if got := files(); len(got) != 1 || !strings.HasSuffix(got[0], "_WHSHPR_Plan A B 50.m4a") {
		t.Errorf("got files %v", got)
	}

	// The answer got lost, or both arrive at once: still one recording and one file.
	for _, hidden := range []bool{false, true} {
		db.hidden = hidden
		status, body = post(id, "2026-12-29T10:00:00Z")
		if status != 200 || !strings.Contains(body, `"id":"`+id+`"`) || len(files()) != 1 {
			t.Errorf("sent again (hidden %v): got %v, files %v", hidden, status, files())
		}
	}
}
