package search

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"codeberg.org/pluja/whishper/models"
)

func TestTerms(t *testing.T) {
	for query, want := range map[string][]string{
		"Straße":          {"strasse"},
		"  Café  Müller ": {"cafe", "muller"},
		`"Phase  2" plan`: {"phase 2", "plan"},
		"„der Plan“ x":    {"der plan", "x"},
		`"noch offen`:     {"noch offen"},
		"Phase 2":         {"phase", "2"},
		"a":               nil,
		`""`:              nil,
		"":                nil,
		"l’eau":           {"l'eau"},
		"u\u0308ber":      {"uber"},
	} {
		if got := Terms(query); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %q, want %q", query, got, want)
		}
	}
}

func transcription() *models.Transcription {
	return &models.Transcription{
		SpeakerNames: map[string]string{"SPEAKER_02": "Ada", "SPEAKER_03": "Ada"},
		Result: models.WhisperResult{Segments: []models.Segment{
			{Start: 0, Speaker: "SPEAKER_00", Text: " Die Straße ist"},
			{Start: 2, Speaker: "SPEAKER_00", Text: " gesperrt."},
			{Start: 3, Speaker: "SPEAKER_00", Text: " "},
			{Start: 4, Speaker: "SPEAKER_02", Text: " Welche STRASSE?"},
			{Start: 6, Speaker: "SPEAKER_03", Text: " Die am Café."},
			{Start: 8, Text: " Ohne Namen"},
			{Start: 9, Text: " gesagt."},
		}},
	}
}

func TestFind(t *testing.T) {
	tests := []struct {
		query  string
		starts []float64
	}{
		{"strasse", []float64{0, 4}},
		{`"ist gesperrt"`, []float64{0}}, // across segments
		{"gesperrt", []float64{2}},       // the segment, not the paragraph
		{"cafe straße", []float64{4}},    // two labels with the same name
		{`"cafe straße"`, nil},           // not in this order
		{"namen gesagt", nil},            // unknown speakers are not joined
		{"gesperrt welche", nil},         // different speakers
		{"zorbix", nil},
	}
	for _, test := range tests {
		var starts []float64
		if result := Find(transcription(), Terms(test.query)); result != nil {
			for _, p := range result.Passages {
				starts = append(starts, p.Start)
			}
		}
		if !reflect.DeepEqual(starts, test.starts) {
			t.Errorf("%v: got %v, want %v", test.query, starts, test.starts)
		}
	}
	p := Find(transcription(), Terms("cafe")).Passages[0]
	if p.Speaker != "Ada" || p.Text != "Welche STRASSE? Die am Café." {
		t.Errorf("got %+v", p)
	}
}

func TestExcerpt(t *testing.T) {
	filler := strings.Repeat("wörtlich ", 100)
	d := &models.Transcription{Result: models.WhisperResult{Segments: []models.Segment{
		{Text: "Plan " + filler + "Plan Zorbix " + filler}, {Text: filler + "zorbix"}, {Text: "zorbix"}, {Text: "zorbix"},
	}}}
	result := Find(d, Terms("plan zorbix"))
	text := result.Passages[0].Text
	if !strings.HasPrefix(text, "… wörtlich ") || !strings.HasSuffix(text, " wörtlich …") || !strings.Contains(text, "Plan Zorbix") || len(text) > 300 {
		t.Errorf("got %q", text)
	}
	result = Find(d, Terms("zorbix"))
	if result.Count != 4 || len(result.Passages) != maxPassages || !strings.HasSuffix(result.Passages[1].Text, " zorbix") {
		t.Errorf("got %+v", result)
	}
	long := strings.Repeat("ä", 500)
	if got := excerpt(long+" x", 2, 4); got != long+" …" && got != long+" x" {
		t.Errorf("cut inside a word: %q", got)
	}
}

func BenchmarkFind(b *testing.B) {
	d := &models.Transcription{}
	for i := range 1200 {
		d.Result.Segments = append(d.Result.Segments, models.Segment{Speaker: fmt.Sprint(i / 8 % 3), Text: " Das ist für die Lösung ein ganz normaler Satz über das Projekt."})
	}
	for range b.N {
		Find(d, []string{"zorbix"})
	}
}
