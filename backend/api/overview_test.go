package api

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/pluja/whishper/models"
)

type overviewDb struct {
	termsDb
	list []*models.Transcription
	err  error
}

func (d *overviewDb) EachSummary(found func(*models.Transcription)) error {
	for _, t := range d.list {
		found(t)
	}
	return d.err
}
func (d *overviewDb) GetAllTranscriptions() []*models.Transcription { return d.list }

func get(t *testing.T, s *Server, path string) (int, string) {
	t.Helper()
	res, err := s.Router.Test(httptest.NewRequest(http.MethodGet, path, nil))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

func TestTasksAndList(t *testing.T) {
	db := &overviewDb{list: []*models.Transcription{
		{FileName: "1_WHSHPR_Weekly.mp3", Status: models.TranscriptionStatusDone, Diarize: true, WordsCount: 1,
			SpeechIntervals: []models.SpeechInterval{{Name: "Mara"}},
			Result:          models.WhisperResult{Segments: []models.Segment{{Speaker: "SPEAKER_00", Text: "Hi"}}},
			Summary: &models.Summary{ID: "s1", Overview: "All fine.", ActionItems: []models.ActionItem{
				{Task: "Write", Owner: "Mara"}, {Task: "Read", Done: true},
			}}},
		{FileName: "2_WHSHPR_Memo.mp3", Status: models.TranscriptionStatusDone, WordsCount: 1, Summary: &models.Summary{ID: "s2"}},
	}}
	s := NewServer("", db)
	s.RegisterRoutes()

	status, body := get(t, s, "/api/tasks")
	if status != 200 || strings.Count(body, "summaryId") != 1 || !strings.Contains(body, `"summaryId":"s1"`) || !strings.Contains(body, `"task":"Read"`) {
		t.Errorf("tasks: got %v %v", status, body)
	}
	_, body = get(t, s, "/api/list-transcriptions")
	for _, want := range []string{`"meeting":true,"needsNames":true,"overview":"All fine.","openTasks":1`, `"meeting":false,"needsNames":false,"overview":"","openTasks":0`} {
		if !strings.Contains(body, want) {
			t.Errorf("list: %v is missing in %v", want, body)
		}
	}
	db.err = errors.New("down")
	if status, _ := get(t, s, "/api/tasks"); status != 500 {
		t.Errorf("got status %v without a database", status)
	}
}

func TestFolderSize(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "a"), make([]byte, 10), 0o644)
	os.WriteFile(filepath.Join(dir, "sub", "b"), make([]byte, 5), 0o644)
	if got := folderSize(dir); got != 15 {
		t.Errorf("got %v", got)
	}
	if got := folderSize(filepath.Join(dir, "missing")) + folderSize(""); got != 0 {
		t.Errorf("got %v for no folder", got)
	}
}
