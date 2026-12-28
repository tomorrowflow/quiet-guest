package summarize

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"codeberg.org/pluja/whishper/models"
)

func TestCheckTerms(t *testing.T) {
	seen := fakeModel(t, `{"words":[
{"number":1,"kind":"misheard","heard":"Van Zorbix","correct":" Vanzorbyx "},
{"number":1,"kind":"ordinary","heard":"","correct":""},
{"number":9,"kind":"name","heard":"","correct":""}]}`, "stop")
	got, err := CheckTerms([]models.TermSuggestion{
		{Word: "Zorbix", Excerpts: []string{"mit Van Zorbix geredet"}}, {Word: "Blorfo"},
	}, []string{"Vanzorbyx (company)"})
	want := []models.TermAdvice{
		{Word: "Zorbix", Kind: models.TermMisheard, Heard: "Van Zorbix", Correct: "Vanzorbyx"},
		{Word: "Blorfo", Kind: models.TermName}, // skipped by the model
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	if request := (*seen)[0]; !strings.Contains(request, "- Vanzorbyx (company)") || !strings.Contains(request, "passage: mit Van Zorbix geredet") {
		t.Errorf("unexpected request %q", request)
	}
}

func TestManyTermsAreSplit(t *testing.T) {
	seen := fakeModel(t, `{"words":[]}`, "stop")
	list := make([]models.TermSuggestion, termsPerRequest+1)
	for i := range list {
		list[i].Word = fmt.Sprintf("Word%d", i)
	}
	got, err := CheckTerms(list, nil)
	if err != nil || len(got) != len(list) || len(*seen) != 2 {
		t.Errorf("got %d answers in %d requests, %v", len(got), len(*seen), err)
	}
}

func TestHeardIn(t *testing.T) {
	s := models.TermSuggestion{Word: "Zorbix", Excerpts: []string{"mit Van Zorbix geredet"}}
	for heard, want := range map[string]string{
		"Van Zorbix":                      "Van Zorbix",
		"Zorbix":                          "", // the word itself needs no mention
		"Von Zorbix":                      "", // not in the text
		"mit Van":                         "", // another word
		"und dann mit Van Zorbix geredet": "", // a whole passage
	} {
		if got := heardIn(s, heard); got != want {
			t.Errorf("%q: got %q, want %q", heard, got, want)
		}
	}
}
