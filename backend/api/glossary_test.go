package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/goccy/go-json"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/database"
	"codeberg.org/pluja/whishper/models"
)

// glossaryDb keeps the glossary in memory; everything else is not implemented.
type glossaryDb struct {
	database.Db
	terms map[primitive.ObjectID]models.GlossaryTerm
}

func (d *glossaryDb) GetGlossary() ([]models.GlossaryTerm, error) {
	terms := []models.GlossaryTerm{}
	for _, t := range d.terms {
		terms = append(terms, t)
	}
	return terms, nil
}

func (d *glossaryDb) SaveGlossaryTerm(t models.GlossaryTerm) error {
	d.terms[t.ID] = t
	return nil
}

func (d *glossaryDb) DeleteGlossaryTerm(id primitive.ObjectID) error {
	delete(d.terms, id)
	return nil
}

func TestGlossaryRoutes(t *testing.T) {
	db := &glossaryDb{terms: map[primitive.ObjectID]models.GlossaryTerm{}}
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

	if got := call("GET", "/api/glossary", "", http.StatusOK); got != "[]" {
		t.Errorf("got %v", got)
	}
	var anna models.GlossaryTerm
	json.Unmarshal([]byte(call("POST", "/api/glossary", `{"term":" Anna ","soundsLike":["Hanna"]}`, http.StatusOK)), &anna)
	if anna.Term != "Anna" || anna.ID.IsZero() {
		t.Fatalf("got %+v", anna)
	}

	// A misspelling can only belong to one term, but a term can keep its own.
	if got := call("POST", "/api/glossary", `{"term":"Johanna","soundsLike":["hanna"]}`, http.StatusBadRequest); !strings.Contains(got, `"code":"taken"`) || !strings.Contains(got, `"term":"Anna"`) {
		t.Errorf("got %v", got)
	}
	path := "/api/glossary/" + anna.ID.Hex()
	call("PUT", path, `{"term":"Anna","soundsLike":["Hanna","Ana"],"context":"person"}`, http.StatusOK)
	if got := db.terms[anna.ID]; len(db.terms) != 1 || len(got.SoundsLike) != 2 || got.Context != "person" {
		t.Errorf("got %+v", db.terms)
	}
	call("PUT", "/api/glossary/"+primitive.NewObjectID().Hex(), `{"term":"Ben"}`, http.StatusNotFound)

	// A file that does not fit changes nothing.
	call("POST", "/api/glossary/import", "Term,Sounds like\nBen,\nCleo,Hanna\n", http.StatusBadRequest)
	if len(db.terms) != 1 {
		t.Errorf("got %+v", db.terms)
	}
	call("POST", "/api/glossary/import", "Term,Sounds like\nBen,Benn\n", http.StatusOK)
	if got := call("GET", "/api/glossary/export", "", http.StatusOK); got != "\uFEFFTerm,Sounds like,Context\nAnna,Hanna|Ana,person\nBen,Benn,\n" {
		t.Errorf("got %q", got)
	}

	call("DELETE", path, "", http.StatusNoContent)
	if len(db.terms) != 1 {
		t.Errorf("got %+v", db.terms)
	}
}
