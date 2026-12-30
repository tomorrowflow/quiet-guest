package api

import (
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

type voicesDb struct {
	termsDb
	tr       *models.Transcription
	settings models.VoiceSettings
	known    []models.KnownVoice
	forgot   []string
}

func (d *voicesDb) GetTranscription(string) *models.Transcription   { return d.tr }
func (d *voicesDb) GetVoiceSettings() (models.VoiceSettings, error) { return d.settings, nil }
func (d *voicesDb) SaveVoiceSettings(s models.VoiceSettings) error  { d.settings = s; return nil }
func (d *voicesDb) GetKnownVoices() ([]models.KnownVoice, error)    { return d.known, nil }
func (d *voicesDb) ForgetVoice(name string) error                   { d.forgot = append(d.forgot, name); return nil }
func (d *voicesDb) ForgetAllVoices() error                          { d.known = nil; return nil }
func (d *voicesDb) UpdateVoices(_ string, v map[string]models.Voice) error {
	d.tr.Voices = v
	return nil
}

func (d *voicesDb) UpdateSpeakerNames(_ string, names map[string]string) (*models.Transcription, error) {
	d.tr.SpeakerNames = names
	return d.tr, nil
}

func (d *voicesDb) UpdateSegmentSpeakers(string, map[string]string) (*models.Transcription, error) {
	d.tr.Result.Segments[1].Speaker = "SPEAKER_00"
	return d.tr, nil
}

func (d *voicesDb) SaveKnownVoice(v models.KnownVoice) error {
	d.DeleteKnownVoice(v.ID)
	d.known = append(d.known, v)
	return nil
}

func (d *voicesDb) DeleteKnownVoice(id primitive.ObjectID) error {
	d.known = slices.DeleteFunc(d.known, func(v models.KnownVoice) bool { return v.ID == id })
	return nil
}

func TestVoices(t *testing.T) {
	db := &voicesDb{tr: &models.Transcription{
		ID: primitive.NewObjectID(),
		Result: models.WhisperResult{Segments: []models.Segment{
			{Speaker: "SPEAKER_00"}, {Speaker: "SPEAKER_01"},
		}},
		Voices: map[string]models.Voice{
			"SPEAKER_00": {Embedding: []float64{1, 0}, Seconds: 30},
			"SPEAKER_01": {Embedding: []float64{0, 1}, Seconds: 30},
		},
	}}
	s := NewServer("", db)
	s.RegisterRoutes()
	call := func(method, path, body string, status int, want string) {
		t.Helper()
		res, err := s.Router.Test(httptest.NewRequest(method, path, strings.NewReader(body)))
		if err != nil {
			t.Fatal(err)
		}
		answer, _ := io.ReadAll(res.Body)
		if res.StatusCode != status || !strings.Contains(string(answer), want) {
			t.Fatalf("%v %v: got %v %s, want %v %v", method, path, res.StatusCode, answer, status, want)
		}
		if strings.Contains(string(answer), "embedding") {
			t.Errorf("%v %v sends fingerprints", method, path)
		}
	}
	const speakers = "/api/transcriptions/x/speakers"

	call("PUT", speakers, `{"SPEAKER_00":"Ann"}`, 200, "Ann")
	call("GET", "/api/voices", "", 200, `{"enabled":false,"voices":[]}`) // off by default

	call("PUT", "/api/voices/settings", `{"enabled":true}`, 200, `"enabled":true`)
	call("PUT", speakers, `{"SPEAKER_00":"ben","SPEAKER_01":"Ann"}`, 200, "ben")
	call("GET", "/api/voices", "", 200, `"name":"Ann","recordings":1`)
	call("PUT", speakers, `{"SPEAKER_00":"Ben","SPEAKER_01":"Cleo"}`, 200, "Cleo")
	if len(db.known) != 2 {
		t.Fatalf("a corrected name must be forgotten: got %+v", db.known)
	}

	call("POST", "/api/transcriptions/x/merge-speakers", `{"from":["SPEAKER_01"],"into":"SPEAKER_00"}`, 200, "Ben")
	if len(db.known) != 1 || db.known[0].Name != "Ben" || db.known[0].Samples[0].Seconds != 60 || len(db.tr.Voices) != 1 {
		t.Fatalf("got %+v", db.known)
	}

	call("DELETE", "/api/voices/nobody", "", 404, "")
	call("DELETE", "/api/voices/"+db.known[0].ID.Hex(), "", 200, `"voices":[]`)
	if strings.Join(db.forgot, " ") != "Ben" {
		t.Errorf("forgot %v", db.forgot)
	}
	call("PUT", speakers, `{"SPEAKER_00":"Ben"}`, 200, "Ben")
	call("DELETE", "/api/voices", "", 200, `{"enabled":true,"voices":[]}`)
}
