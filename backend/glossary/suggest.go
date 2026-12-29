package glossary

import (
	"bufio"
	"compress/gzip"
	"embed"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

//go:embed words/*.txt.gz
var wordFiles embed.FS

const (
	minWordLength  = 3   // of a suggested word, in letters
	minPartLength  = 4   // of the parts of a compound, in letters
	maxSuggestions = 150 // the most frequent ones are kept
	maxExcerpts    = 2   // per word
	excerptLength  = 120 // before and after the word, in bytes
)

var (
	wordLists     = map[string]map[string]bool{}
	wordListsLock sync.Mutex
)

// commonWords returns the ordinary words of a language, or nil if there is no list.
func commonWords(language string) map[string]bool {
	wordListsLock.Lock()
	defer wordListsLock.Unlock()
	if words, ok := wordLists[language]; ok {
		return words
	}
	file, err := wordFiles.Open("words/" + language + ".txt.gz")
	if err != nil {
		return nil
	}
	defer file.Close()
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		return nil
	}
	words := map[string]bool{}
	lines := bufio.NewScanner(unzipped)
	for lines.Scan() {
		words[fold(lines.Text())] = true
	}
	wordLists[language] = words
	return words
}

// fold makes spellings comparable. Switzerland writes "ss" where Germany writes "ß".
func fold(word string) string {
	return strings.ReplaceAll(strings.ToLower(word), "ß", "ss")
}

// CanSuggest reports whether unusual words can be found in this language.
func CanSuggest(language string) bool { return commonWords(language) != nil }

