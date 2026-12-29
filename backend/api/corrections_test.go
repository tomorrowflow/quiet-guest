package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"codeberg.org/pluja/whishper/models"
)

func (d *termsDb) UpdateSegmentTexts(_ string, changes []models.SegmentChange, fullText string) (bool, error) {
	for _, change := range changes {
		segment := &d.transcription.Result.Segments[change.Index]
		segment.Text, segment.Corrections = change.Text, change.Corrections
	}
	d.transcription.Result.Text = fullText
	return true, nil
}

func TestUpdateSegmentTexts(t *testing.T) {
	fresh := func() *termsDb {
		db := &termsDb{}
		db.transcription.Result = models.WhisperResult{Language: "de", Segments: []models.Segment{
			{Start: 0, Text: " Mit Zorbiks."}, {Start: 5.25, Text: " Und Blorfo."},
		}}
		return db
	}
	tests := []struct {
		name, body string
		status     int
		text       string // the full text afterwards, "" if nothing may change
	}{
		{"one segment", `[{"index":0,"start":0,"was":" Mit Zorbiks.","text":" Mit Zorbix.","corrections":[{"from":"Zorbiks","to":"Zorbix","start":5}]}]`, 200, "Mit Zorbix. Und Blorfo."},
		{"rounded start", `[{"index":1,"start":5.2500001,"was":" Und Blorfo.","text":""}]`, 200, "Mit Zorbiks."},
		{"other text", `[{"index":0,"start":0,"was":" Mit Zorbix.","text":"x"}]`, 409, ""},
		{"other start", `[{"index":1,"start":6,"was":" Und Blorfo.","text":"x"}]`, 409, ""},
		{"one of two is outdated", `[{"index":0,"start":0,"was":" Mit Zorbiks.","text":"x"},{"index":1,"start":5.25,"was":"?","text":"x"}]`, 409, ""},
		{"no such segment", `[{"index":2,"start":0,"was":"","text":"x"}]`, 409, ""},
		{"negative index", `[{"index":-1,"start":0,"was":"","text":"x"}]`, 409, ""},
		{"same segment twice", `[{"index":0,"start":0,"was":" Mit Zorbiks.","text":"x"},{"index":0,"start":0,"was":"x","text":"y"}]`, 400, ""},
		{"nothing", `[]`, 400, ""},
	}
	for _, test := range tests {
		db := fresh()
		s := NewServer("", db)
		s.RegisterRoutes()
		response, err := s.Router.Test(httptest.NewRequest(http.MethodPut, "/api/transcriptions/known/segment-texts", strings.NewReader(test.body)))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		if response.StatusCode != test.status || db.transcription.Result.Text != test.text {
			t.Errorf("%v: got %v, %q (%s)", test.name, response.StatusCode, db.transcription.Result.Text, body)
		}
	}
}
