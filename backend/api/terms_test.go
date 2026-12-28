package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-json"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

// termsDb adds one transcription and the ignored words to the glossary in memory.
type termsDb struct {
	glossaryDb
	transcription models.Transcription
	ignored       map[string]bool
}

func (d *termsDb) GetTranscription(id string) *models.Transcription {
	if id != "known" {
		return nil
	}
	t := d.transcription
	return &t
}

func (d *termsDb) GetIgnoredWords() ([]string, error) {
	words := []string{}
	for w := range d.ignored {
		words = append(words, w)
	}
	return words, nil
}

func (d *termsDb) IgnoreWord(w string) error   { d.ignored[w] = true; return nil }
func (d *termsDb) UnignoreWord(w string) error { delete(d.ignored, w); return nil }
func (d *termsDb) UpdateTermAdvice(_ string, advice []models.TermAdvice) error {
	d.transcription.TermAdvice = advice
	return nil
}

func TestTermRoutes(t *testing.T) {
	asked := ""
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = string(body)
		answer, _ := json.Marshal(`{"words":[{"number":1,"kind":"misheard","heard":"Zorbix","correct":"Zorbyx"},{"number":2,"kind":"ordinary","heard":"Blorfo","correct":"ignored"}]}`)
		w.Write([]byte(`{"message":{"content":` + string(answer) + `}}`))
	}))
	defer model.Close()

	db := &termsDb{
		glossaryDb: glossaryDb{terms: map[primitive.ObjectID]models.GlossaryTerm{}},
		ignored:    map[string]bool{},
	}
	db.transcription.Status = models.TranscriptionStatusDone
	db.transcription.SpeakerNames = map[string]string{"SPEAKER_00": "Anna"}
	db.transcription.Result = models.WhisperResult{Language: "de", Segments: []models.Segment{
		{Text: "Heute hat Zorbix mit Blorfo gesprochen."}, {Text: "Dann kam Zorbix wieder."},
	}}
	s := NewServer("", db)
	s.RegisterRoutes()
	call := func(method, path, body string, status int) string {
		t.Helper()
		response, err := s.Router.Test(httptest.NewRequest(method, path, strings.NewReader(body)))
		if err != nil {
			t.Fatal(err)
		}
		text, _ := io.ReadAll(response.Body)
		if response.StatusCode != status {
			t.Fatalf("%v %v: got status %v (%s), want %v", method, path, response.StatusCode, text, status)
		}
		return string(text)
	}
	type answer struct {
		Supported, Enabled, Running bool
		Error                       string
		Suggestions                 []models.TermSuggestion
	}
	get := func() (a answer) {
		t.Helper()
		json.Unmarshal([]byte(call("GET", "/api/transcriptions/known/terms", "", http.StatusOK)), &a)
		return a
	}

	t.Setenv("SUMMARY_MODEL", "")
	if a := get(); a.Enabled || !a.Supported || len(a.Suggestions) != 2 || a.Suggestions[0].Count != 2 {
		t.Fatalf("without a model: got %+v", a)
	}
	call("GET", "/api/transcriptions/other/terms", "", http.StatusNotFound)
	call("POST", "/api/transcriptions/known/terms/check", "", http.StatusServiceUnavailable)

	t.Setenv("OLLAMA_ENDPOINT", strings.TrimPrefix(model.URL, "http://"))
	t.Setenv("SUMMARY_MODEL", "test")
	call("POST", "/api/transcriptions/known/terms/check", "", http.StatusAccepted)
	a := get()
	for i := 0; i < 100 && a.Running; i++ {
		time.Sleep(20 * time.Millisecond)
		a = get()
	}
	if a.Error != "" || a.Suggestions[0].Correct != "Zorbyx" || a.Suggestions[1].Kind != models.TermOrdinary || a.Suggestions[1].Correct != "" {
		t.Fatalf("with a model: got %+v", a)
	}
	if !strings.Contains(asked, "Anna (speaker)") {
		t.Error("the model was not told the speakers")
	}

	call("POST", "/api/glossary/ignore", `{"word":"Blorfo"}`, http.StatusNoContent)
	if a := get(); len(a.Suggestions) != 1 {
		t.Errorf("after ignoring: got %+v", a.Suggestions)
	}
	call("POST", "/api/glossary/unignore", `{"word":"Blorfo"}`, http.StatusNoContent)
	call("POST", "/api/glossary/ignore", `{"word":"-"}`, http.StatusBadRequest)

	call("POST", "/api/glossary/learn", `{"heard":"Zorbix","term":""}`, http.StatusBadRequest)
	if got := call("POST", "/api/glossary/learn", `{"heard":"Zorbix","term":"Zorbyx"}`, http.StatusOK); !strings.Contains(got, `"soundsLike":["Zorbix"]`) {
		t.Errorf("got %v", got)
	}
	call("POST", "/api/glossary/learn", `{"heard":"Zorbiks","term":"Zorbyx"}`, http.StatusOK)
	if len(db.terms) != 1 {
		t.Errorf("got %+v", db.terms)
	}
	if a := get(); len(a.Suggestions) != 1 || a.Suggestions[0].Word != "Blorfo" {
		t.Errorf("after learning: got %+v", a.Suggestions)
	}
}
