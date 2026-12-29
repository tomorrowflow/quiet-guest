package glossary

import (
	"errors"
	"reflect"
	"testing"

	"codeberg.org/pluja/whishper/models"
)

func transcription(language string, texts ...string) *models.Transcription {
	t := &models.Transcription{Result: models.WhisperResult{Language: language}}
	for i, text := range texts {
		t.Result.Segments = append(t.Result.Segments, models.Segment{Start: float64(i * 10), Text: text})
	}
	return t
}

func words(suggestions []models.TermSuggestion) []string {
	list := []string{}
	for _, s := range suggestions {
		list = append(list, s.Word)
	}
	return list
}

func TestSuggest(t *testing.T) {
	terms := []models.GlossaryTerm{{Term: "Nordwynd AG", SoundsLike: []string{"Nortwynt"}}}
	tests := []struct {
		name, language, text string
		want                 []string
	}{
		{"unusual word", "de", "Wir haben mit Zorbix gesprochen.", []string{"Zorbix"}},
		{"in a hyphenated compound", "de", "Das Zorbix-Projekt beginnt.", []string{"Zorbix"}},
		{"never capitalized", "de", "Das war zorbix und gut.", []string{}},
		{"ordinary and compound words", "de", "Der Vertragsentwurf und die Projektleitersitzung sind große Themen.", []string{}},
		{"Swiss spelling", "de", "Die grosse Strasse ist gesperrt.", []string{}},
		{"English word in German", "de", "Das Meeting über Deployment ist morgen.", []string{}},
		{"known terms and misspellings", "de", "Nortwynt und Nordwynd liefern.", []string{}},
		{"ignored, speakers, digits, short", "de", "Blorfo, Quandrel, Xq und Zorb7 kommen.", []string{}},
		{"no compounds in English", "en", "We met Zorbix today.", []string{"Zorbix"}},
		{"no word list", "xx", "Zorbix", []string{}},
	}
	for _, test := range tests {
		tr := transcription(test.language, test.text)
		tr.SpeakerNames = map[string]string{"SPEAKER_00": "Anna Quandrel"}
		if got := words(Suggest(tr, terms, []string{"blorfo"})); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%v: got %q, want %q", test.name, got, test.want)
		}
	}
	for _, language := range []string{"de", "en", "es", "fr", "it", "pt"} {
		if !CanSuggest(language) {
			t.Errorf("no word list for %v", language)
		}
	}
}

func TestSuggestCountsAndLocates(t *testing.T) {
	tr := transcription("de", "Heute spricht Blorfo.", "Erst zorbix, dann Zorbix und noch einmal Zorbix.")
	tr.Result.Segments[1].Words = []models.Word{{Word: "Erst", Start: 10}, {Word: " zorbix,", Start: 11.5}}
	got := Suggest(tr, nil, nil)
	if !reflect.DeepEqual(words(got), []string{"Zorbix", "Blorfo"}) {
		t.Fatalf("got %+v", got)
	}
	if got[0].Count != 3 || got[0].Start != 11.5 || len(got[0].Excerpts) != 2 || got[1].Start != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestExcerpt(t *testing.T) {
	long := ""
	for i := 0; i < 60; i++ {
		long += "größer "
	}
	text := long + "Zorbix " + long
	got := excerpt(text, len(long), len(long)+6)
	if got[:len("… größer")] != "… größer" || got[len(got)-len("größer …"):] != "größer …" {
		t.Errorf("got %q", got)
	}
}

func TestAdvise(t *testing.T) {
	list := []models.TermSuggestion{{Word: "Alpha", Heard: "Alpha"}, {Word: "Beta", Heard: "Beta"}, {Word: "Gamma", Heard: "Gamma"}, {Word: "Delta", Heard: "Delta"}, {Word: "Zwe", Heard: "Zwe"}, {Word: "Klaudit", Heard: "Klaudit"}}
	tr := transcription("de")
	tr.TermAdvice = []models.TermAdvice{
		{Word: "alpha", Kind: models.TermOrdinary},
		{Word: "Gamma", Kind: models.TermName},
		{Word: "Delta", Kind: models.TermMisheard, Heard: "Van Delta", Correct: "Vandelta"},
		{Word: "Zwe", Kind: models.TermMisheard, Correct: "Zwei"},
		{Word: "Klaudit", Kind: models.TermMisheard, Correct: "Cloudit"},
	}
	Advise(tr, []models.GlossaryTerm{{Term: "cloudIT"}}, list)
	if got := words(list); !reflect.DeepEqual(got, []string{"Delta", "Klaudit", "Gamma", "Beta", "Alpha", "Zwe"}) {
		t.Errorf("got %q", got)
	}
	if list[0].Heard != "Van Delta" || list[0].Correct != "Vandelta" {
		t.Errorf("got %+v", list[0])
	}
	if list[1].Correct != "cloudIT" {
		t.Errorf("the glossary's spelling was not used: got %+v", list[1])
	}
}

func TestLearn(t *testing.T) {
	terms := []models.GlossaryTerm{{Term: "CloudIT", SoundsLike: []string{"Klaudit"}, Context: "product"}, {Term: "Anna"}}
	got, err := Learn(terms, "Claudit", "cloud-it")
	if err != nil || got.Term != "CloudIT" || got.Context != "product" || !reflect.DeepEqual(got.SoundsLike, []string{"Klaudit", "Claudit"}) {
		t.Errorf("existing term: got %+v, %v", got, err)
	}
	if len(terms[0].SoundsLike) != 1 {
		t.Error("the glossary passed in was changed")
	}
	got, err = Learn(terms, "Zorbiks", "Zorbix")
	if err != nil || got.ID.IsZero() || got.Term != "Zorbix" || !reflect.DeepEqual(got.SoundsLike, []string{"Zorbiks"}) {
		t.Errorf("new term: got %+v, %v", got, err)
	}
	got, err = Learn(terms, "Zorbix", "Zorbix")
	if err != nil || len(got.SoundsLike) != 0 {
		t.Errorf("correct spelling: got %+v, %v", got, err)
	}
	var problem *Problem
	if _, err = Learn(terms, "Klaudit", "Anna"); !errors.As(err, &problem) || problem.Code != ProblemTaken {
		t.Errorf("taken: got %v", err)
	}
	if _, err = Learn(terms, "Zorbix", " "); !errors.As(err, &problem) || problem.Code != ProblemEmpty {
		t.Errorf("empty: got %v", err)
	}
}

func TestIsCommon(t *testing.T) {
	for text, want := range map[string]bool{
		"Projektleiter": true, "Meeting": true, "ein großer Vertragsentwurf": true, "zu": true,
		"Zorbix": false, "mit Zorbix": false,
	} {
		if got := IsCommon("de", text); got != want {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
	if !IsCommon("xx", "Zorbix") {
		t.Error("a language without a list must count as common")
	}
}
