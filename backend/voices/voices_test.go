package voices

import (
	"fmt"
	"math"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

// at is a voice at an angle: the distance of two is 1 - cos of the angle between them.
func at(degrees, seconds float64) models.Voice {
	r := degrees * math.Pi / 180
	return models.Voice{Embedding: []float64{3 * math.Cos(r), 3 * math.Sin(r)}, Seconds: seconds}
}

func person(name string, samples ...models.Voice) models.KnownVoice {
	p := models.KnownVoice{ID: primitive.NewObjectID(), Name: name}
	for _, s := range samples {
		p.Samples = append(p.Samples, models.VoiceSample{TranscriptionID: primitive.NewObjectID(), Voice: s})
	}
	return p
}

func TestMatch(t *testing.T) {
	empty := models.Voice{Embedding: []float64{0, 0}, Seconds: 60}
	for name, test := range map[string]struct {
		voices       map[string]models.Voice
		known        []models.KnownVoice
		names, alike string
	}{
		"same":            {map[string]models.Voice{"A": at(20, 30)}, []models.KnownVoice{person("Ann", at(0, 30))}, "map[A:Ann]", "map[A:Ann]"},
		"too different":   {map[string]models.Voice{"A": at(55, 30)}, []models.KnownVoice{person("Ann", at(0, 30))}, "map[]", "map[]"},
		"any sample":      {map[string]models.Voice{"A": at(90, 30)}, []models.KnownVoice{person("Ann", at(0, 30), at(85, 30))}, "map[A:Ann]", "map[A:Ann]"},
		"between two":     {map[string]models.Voice{"A": at(20, 30)}, []models.KnownVoice{person("Ann", at(0, 30)), person("Ben", at(42, 30))}, "map[]", "map[]"},
		"clear lead":      {map[string]models.Voice{"A": at(5, 30)}, []models.KnownVoice{person("Ben", at(50, 30)), person("Ann", at(0, 30))}, "map[A:Ann]", "map[A:Ann]"},
		"too short":       {map[string]models.Voice{"A": at(0, 4)}, []models.KnownVoice{person("Ann", at(0, 30))}, "map[]", "map[]"},
		"name only once":  {map[string]models.Voice{"A": at(40, 30), "B": at(5, 30)}, []models.KnownVoice{person("Ann", at(0, 30))}, "map[B:Ann]", "map[A:Ann B:Ann]"},
		"empty voice":     {map[string]models.Voice{"A": empty}, []models.KnownVoice{person("Ann", at(0, 30))}, "map[]", "map[]"},
		"other model":     {map[string]models.Voice{"A": {Embedding: []float64{1, 0, 0}, Seconds: 30}}, []models.KnownVoice{person("Ann", at(0, 30))}, "map[]", "map[]"},
		"nobody is known": {map[string]models.Voice{"A": at(0, 30)}, nil, "map[]", "map[]"},
	} {
		names, alike := Match(&models.Transcription{ID: primitive.NewObjectID(), Voices: test.voices}, test.known)
		if fmt.Sprint(names) != test.names || fmt.Sprint(alike) != test.alike {
			t.Errorf("%v: got %v and %v", name, names, alike)
		}
	}
}

func TestLearn(t *testing.T) {
	tr := &models.Transcription{
		ID:           primitive.NewObjectID(),
		Voices:       map[string]models.Voice{"A": at(0, 30), "B": at(90, 30), "C": at(45, 19), "D": at(180, 60)},
		SpeakerNames: map[string]string{"A": "Ann", "B": " ben ", "C": "Short"},
	}
	ben := person("Ben", at(1, 1), at(2, 1), at(3, 1), at(4, 1), at(5, 1))
	save, remove := Learn(tr, []models.KnownVoice{ben})
	if len(save) != 2 || len(remove) != 0 || save[0].ID != ben.ID || save[0].Name != "ben" || save[1].Name != "Ann" || len(save[1].Samples) != 1 {
		t.Fatalf("got %+v, %v", save, remove)
	}
	if s := save[0].Samples; len(s) != maxSamples || s[0].Seconds != 1 || s[4].TranscriptionID != tr.ID {
		t.Errorf("got %+v", s)
	}
	if len(ben.Samples) != 5 || ben.Samples[4].Seconds != 1 {
		t.Error("changed its input")
	}
	// What was learned here must not confirm itself.
	if _, alike := Match(tr, save[1:]); len(alike) != 0 {
		t.Errorf("got %v", alike)
	}

	// A corrected name moves the sample, and Ann, who has no other, is gone.
	tr.SpeakerNames = map[string]string{"A": "Cleo", "B": "Ben"}
	again, remove := Learn(tr, save)
	if len(again) != 2 || again[0].Name != "Ben" || len(again[0].Samples) != maxSamples || again[1].Name != "Cleo" || len(remove) != 1 || remove[0] != save[1].ID {
		t.Errorf("got %+v, %v", again, remove)
	}
	if save, remove := Learn(&models.Transcription{ID: primitive.NewObjectID()}, again); len(save)+len(remove) != 0 {
		t.Error("changed voices without a reason")
	}
}

func TestJoin(t *testing.T) {
	all := map[string]models.Voice{"A": at(0, 30), "B": at(90, 10), "C": at(10, 5)}
	got := Join(all, []string{"B", "X"}, "A")
	if len(got) != 2 || got["A"].Seconds != 40 || len(all) != 3 {
		t.Fatalf("got %v", got)
	}
	if angle := math.Atan2(got["A"].Embedding[1], got["A"].Embedding[0]) * 180 / math.Pi; math.Abs(angle-18.43) > 0.1 {
		t.Errorf("got an angle of %v", angle)
	}
	if got := Join(all, []string{"B"}, "new"); got["new"].Seconds != 10 || len(got) != 3 {
		t.Errorf("got %v", got)
	}
}
