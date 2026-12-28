package glossary

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

func code(err error) string {
	var problem *Problem
	if errors.As(err, &problem) {
		return problem.Code
	}
	return ""
}

func TestClean(t *testing.T) {
	got, err := Clean(models.GlossaryTerm{Term: " Nordwind  AG ", SoundsLike: []string{"", " Nord Wint", "Nord Wint", "Nordwind AG"}})
	if err != nil || got.Term != "Nordwind AG" || !reflect.DeepEqual(got.SoundsLike, []string{"Nord Wint"}) {
		t.Errorf("got %+v, %v", got, err)
	}
	for want, term := range map[string]models.GlossaryTerm{
		ProblemEmpty:  {Term: " "},
		ProblemPipe:   {Term: "a|b"},
		ProblemLength: {Term: "Anna", SoundsLike: []string{"A."}},
	} {
		if _, err := Clean(term); code(err) != want {
			t.Errorf("%+v: got %v, want %v", term, err, want)
		}
	}
	if _, err := Clean(models.GlossaryTerm{Term: strings.Repeat("ä", maxLength+1)}); code(err) != ProblemLength {
		t.Errorf("got %v", err)
	}
}

func TestCheck(t *testing.T) {
	if err := Check(terms); err != nil {
		t.Error(err)
	}
	for name, term := range map[string]models.GlossaryTerm{
		"same term":             {Term: "ANNA"},
		"same misspelling":      {Term: "Vera", SoundsLike: []string{"vol-tera"}},
		"misspelling is a term": {Term: "Hanne", SoundsLike: []string{"anna"}},
		"term is a misspelling": {Term: "Hanna"},
	} {
		if err := Check(append([]models.GlossaryTerm{term}, terms...)); code(err) != ProblemTaken {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestMerge(t *testing.T) {
	id := primitive.NewObjectID()
	old := []models.GlossaryTerm{{ID: id, Term: "Voltara", SoundsLike: []string{"Voltera"}, Context: "company"}, {Term: "Anna"}}
	all, changed, err := Merge(old, []models.GlossaryTerm{
		{Term: "voltara", SoundsLike: []string{"Voltera", "Woltara"}},
		{Term: "Ben"},
	})
	if err != nil || len(all) != 3 || len(changed) != 2 {
		t.Fatalf("got %v, %v, %v", all, changed, err)
	}
	want := models.GlossaryTerm{ID: id, Term: "voltara", SoundsLike: []string{"Voltera", "Woltara"}, Context: "company"}
	if !reflect.DeepEqual(changed[0], want) {
		t.Errorf("got %+v, want %+v", changed[0], want)
	}
	if changed[1].ID.IsZero() || old[0].Term != "Voltara" {
		t.Error("a new term needs an ID, and the old glossary must not change")
	}
	if _, _, err := Merge(old, []models.GlossaryTerm{{Term: "Ben", SoundsLike: []string{"Voltera"}}}); code(err) != ProblemTaken {
		t.Errorf("got %v", err)
	}
}

func TestCSV(t *testing.T) {
	want := []models.GlossaryTerm{
		{Term: "Müller, Söhne", SoundsLike: []string{"Müller Sohn", "Miller Söhne"}, Context: `the "big" one`},
		{Term: "Anna", SoundsLike: []string{}, Context: ""},
	}
	data, err := WriteCSV(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadCSV(data)
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if got[i], err = Clean(got[i]); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	got, err = ReadCSV([]byte("Context;TERM;Long form;Sounds like\r\nperson;Anna;;Hanna|Ana\r\n;;;\r\n;Ben\r\n"))
	if err != nil || len(got) != 2 || got[0].Term != "Anna" || len(got[0].SoundsLike) != 2 || got[0].Context != "person" || got[1].Term != "Ben" {
		t.Errorf("got %+v, %v", got, err)
	}

	for want, data := range map[string]string{ProblemEncoding: "Term\nM\xfcller", ProblemFile: "Name\nAnna"} {
		if _, err := ReadCSV([]byte(data)); code(err) != want {
			t.Errorf("got %v, want %v", err, want)
		}
	}
}
