// Package search finds words in the text of transcriptions. The reading view marks the
// same places, so frontend/src/lib/search.js has to follow the same rules.
package search

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"codeberg.org/pluja/whishper/models"
)

const (
	minTerm       = 2 // characters; at least one term must be this long
	maxPassages   = 3 // per transcription
	excerptBefore = 60
	excerptLength = 200
)

// Passage is a part of a transcription in which all terms were found.
type Passage struct {
	Start   float64 `json:"start"` // seconds
	Speaker string  `json:"speaker,omitempty"`
	Label   string  `json:"label,omitempty"`
	Text    string  `json:"text"`
}

type Result struct {
	ID       string    `json:"id"`
	Count    int       `json:"count"` // paragraphs with all terms
	Passages []Passage `json:"passages"`
}

// fold makes text comparable: lowercase, without accents, ß as ss. at[i] is the position
// in text that the folded byte i comes from.
func fold(text string) (folded string, at []int) {
	out := make([]byte, 0, len(text)+8)
	at = make([]int, 0, len(text)+8)
	for i := 0; i < len(text); {
		if c := text[i]; c < utf8.RuneSelf {
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			out, at = append(out, c), append(at, i)
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		before := len(out)
		switch r {
		case 'ß', 'ẞ':
			out = append(out, "ss"...)
		case '’', '‘':
			out = append(out, '\'')
		case '\u00a0', '\u202f':
			out = append(out, ' ')
		default:
			for _, d := range norm.NFD.String(string(r)) {
				if !unicode.Is(unicode.M, d) {
					out = utf8.AppendRune(out, unicode.ToLower(d))
				}
			}
		}
		for range out[before:] {
			at = append(at, i)
		}
		i += size
	}
	return string(out), at
}

// Terms splits a query into words and "quoted phrases". It returns nil if the query is
// too short to search for.
func Terms(query string) []string {
	folded, _ := fold(strings.NewReplacer("“", `"`, "”", `"`, "„", `"`, "«", `"`, "»", `"`).Replace(query))
	var terms []string
	long := false
	for i, part := range strings.Split(folded, `"`) {
		words := strings.Fields(part)
		if i%2 == 1 && len(words) > 0 { // inside quotes
			words = []string{strings.Join(words, " ")}
		}
		for _, word := range words {
			terms = append(terms, word)
			long = long || utf8.RuneCountInString(word) >= minTerm
		}
	}
	if !long {
		return nil
	}
	return terms
}

// find returns the closest group of all terms in the folded text.
func find(folded string, terms []string) (start, end int, ok bool) {
	for _, term := range terms {
		if !strings.Contains(folded, term) {
			return 0, 0, false
		}
	}
	type hit struct{ start, end, term int }
	var hits []hit
	for i, term := range terms {
		for from := 0; ; {
			k := strings.Index(folded[from:], term)
			if k < 0 {
				break
			}
			hits = append(hits, hit{from + k, from + k + len(term), i})
			from += k + len(term)
		}
	}
	sort.Slice(hits, func(a, b int) bool { return hits[a].start < hits[b].start })
	seen, missing, first := make([]int, len(terms)), len(terms), 0
	for _, h := range hits {
		if seen[h.term]++; seen[h.term] == 1 {
			missing--
		}
		for ; missing == 0; first++ {
			if !ok || h.end-hits[first].start < end-start {
				start, end, ok = hits[first].start, h.end, true
			}
			if seen[hits[first].term]--; seen[hits[first].term] == 0 {
				missing++
			}
		}
	}
	return start, end, ok
}

// Find looks for paragraphs that contain all terms. Paragraphs are what one speaker says
// until the next one does, as in the reading view.
func Find(t *models.Transcription, terms []string) *Result {
	result := &Result{ID: t.ID.Hex()}
	segments := t.Result.Segments
	for i := 0; i < len(segments); {
		var text strings.Builder
		type part struct{ at, segment int }
		var parts []part
		speaker, label := "", segments[i].Speaker
		if label != "" {
			speaker = t.SpeakerName(label)
		}
		for ; i < len(segments); i++ {
			said := strings.TrimSpace(segments[i].Text)
			if said == "" {
				continue
			}
			other := ""
			if segments[i].Speaker != "" {
				other = t.SpeakerName(segments[i].Speaker)
			}
			if len(parts) == 0 {
				speaker, label = other, segments[i].Speaker
			} else if speaker == "" || other != speaker {
				break
			} else {
				text.WriteByte(' ')
			}
			parts = append(parts, part{text.Len(), i})
			text.WriteString(said)
		}
		folded, at := fold(text.String())
		start, end, ok := find(folded, terms)
		if !ok {
			continue
		}
		result.Count++
		if len(result.Passages) == maxPassages {
			continue
		}
		start = at[start]
		if end < len(at) {
			end = at[end]
		} else {
			end = text.Len()
		}
		p := sort.Search(len(parts), func(k int) bool { return parts[k].at > start }) - 1
		result.Passages = append(result.Passages, Passage{
			Start:   segments[parts[p].segment].Start,
			Speaker: speaker,
			Label:   label,
			Text:    excerpt(text.String(), start, end),
		})
	}
	if result.Count == 0 {
		return nil
	}
	return result
}

// excerpt cuts whole words around text[start:end], marked with … where text is left out.
func excerpt(text string, start, end int) string {
	from, to := 0, len(text)
	if start > excerptBefore {
		from = start
		if space := strings.IndexByte(text[start-excerptBefore:start], ' '); space >= 0 {
			from = start - excerptBefore + space + 1
		} else {
			for from > 0 && text[from-1] != ' ' {
				from--
			}
		}
	}
	if limit := max(from+excerptLength, min(end, from+2*excerptLength)); limit < len(text) {
		if space := strings.IndexByte(text[limit:], ' '); space >= 0 {
			to = limit + space
		}
	}
	out := text[from:to]
	if from > 0 {
		out = "… " + out
	}
	if to < len(text) {
		out += " …"
	}
	return out
}
