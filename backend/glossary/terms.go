package glossary

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"codeberg.org/pluja/whishper/models"
)

const maxLength = 100 // of a term or misspelling, in characters

// Problem is why a glossary was refused. The page translates the code.
type Problem struct {
	Code  string `json:"code"`
	Value string `json:"value,omitempty"`
	Term  string `json:"term,omitempty"`
}

const (
	ProblemEmpty    = "empty"    // no term
	ProblemLength   = "length"   // Value is too short or too long
	ProblemPipe     = "pipe"     // Value contains the separator of the CSV file
	ProblemTaken    = "taken"    // Value already belongs to Term
	ProblemEncoding = "encoding" // the file is not UTF-8
	ProblemFile     = "file"     // the file is not a CSV file with a "Term" column
)

func (p *Problem) Error() string {
	return fmt.Sprintf("glossary problem %q (value %q, term %q)", p.Code, p.Value, p.Term)
}

// Clean trims a term and drops empty and repeated misspellings.
func Clean(t models.GlossaryTerm) (models.GlossaryTerm, error) {
	tidy := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	t.Term, t.Context = tidy(t.Term), tidy(t.Context)
	if t.Term == "" {
		return t, &Problem{Code: ProblemEmpty}
	}
	seen := map[string]bool{t.Term: true}
	variants := []string{}
	for _, variant := range t.SoundsLike {
		variant = tidy(variant)
		if variant != "" && !seen[variant] {
			seen[variant] = true
			variants = append(variants, variant)
		}
	}
	t.SoundsLike = variants
	for _, s := range append([]string{t.Term}, variants...) {
		if strings.Contains(s, "|") {
			return t, &Problem{Code: ProblemPipe, Value: s}
		}
		// A single letter would be replaced all over the text.
		if utf8.RuneCountInString(key(s)) < 2 || utf8.RuneCountInString(s) > maxLength {
			return t, &Problem{Code: ProblemLength, Value: s}
		}
	}
	return t, nil
}

// Check refuses a glossary in which one spelling belongs to two terms.
func Check(terms []models.GlossaryTerm) error {
	owner := map[string]int{}
	claim := func(text string, i int) error {
		if other, ok := owner[key(text)]; ok && other != i {
			return &Problem{Code: ProblemTaken, Value: text, Term: terms[other].Term}
		}
		owner[key(text)] = i
		return nil
	}
	for i, t := range terms {
		if err := claim(t.Term, i); err != nil {
			return err
		}
	}
	for i, t := range terms {
		for _, variant := range t.SoundsLike {
			if err := claim(variant, i); err != nil {
				return err
			}
		}
	}
	return nil
}

// Sort orders terms alphabetically.
func Sort(terms []models.GlossaryTerm) {
	sort.SliceStable(terms, func(i, j int) bool {
		return strings.ToLower(terms[i].Term) < strings.ToLower(terms[j].Term)
	})
}

// Merge adds imported terms to a glossary. A term that exists gets the imported
// spelling and context, and keeps its misspellings beside the imported ones. It returns
// the new glossary and the terms in it that have to be saved.
func Merge(terms, imported []models.GlossaryTerm) (all, changed []models.GlossaryTerm, err error) {
	all = append(all, terms...)
	at := map[string]int{}
	for i, t := range all {
		at[key(t.Term)] = i
	}
	touched := map[int]bool{}
	for _, t := range imported {
		i, exists := at[key(t.Term)]
		if exists {
			old := all[i]
			t.ID = old.ID
			t.SoundsLike = append(append([]string{}, old.SoundsLike...), t.SoundsLike...)
			if strings.TrimSpace(t.Context) == "" {
				t.Context = old.Context
			}
		} else {
			t.ID = primitive.NewObjectID()
			i = len(all)
		}
		if t, err = Clean(t); err != nil {
			return nil, nil, err
		}
		if exists {
			all[i] = t
		} else {
			all = append(all, t)
			at[key(t.Term)] = i
		}
		touched[i] = true
	}
	if err = Check(all); err != nil {
		return nil, nil, err
	}
	for i, t := range all {
		if touched[i] {
			changed = append(changed, t)
		}
	}
	return all, changed, nil
}

var columns = []string{"Term", "Sounds like", "Context"}

// byteOrderMark makes Excel read the file as UTF-8.
const byteOrderMark = "\uFEFF"

// WriteCSV writes a glossary with its misspellings separated by "|".
func WriteCSV(terms []models.GlossaryTerm) ([]byte, error) {
	var out bytes.Buffer
	out.WriteString(byteOrderMark)
	w := csv.NewWriter(&out)
	w.Write(columns)
	for _, t := range terms {
		w.Write([]string{t.Term, strings.Join(t.SoundsLike, "|"), t.Context})
	}
	w.Flush()
	return out.Bytes(), w.Error()
}

// ReadCSV reads a file with at least the column "Term". The columns can have any order,
// others are ignored. Excel separates them with ";" in some countries.
func ReadCSV(data []byte) ([]models.GlossaryTerm, error) {
	if !utf8.Valid(data) {
		return nil, &Problem{Code: ProblemEncoding}
	}
	text := strings.TrimPrefix(string(data), byteOrderMark)
	header, _, _ := strings.Cut(text, "\n")
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	if strings.Count(header, ";") > strings.Count(header, ",") {
		r.Comma = ';'
	}
	names, err := r.Read()
	if err != nil {
		return nil, &Problem{Code: ProblemFile}
	}
	column := map[string]int{}
	for i, name := range names {
		column[strings.ToLower(strings.TrimSpace(name))] = i
	}
	if _, ok := column["term"]; !ok {
		return nil, &Problem{Code: ProblemFile}
	}
	terms := []models.GlossaryTerm{}
	for {
		row, err := r.Read()
		if err == io.EOF {
			return terms, nil
		}
		if err != nil {
			return nil, &Problem{Code: ProblemFile, Value: err.Error()}
		}
		cell := func(name string) string {
			if i, ok := column[name]; ok && i < len(row) {
				return row[i]
			}
			return ""
		}
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		terms = append(terms, models.GlossaryTerm{
			Term:       cell("term"),
			SoundsLike: strings.Split(cell("sounds like"), "|"),
			Context:    cell("context"),
		})
	}
}
