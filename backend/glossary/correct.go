// Package glossary corrects names and terms that speech recognition misspells.
package glossary

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"codeberg.org/pluja/whishper/models"
)

var (
	wordPattern = regexp.MustCompile(`[\p{L}\p{N}\p{M}]+`)
	// What may stand between the words of one term. A hyphen with spaces on both sides
	// is a dash, and any other punctuation ends the term.
	gapPattern = regexp.MustCompile(`^(?:\s+|\s*[-\x{2010}\x{2011}]|[-\x{2010}\x{2011}]\s*|['’])$`)
)

// form is one spelling to look for: a known misspelling, or the term itself.
type form struct {
	term   string
	words  int  // words in this spelling
	own    bool // the term itself in another spelling, such as "Stack-It" for "StackIT"
	listed bool // the user listed it as a misspelling
}

// Corrector replaces known misspellings with the correct term. It ignores upper and
// lower case, and whether the words of a term are joined by a space, a hyphen or not
// at all: "Nord Wint" also finds "Nord-Wint" and "nordwint".
type Corrector struct {
	forms   map[string]form
	longest int // in words of a text
}

func NewCorrector(terms []models.GlossaryTerm) *Corrector {
	c := &Corrector{forms: map[string]form{}}
	add := func(text string, f form) {
		f.words = len(wordPattern.FindAllString(text, -1))
		if f.words == 0 {
			return
		}
		if old, ok := c.forms[key(text)]; ok {
			if old.term != f.term {
				return // refused by Check, so the glossary was changed elsewhere
			}
			f.own = f.own || old.own
			if old.words > f.words {
				f.words = old.words
			}
		}
		c.forms[key(text)] = f
		// One more, for a word that the text has split with a hyphen.
		if f.words+1 > c.longest {
			c.longest = f.words + 1
		}
	}
	for _, t := range terms {
		add(t.Term, form{term: t.Term, own: true})
	}
	for _, t := range terms {
		for _, variant := range t.SoundsLike {
			add(variant, form{term: t.Term, listed: true})
		}
	}
	return c
}

// Apply corrects all segments and the full text, and returns the number of corrections.
func (c *Corrector) Apply(result *models.WhisperResult) int {
	count := 0
	texts := make([]string, len(result.Segments))
	for i := range result.Segments {
		segment := &result.Segments[i]
		segment.Text, segment.Corrections = c.Correct(segment.Text)
		count += len(segment.Corrections)
		texts[i] = segment.Text
	}
	if count > 0 {
		result.Text = strings.Join(strings.Fields(strings.Join(texts, " ")), " ")
	}
	return count
}

// Correct returns the corrected text and what was replaced in it.
func (c *Corrector) Correct(text string) (string, []models.Correction) {
	var out strings.Builder
	var corrections []models.Correction
	words := wordPattern.FindAllStringIndex(text, -1)
	done, length := 0, 0 // bytes of text copied, UTF-16 units written
	write := func(s string) {
		out.WriteString(s)
		length += len(utf16.Encode([]rune(s)))
	}
	for i := 0; i < len(words); {
		n, f := c.find(text, words[i:])
		if n == 0 {
			i++
			continue
		}
		start, end := words[i][0], words[i+n-1][1]
		i += n
		from := text[start:end]
		if f.own && isRight(from, f) {
			continue
		}
		to := f.term
		if joinedByHyphens(from) && (hyphenBefore(text, start) || hyphenAfter(text, end)) {
			// Inside a compound: "Nord-Wint-Projekt" becomes "Nordwind-AG-Projekt".
			to = strings.ReplaceAll(to, " ", "-")
		}
		if to == from {
			continue
		}
		write(text[done:start])
		corrections = append(corrections, models.Correction{From: from, To: to, Start: length})
		write(to)
		done = end
	}
	if corrections == nil {
		return text, nil
	}
	write(text[done:])
	return out.String(), corrections
}

// find returns the longest known spelling at the first word, and its number of words.
func (c *Corrector) find(text string, words [][]int) (int, form) {
	joined, spaces := "", 0
	count, found := 0, form{}
	for n := 1; n <= c.longest && n <= len(words); n++ {
		if n > 1 {
			gap := text[words[n-2][1]:words[n-1][0]]
			if !gapPattern.MatchString(gap) {
				break
			}
			if strings.TrimSpace(gap) == "" {
				spaces++
			}
		}
		joined += strings.ToLower(text[words[n-1][0]:words[n-1][1]])
		// Words are only read as one if a hyphen joins them. Otherwise the "s mit" in
		// "geht's mit" would be the misspelling "Smit".
		if f, ok := c.forms[joined]; ok && spaces < f.words {
			count, found = n, f
		}
	}
	return count, found
}

// isRight reports whether a term needs no correction. All lower case is left alone
// unless the user listed that spelling: "frank" can be another word than "Frank".
func isRight(from string, f form) bool {
	if strings.Join(wordPattern.FindAllString(from, -1), " ") == strings.Join(wordPattern.FindAllString(f.term, -1), " ") {
		return true
	}
	return !f.listed && strings.IndexFunc(from, unicode.IsUpper) < 0
}

func isHyphen(r rune) bool { return r == '-' || r == '\u2010' || r == '\u2011' }

func joinedByHyphens(s string) bool {
	return strings.IndexFunc(s, isHyphen) >= 0 && strings.IndexFunc(s, unicode.IsSpace) < 0
}

func hyphenBefore(text string, at int) bool {
	before := []rune(text[:at])
	n := len(before)
	return n > 1 && isHyphen(before[n-1]) && !unicode.IsSpace(before[n-2])
}

func hyphenAfter(text string, at int) bool {
	after := []rune(text[at:])
	return len(after) > 1 && isHyphen(after[0]) && !unicode.IsSpace(after[1])
}

// key is what two spellings have in common when only case, spaces and punctuation differ.
func key(text string) string {
	return strings.ToLower(strings.Join(wordPattern.FindAllString(text, -1), ""))
}
