package api

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"codeberg.org/pluja/whishper/models"
)

type searchDb struct {
	termsDb
	err error
}

func (d *searchDb) EachTranscript(found func(*models.Transcription)) error {
	found(&d.transcription)
	return d.err
}

func TestSearch(t *testing.T) {
	db := &searchDb{}
	db.transcription.Result.Segments = []models.Segment{{Start: 1.5, Speaker: "SPEAKER_00", Text: " Zorbix für alle."}}
	hit := `[{"id":"000000000000000000000000","count":1,"passages":[{"start":1.5,"speaker":"Speaker 1","label":"SPEAKER_00","text":"Zorbix für alle."}]}]`
	for _, test := range []struct {
		query  string
		err    error
		status int
		body   string
	}{
		{"FÜR zorb", nil, 200, hit},
		{"blorfo", nil, 200, "[]"},
		{"z", nil, 200, "[]"},
		{"zorbix", errors.New("down"), 500, ""},
	} {
		db.err = test.err
		s := NewServer("", db)
		s.RegisterRoutes()
		response, err := s.Router.Test(httptest.NewRequest(http.MethodGet, "/api/search?q="+url.QueryEscape(test.query), nil))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		if response.StatusCode != test.status || test.status == 200 && string(body) != test.body {
			t.Errorf("%v: got %v %s", test.query, response.StatusCode, body)
		}
	}
}
