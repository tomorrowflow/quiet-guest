package summarize

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/goccy/go-json"

	"codeberg.org/pluja/whishper/models"
)

func meeting() *models.Transcription {
	t := &models.Transcription{SpeakerNames: map[string]string{"SPEAKER_00": "Anna", "SPEAKER_01": "Ben"}}
	t.Result.Language = "de"
	t.Result.Segments = []models.Segment{
		{Start: 0, Text: "Guten Morgen zusammen.", Speaker: "SPEAKER_00"},
		{Start: 5, Text: "Ich schicke euch bis Freitag das Angebot, ja?", Speaker: "SPEAKER_00"},
		{Start: 10, Text: "Super, dann buche ich den Raum für Montag.", Speaker: "SPEAKER_01"},
	}
	return t
}

func TestFind(t *testing.T) {
	tr := meeting()
	l := newLocator(tr, tr.Paragraphs())
	for _, c := range []struct {
		name, quote string
		paragraph   int
		start       float64
		found       bool
	}{
		{"exact, inside the paragraph", "schicke euch bis Freitag das Angebot", 1, 5, true},
		{"wrong paragraph is corrected", "dann buche ich den Raum", 1, 10, true},
		{"partly wrong quote", "Dann buche ich den Raum für Dienstag", 2, 10, true},
		{"invented quote", "wir kaufen morgen ein neues Haus", 2, 10, false},
		{"empty quote", "", 1, 0, false},
	} {
		start, found := l.find(c.quote, c.paragraph)
		if start == nil || *start != c.start || found != c.found {
			t.Errorf("%s: got %v %v", c.name, start, found)
		}
	}
	if start, found := l.find("gar nicht da", 99); start != nil || found {
		t.Error("unknown paragraph must have no start")
	}
}

func TestSpeakersReady(t *testing.T) {
	tr := meeting()
	if !tr.SpeakersReady() {
		t.Error("all speakers are named")
	}
	hash := tr.SummarySourceHash()
	delete(tr.SpeakerNames, "SPEAKER_01")
	if tr.SpeakersReady() {
		t.Error("SPEAKER_01 has no name")
	}
	if tr.SummarySourceHash() == hash {
		t.Error("renaming must change the source hash")
	}
	for i := range tr.Result.Segments {
		tr.Result.Segments[i].Speaker = ""
	}
	if tr.SpeakersReady() {
		t.Error("not diarized")
	}
}

// fakeModel answers every request with content and records the user messages.
func fakeModel(t *testing.T, content, reason string) *[]string {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []struct{ Content string }
		}
		json.Unmarshal(data, &req)
		seen = append(seen, req.Messages[1].Content)
		reply, _ := json.Marshal(object{"message": object{"content": content}, "done_reason": reason})
		w.Write(reply)
	}))
	t.Cleanup(server.Close)
	t.Setenv("OLLAMA_ENDPOINT", strings.TrimPrefix(server.URL, "http://"))
	t.Setenv("SUMMARY_MODEL", "test")
	return &seen
}

const answer = `{"overview":"o","topics":[{"title":"t","text":"x","quote":"","paragraph":1}],"decisions":[],
"actionItems":[{"kind":"topic","task":"Nur besprochen","owner":"","due":"","quote":"Guten Morgen zusammen","paragraph":1},{"kind":"promise","task":"Raum buchen","owner":"Ben","due":"","quote":"buche ich den Raum für Montag","paragraph":2},
{"kind":"request","task":"Haus kaufen","owner":"","due":"","quote":"ein Haus kaufen wir auch noch","paragraph":1}],"openQuestions":[]}`

func TestSummarize(t *testing.T) {
	seen := fakeModel(t, answer, "stop")
	s, err := Summarize(meeting())
	if err != nil {
		t.Fatal(err)
	}
	if len(*seen) != 2 || !strings.Contains((*seen)[0], "[2] Ben: Super") {
		t.Errorf("unexpected requests %q", *seen)
	}
	if len(s.ActionItems) != 2 || *s.ActionItems[0].Start != 10 || s.ActionItems[0].Quote == "" || s.ActionItems[1].Quote != "" {
		t.Errorf("unexpected items %+v", s.ActionItems)
	}
}

func TestLongTranscriptIsSplit(t *testing.T) {
	t.Setenv("SUMMARY_MAX_CONTEXT", "1")
	seen := fakeModel(t, answer, "stop")
	tr := meeting()
	for i := 0; i < 1000; i++ {
		tr.Result.Segments = append(tr.Result.Segments, models.Segment{Text: fmt.Sprintf("Satz %d %s", i, strings.Repeat("wort ", 10)), Speaker: "SPEAKER_00"})
	}
	s, err := Summarize(tr)
	if err != nil {
		t.Fatal(err)
	}
	// Both the summary and the tasks must cover the whole text, in one or more requests.
	var summaries, tasks []string
	for _, message := range *seen {
		if strings.Contains(message, "List the action items") {
			tasks = append(tasks, message)
		} else if strings.Contains(message, "Summarize the transcript") {
			summaries = append(summaries, message)
		}
	}
	for name, requests := range map[string][]string{"summary": summaries, "tasks": tasks} {
		joined := strings.Join(requests, "")
		if len(requests) < 2 || !strings.Contains(joined, "Satz 0 ") || !strings.Contains(joined, "Satz 999 ") {
			t.Errorf("%s: %d requests", name, len(requests))
		}
	}
	if len(s.Topics) != len(summaries) || len(*seen) != len(summaries)+len(tasks)+1 { // plus the overview
		t.Errorf("%d topics, %d requests", len(s.Topics), len(*seen))
	}
	if len(s.ActionItems) != 2 {
		t.Errorf("the same task from every section must be listed once, got %d", len(s.ActionItems))
	}
}

func TestCutOffAnswerIsAnError(t *testing.T) {
	fakeModel(t, answer, "length")
	if _, err := Summarize(meeting()); err == nil {
		t.Error("expected an error")
	}
}