// Suggest lists the words of a transcription that may be misheard names or terms:
// those that are capitalized somewhere, are not ordinary words of the language or of
// English, and are neither in the glossary, nor names of its speakers, nor ignored.
func Suggest(t *models.Transcription, terms []models.GlossaryTerm, ignored []string) []models.TermSuggestion {
	language := t.SpokenLanguage()
	common, english := commonWords(language), commonWords("en")
	if common == nil {
		return []models.TermSuggestion{}
	}
	known := map[string]bool{}
	learn := func(text string) {
		known[key(text)] = true
		for _, word := range wordPattern.FindAllString(text, -1) {
			known[strings.ToLower(word)] = true
		}
	}
	for _, term := range terms {
		learn(term.Term)
		for _, variant := range term.SoundsLike {
			learn(variant)
		}
	}
	for _, name := range t.SpeakerNames {
		learn(name)
	}
	for _, word := range ignored {
		known[key(word)] = true
	}

	found := map[string]*models.TermSuggestion{}
	capitalized := map[string]bool{}
	for i := range t.Result.Segments {
		segment := &t.Result.Segments[i]
		for _, at := range wordPattern.FindAllStringIndex(segment.Text, -1) {
			word := segment.Text[at[0]:at[1]]
			lower, folded := strings.ToLower(word), fold(word)
			if known[lower] || isOrdinary(language, folded, common, english) ||
				utf8.RuneCountInString(word) < minWordLength || strings.IndexFunc(word, unicode.IsDigit) >= 0 {
				continue
			}
			s := found[lower]
			if s == nil {
				s = &models.TermSuggestion{Word: word, Heard: word, Start: wordStart(segment, lower)}
				found[lower] = s
			}
			s.Count++
			if len(s.Excerpts) < maxExcerpts {
				s.Excerpts = append(s.Excerpts, excerpt(segment.Text, at[0], at[1]))
			}
			if strings.IndexFunc(word, unicode.IsUpper) >= 0 {
				if !capitalized[lower] {
					s.Word, s.Heard = word, word
				}
				capitalized[lower] = true
			}
		}
	}

	suggestions := []models.TermSuggestion{}
	for lower, s := range found {
		if capitalized[lower] {
			suggestions = append(suggestions, *s)
		}
	}
	sort.Slice(suggestions, func(i, j int) bool {
		a, b := suggestions[i], suggestions[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		return a.Word < b.Word
	})
	if len(suggestions) > maxSuggestions {
		suggestions = suggestions[:maxSuggestions]
	}
	return suggestions
}

func isOrdinary(language, folded string, common, english map[string]bool) bool {
	return common[folded] || english[folded] || language == "de" && isCompound(folded, common)
}

// IsCommon reports whether a text consists of ordinary words only. Without a word list
// for the language that is assumed, and so it is for words too short for the lists.
func IsCommon(language, text string) bool {
	common, english := commonWords(language), commonWords("en")
	if common == nil {
		return true
	}
	for _, word := range wordPattern.FindAllString(text, -1) {
		if utf8.RuneCountInString(word) >= minWordLength && !isOrdinary(language, fold(word), common, english) {
			return false
		}
	}
	return true
}

// isCompound reports whether a German word is put together from ordinary ones, with or
// without an "s" between them: "Vertragsentwurf".
func isCompound(word string, common map[string]bool) bool {
	letters := []rune(word)
	for i := minPartLength; i <= len(letters)-minPartLength; i++ {
		first, rest := string(letters[:i]), string(letters[i:])
		if (common[first] || common[strings.TrimSuffix(first, "s")]) && (common[rest] || isCompound(rest, common)) {
			return true
		}
	}
	return false
}

// wordStart is when a word was said, or the start of its segment if that is unknown.
func wordStart(segment *models.Segment, lower string) float64 {
	for _, w := range segment.Words {
		for _, part := range wordPattern.FindAllString(w.Word, -1) {
			if strings.ToLower(part) == lower {
				return w.Start
			}
		}
	}
	return segment.Start
}

// excerpt cuts whole words around a place in the text.
func excerpt(text string, start, end int) string {
	from, to := 0, len(text)
	if start > excerptLength {
		if space := strings.IndexByte(text[start-excerptLength:start], ' '); space >= 0 {
			from = start - excerptLength + space
		}
	}
	if len(text)-end > excerptLength {
		if space := strings.LastIndexByte(text[end:end+excerptLength], ' '); space >= 0 {
			to = end + space
		}
	}
	cut := strings.TrimSpace(text[from:to])
	if from > 0 {
		cut = "… " + cut
	}
	if to < len(text) {
		cut += " …"
	}
	return cut
}

// Advise adds what the language model said about the words of a transcription, and puts
// first what it takes for misheard, and last what it takes for ordinary words.
func Advise(t *models.Transcription, terms []models.GlossaryTerm, suggestions []models.TermSuggestion) {
	of := map[string]models.TermAdvice{}
	for _, a := range t.TermAdvice {
		of[strings.ToLower(a.Word)] = a
	}
	spelling := map[string]string{} // of what is known
	for _, name := range t.SpeakerNames {
		spelling[key(name)] = name
	}
	for _, term := range terms {
		spelling[key(term.Term)] = term.Term
	}
	common := commonWords(t.SpokenLanguage())
	for i := range suggestions {
		s := &suggestions[i]
		a, ok := of[strings.ToLower(s.Word)]
		if !ok {
			continue
		}
		s.Kind = a.Kind
		if known, ok := spelling[key(a.Correct)]; ok {
			a.Correct = known
		} else if a.Correct != "" && allIn(common, a.Correct) {
			s.Kind = models.TermOrdinary // "Zwe" for "zwei" is misheard, but no term
		}
		if a.Correct != "" && a.Correct != s.Word {
			s.Correct = a.Correct
			if a.Heard != "" {
				s.Heard = a.Heard
			}
		}
	}
	order := map[string]int{models.TermMisheard: 0, models.TermName: 1, "": 2, models.TermOrdinary: 3}
	sort.SliceStable(suggestions, func(i, j int) bool {
		return order[suggestions[i].Kind] < order[suggestions[j].Kind]
	})
}

func allIn(common map[string]bool, text string) bool {
	for _, word := range wordPattern.FindAllString(text, -1) {
		if !common[fold(word)] {
			return false
		}
	}
	return true
}

// Learn returns the term that `heard` stands for, with that misspelling added. The term
// is new if the glossary does not have it, and otherwise keeps its own spelling.
func Learn(terms []models.GlossaryTerm, heard, correct string) (models.GlossaryTerm, error) {
	term := models.GlossaryTerm{Term: correct}
	at := -1
	for i, t := range terms {
		if key(t.Term) == key(correct) {
			term, at = t, i
		}
	}
	if key(heard) != key(term.Term) {
		term.SoundsLike = append(append([]string{}, term.SoundsLike...), heard)
	}
	term, err := Clean(term)
	if err != nil {
		return term, err
	}
	all := append([]models.GlossaryTerm{}, terms...)
	if at < 0 {
		term.ID = primitive.NewObjectID()
		all = append(all, term)
	} else {
		all[at] = term
	}
	return term, Check(all)
}

// IgnoreKey is how an ignored word is stored.
func IgnoreKey(word string) string { return key(word) }
