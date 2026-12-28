package glossary

import (
	"testing"
	"unicode/utf16"

	"codeberg.org/pluja/whishper/models"
)

var terms = []models.GlossaryTerm{
	{Term: "Nordwind AG", SoundsLike: []string{"Nord Wint", "Nordwint"}},
	{Term: "voltara", SoundsLike: []string{"Voltera", "Smit"}},
	{Term: "CloudIT", SoundsLike: []string{"Klaudit"}},
	{Term: "Anna", SoundsLike: []string{"Hanna"}},
	{Term: "Anna Berg", SoundsLike: []string{"Anna Berk", "Hanna Berk"}},
	{Term: "O'Neill", SoundsLike: []string{"Oniel"}},
}

func TestCorrect(t *testing.T) {
	c := NewCorrector(terms)
	for _, test := range []struct{ name, text, want string }{
		{"known misspelling", " Wir fragen Voltera, ob das geht.", " Wir fragen voltara, ob das geht."},
		{"any case", "die voltera und VOLTERA", "die voltara und voltara"},
		{"space, hyphen or joined", "Nord Wint, Nord-Wint, NordWint", "Nordwind AG, Nordwind AG, Nordwind AG"},
		{"inside a compound", "das Nord-Wint-Projekt und Voltera-Team", "das Nordwind-AG-Projekt und voltara-Team"},
		{"compound starting elsewhere", "Projekt-Nord-Wint", "Projekt-Nordwind-AG"},
		{"longest match first", "Hanna Berk und Hanna", "Anna Berg und Anna"},
		{"term inside a misspelling", "mit Anna Berk", "mit Anna Berg"},
		{"correct text", "Anna Berg von voltara und Nordwind-AG", "Anna Berg von voltara und Nordwind-AG"},
		{"other spelling of the term", "Cloud-IT, Cloudit und Voltara", "CloudIT, CloudIT und voltara"},
		{"lower case can be another word", "cloudit", "cloudit"},
		{"part of a word", "Volteras Smitten", "Volteras Smitten"},
		{"possessive", "Voltera's plan", "voltara's plan"},
		{"apostrophe before", "l'Voltera", "l'voltara"},
		{"apostrophe in a term", "Oniel und O'Neill", "O'Neill und O'Neill"},
		{"words that only touch", "Geht's mit dir? S mit", "Geht's mit dir? S mit"},
		{"sentence ends inside", "nach Nord. Wint kommt", "nach Nord. Wint kommt"},
		{"dash", "Nord - Wint", "Nord - Wint"},
		{"hyphen after a space", "Nord -Wint", "Nordwind AG"},
		{"nothing", "", ""},
	} {
		if got, _ := c.Correct(test.text); got != test.want {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}

func TestCorrectTwiceChangesNothing(t *testing.T) {
	c := NewCorrector(terms)
	once, _ := c.Correct("Hanna Berk, Nord-Wint-Projekt, Klaudit, Voltera")
	if twice, corrections := c.Correct(once); twice != once || corrections != nil {
		t.Errorf("got %q (%v), want %q", twice, corrections, once)
	}
}

func TestListedSpellingOfTheTerm(t *testing.T) {
	c := NewCorrector([]models.GlossaryTerm{{Term: "CloudIT", SoundsLike: []string{"cloudit"}}})
	if got, _ := c.Correct("unser cloudit"); got != "unser CloudIT" {
		t.Errorf("got %q", got)
	}
}

// The page cuts the text at these positions.
func TestCorrectionPositions(t *testing.T) {
	text, corrections := NewCorrector(terms).Correct("Grüße 👋 an Nord Wint und Hanna")
	if len(corrections) != 2 || corrections[0].From != "Nord Wint" || corrections[1].From != "Hanna" {
		t.Fatalf("got %v", corrections)
	}
	units := utf16.Encode([]rune(text))
	for _, c := range corrections {
		end := c.Start + len(utf16.Encode([]rune(c.To)))
		if got := string(utf16.Decode(units[c.Start:end])); got != c.To {
			t.Errorf("got %q at %d, want %q", got, c.Start, c.To)
		}
	}
}

func TestApply(t *testing.T) {
	result := models.WhisperResult{
		Text: "Hallo Hanna. Voltera ruft an.",
		Segments: []models.Segment{
			{Text: " Hallo Hanna.", Words: []models.Word{{Word: " Hallo"}, {Word: " Hanna."}}},
			{Text: " Voltera ruft an."},
			{Text: " Gut."},
		},
	}
	if n := NewCorrector(terms).Apply(&result); n != 2 {
		t.Errorf("got %d corrections", n)
	}
	if want := "Hallo Anna. voltara ruft an. Gut."; result.Text != want {
		t.Errorf("got %q, want %q", result.Text, want)
	}
	if result.Segments[0].Words[1].Word != " Hanna." {
		t.Error("the words must keep what was recognised")
	}
	if result.Segments[2].Corrections != nil {
		t.Error("unexpected corrections")
	}

	untouched := models.WhisperResult{Text: "as  received", Segments: []models.Segment{{Text: "as"}}}
	if n := NewCorrector(nil).Apply(&untouched); n != 0 || untouched.Text != "as  received" {
		t.Errorf("got %d corrections, text %q", n, untouched.Text)
	}
}
