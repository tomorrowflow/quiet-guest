package database

import (
	"fmt"
	"os"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

func TestMergeNames(t *testing.T) {
	platform := map[string]string{"A": "Ann", "B": "Room", "C": "Room"}
	got := mergeNames(platform, map[string]string{"A": "Ben", "B": "Cleo", "D": "Dan"})
	if fmt.Sprint(got) != "map[A:Ann B:Cleo C:Room D:Dan]" {
		t.Errorf("got %v", got)
	}
}

// Needs an empty MongoDB, see TestCalendar.
func TestVoices(t *testing.T) {
	if os.Getenv("TEST_DB_ENDPOINT") == "" {
		t.Skip("TEST_DB_ENDPOINT is not set")
	}
	t.Setenv("DB_ENDPOINT", os.Getenv("TEST_DB_ENDPOINT"))
	db := NewMongoDb()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	voice := func(x, y float64) models.Voice {
		return models.Voice{Embedding: []float64{x, y}, Seconds: 30}
	}
	tr := &models.Transcription{
		ID: primitive.NewObjectID(), Status: models.TranscriptionStatusDone, FileName: "a",
		SpeakerNames: map[string]string{"SPEAKER_01": " ANN "},
	}
	_, err := db.NewTranscription(tr)
	ok(err)
	id := tr.ID.Hex()
	defer db.DeleteTranscription(id)
	all := map[string]models.Voice{"SPEAKER_00": voice(1, 0), "SPEAKER_01": voice(0, 1)}
	ok(db.UpdateVoices(id, all))
	ann := models.KnownVoice{ID: primitive.NewObjectID(), Name: "Ann", Samples: []models.VoiceSample{{TranscriptionID: primitive.NewObjectID(), Voice: voice(1, 0.1)}}}
	ok(db.SaveKnownVoice(ann))
	ok(db.SaveKnownVoice(ann))

	check := func(voices int, suggested string) *models.Transcription {
		t.Helper()
		got := db.GetTranscription(id)
		if len(got.Voices) != voices || fmt.Sprint(got.SuggestedNames) != suggested || fmt.Sprint(got.VoiceNames) != suggested {
			t.Errorf("got %v, %v, %v", got.Voices, got.SuggestedNames, got.VoiceNames)
		}
		return got
	}
	check(2, "map[]") // off by default
	ok(db.SaveVoiceSettings(models.VoiceSettings{Enabled: true}))
	loaded := check(2, "map[SPEAKER_00:Ann]")

	ok(db.ForgetVoice("Ann")) // in the recording, only the second speaker has this name
	check(1, "map[SPEAKER_00:Ann]")
	loaded.FileName = "b"
	_, err = db.UpdateTranscription(loaded) // an older copy must not bring it back
	ok(err)
	if got := check(1, "map[SPEAKER_00:Ann]"); got.FileName != "b" {
		t.Error("not saved")
	}
	ok(db.ForgetAllVoices())
	check(0, "map[]")
	if known, err := db.GetKnownVoices(); len(known) != 0 || err != nil {
		t.Errorf("got %v, %v", known, err)
	}
	ok(db.SaveVoiceSettings(models.VoiceSettings{}))
}
